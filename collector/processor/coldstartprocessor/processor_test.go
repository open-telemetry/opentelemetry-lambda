// Copyright The OpenTelemetry Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package coldstartprocessor // import "github.com/open-telemetry/opentelemetry-lambda/collector/processor/coldstartprocessor"

import (
	"context"
	crand "crypto/rand"
	"encoding/binary"
	"math/rand"
	"testing"

	"github.com/open-telemetry/opentelemetry-collector-contrib/pkg/pdatatest/ptracetest"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.opentelemetry.io/collector/pdata/ptrace"
	"go.opentelemetry.io/collector/processor/processorhelper"
	"go.opentelemetry.io/collector/processor/processortest"
	semconv "go.opentelemetry.io/otel/semconv/v1.40.0"
)

func TestProcessor(t *testing.T) {
	executionTraceID := getTraceID()
	testCases := []struct {
		desc          string
		input         ptrace.Traces
		expected      ptrace.Traces
		expectedError error
		reported      bool
	}{
		{
			desc:          "no traces",
			input:         ptrace.NewTraces(),
			expected:      ptrace.NewTraces(),
			expectedError: processorhelper.ErrSkipProcessingData,
		},
		{
			desc: "coldstart without execution",
			input: func() ptrace.Traces {
				td := ptrace.NewTraces()
				span := td.ResourceSpans().AppendEmpty().ScopeSpans().AppendEmpty().Spans().AppendEmpty()
				span.Attributes().PutBool(string(semconv.FaaSColdstartKey), true)
				return td
			}(),
			expected:      ptrace.NewTraces(),
			expectedError: processorhelper.ErrSkipProcessingData,
		},
		{
			desc: "execution without coldstart",
			input: func() ptrace.Traces {
				td := ptrace.NewTraces()
				addExecutionSpan(td, executionTraceID)
				return td
			}(),
			expected: func() ptrace.Traces {
				td := ptrace.NewTraces()
				addExecutionSpan(td, executionTraceID)
				return td
			}(),
		},
		{
			desc: "faas.invocation_id and faas.coldstart with coldstart is first",
			input: func() ptrace.Traces {
				td := ptrace.NewTraces()
				span := td.ResourceSpans().AppendEmpty().ScopeSpans().AppendEmpty().Spans().AppendEmpty()
				span.Attributes().PutBool(string(semconv.FaaSColdstartKey), true)
				span.Attributes().PutBool("faas.initialization", true)
				addExecutionSpan(td, executionTraceID)
				return td
			}(),
			expected: func() ptrace.Traces {
				td := ptrace.NewTraces()
				rs := td.ResourceSpans().AppendEmpty()
				ss := rs.ScopeSpans().AppendEmpty()

				rs.Resource().Attributes().PutStr("resource-attr", "faas-execution")
				ss.Scope().SetName("app/execution")
				executionSpan(ss.Spans().AppendEmpty(), executionTraceID)
				initializationSpan(ss.Spans().AppendEmpty(), executionTraceID)
				return td
			}(),
			reported: true,
		},
		{
			desc: "faas.invocation_id and faas.coldstart with execution is first",
			input: func() ptrace.Traces {
				td := ptrace.NewTraces()
				addExecutionSpan(td, executionTraceID)
				span := td.ResourceSpans().AppendEmpty().ScopeSpans().AppendEmpty().Spans().AppendEmpty()
				span.Attributes().PutBool(string(semconv.FaaSColdstartKey), true)
				span.Attributes().PutBool("faas.initialization", true)
				return td
			}(),
			expected: func() ptrace.Traces {
				td := ptrace.NewTraces()
				rs := td.ResourceSpans().AppendEmpty()
				ss := rs.ScopeSpans().AppendEmpty()
				rs.Resource().Attributes().PutStr("resource-attr", "faas-execution")
				ss.Scope().SetName("app/execution")
				executionSpan(ss.Spans().AppendEmpty(), executionTraceID)
				rs = td.ResourceSpans().AppendEmpty()
				ss = rs.ScopeSpans().AppendEmpty()
				rs.Resource().Attributes().PutStr("resource-attr", "faas-execution")
				ss.Scope().SetName("app/execution")
				initializationSpan(ss.Spans().AppendEmpty(), executionTraceID)
				return td
			}(),
			reported: true,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.desc, func(t *testing.T) {
			c, err := newColdstartProcessor(
				nil,
				nil,
				processortest.NewNopSettings(Type),
			)
			require.NoError(t, err)
			td, err := c.processTraces(context.Background(), tc.input)
			require.Equal(t, tc.expectedError, err)

			require.Equal(t, tc.expected.SpanCount(), td.SpanCount())
			require.Equal(t, tc.reported, c.reported)
			require.NoError(t, compareTraces(tc.expected, td))
		})
	}
}

// TestPairingByInvocationID covers the current semantic convention attribute. faas.execution was
// renamed to faas.invocation_id in v1.19.0 and current instrumentations set only the new name, so a
// cold start span must still be paired when the execution span carries it.
func TestPairingByInvocationID(t *testing.T) {
	c, err := newColdstartProcessor(
		nil,
		nil,
		processortest.NewNopSettings(Type),
	)
	require.NoError(t, err)

	// The cold start span arrives first and is held back until its execution span shows up.
	input := ptrace.NewTraces()
	span := input.ResourceSpans().AppendEmpty().ScopeSpans().AppendEmpty().Spans().AppendEmpty()
	span.Attributes().PutBool(string(semconv.FaaSColdstartKey), true)
	output, err := c.processTraces(context.Background(), input)
	require.ErrorIs(t, err, processorhelper.ErrSkipProcessingData)
	require.Equal(t, 0, output.SpanCount())
	require.False(t, c.reported)

	executionTraceID := getTraceID()
	input = ptrace.NewTraces()
	rs := input.ResourceSpans().AppendEmpty()
	rs.Resource().Attributes().PutStr("resource-attr", "faas-execution")
	ss := rs.ScopeSpans().AppendEmpty()
	ss.Scope().SetName("app/execution")
	execSpan := ss.Spans().AppendEmpty()
	execSpan.SetTraceID(executionTraceID)
	execSpan.Attributes().PutStr(string(semconv.FaaSInvocationIDKey), "af9d5aa4-a685-4c5f-a22b-444f80b3cc28")

	output, err = c.processTraces(context.Background(), input)
	require.NoError(t, err)

	// The held cold start span is released alongside the execution span and joins its trace.
	require.Equal(t, 2, output.SpanCount())
	require.True(t, c.reported)
	spans := output.ResourceSpans().At(0).ScopeSpans().At(0).Spans()
	for i := 0; i < spans.Len(); i++ {
		require.Equal(t, executionTraceID, spans.At(i).TraceID())
	}
}

func TestMultipleProcessTraces(t *testing.T) {
	c, err := newColdstartProcessor(
		nil,
		nil,
		processortest.NewNopSettings(Type),
	)
	require.NoError(t, err)
	expected := ptrace.NewTraces()
	input := ptrace.NewTraces()
	addExecutionSpan(input, getTraceID())
	input.CopyTo(expected)
	output, err := c.processTraces(context.Background(), input)
	require.NoError(t, err)
	require.Equal(t, 1, output.SpanCount())
	require.NoError(t, compareTraces(expected, output))
	require.False(t, c.reported)

	input = ptrace.NewTraces()
	expected = ptrace.NewTraces()
	span := input.ResourceSpans().AppendEmpty().ScopeSpans().AppendEmpty().Spans().AppendEmpty()
	span.Attributes().PutBool(string(semconv.FaaSColdstartKey), true)
	span.Attributes().PutBool("faas.initialization", true)
	input.CopyTo(expected)
	output, err = c.processTraces(context.Background(), input)
	require.NoError(t, err)
	require.Equal(t, expected.SpanCount(), output.SpanCount())
	require.Error(t, compareTraces(expected, output))
	attr, ok := output.ResourceSpans().At(0).Resource().Attributes().Get("resource-attr")
	require.True(t, ok)
	require.Equal(t, "faas-execution", attr.AsString())
	require.Equal(t, "app/execution", output.ResourceSpans().At(0).ScopeSpans().At(0).Scope().Name())
	require.True(t, c.reported)

	c, err = newColdstartProcessor(
		nil,
		nil,
		processortest.NewNopSettings(Type),
	)
	require.NoError(t, err)
	input = ptrace.NewTraces()
	expected = ptrace.NewTraces()
	span = input.ResourceSpans().AppendEmpty().ScopeSpans().AppendEmpty().Spans().AppendEmpty()
	span.Attributes().PutBool(string(semconv.FaaSColdstartKey), true)
	span.Attributes().PutBool("faas.initialization", true)
	input.CopyTo(expected)
	output, err = c.processTraces(context.Background(), input)
	require.Error(t, err)
	require.Equal(t, 0, output.SpanCount())
	require.False(t, c.reported)

	expected = ptrace.NewTraces()
	input = ptrace.NewTraces()
	addExecutionSpan(input, getTraceID())
	input.CopyTo(expected)
	output, err = c.processTraces(context.Background(), input)
	require.NoError(t, err)
	require.Equal(t, 2, output.SpanCount())
	require.Error(t, compareTraces(expected, output))
	attr, ok = output.ResourceSpans().At(0).Resource().Attributes().Get("resource-attr")
	require.True(t, ok)
	require.Equal(t, "faas-execution", attr.AsString())
	require.Equal(t, "app/execution", output.ResourceSpans().At(0).ScopeSpans().At(0).Scope().Name())
	require.True(t, c.reported)
}

func getTraceID() pcommon.TraceID {
	var rngSeed int64
	_ = binary.Read(crand.Reader, binary.LittleEndian, &rngSeed)
	randSource := rand.New(rand.NewSource(rngSeed))
	tid := pcommon.TraceID{}
	_, _ = randSource.Read(tid[:])
	return tid
}

func addExecutionSpan(td ptrace.Traces, id pcommon.TraceID) {
	rs := td.ResourceSpans().AppendEmpty()
	rs.Resource().Attributes().PutStr("resource-attr", "faas-execution")
	ss := rs.ScopeSpans().AppendEmpty()
	ss.Scope().SetName("app/execution")
	span := ss.Spans().AppendEmpty()
	span.SetTraceID(id)
	span.Attributes().PutStr(string(semconv.FaaSInvocationIDKey), "af9d5aa4-a685-4c5f-a22b-444f80b3cc28")
}

func executionSpan(span ptrace.Span, id pcommon.TraceID) {
	span.SetTraceID(id)
	span.Attributes().PutStr(string(semconv.FaaSInvocationIDKey), "af9d5aa4-a685-4c5f-a22b-444f80b3cc28")
}

func initializationSpan(span ptrace.Span, id pcommon.TraceID) {
	span.SetTraceID(id)
	span.Attributes().PutBool(string(semconv.FaaSColdstartKey), true)
	span.Attributes().PutBool("faas.initialization", true)
}
func compareTraces(expected, actual ptrace.Traces) error {
	return ptracetest.CompareTraces(
		expected,
		actual,
		ptracetest.IgnoreResourceSpansOrder(),
		ptracetest.IgnoreScopeSpansOrder(),
		ptracetest.IgnoreSpansOrder(),
	)
}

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
	crand "crypto/rand"
	"testing"

	"github.com/open-telemetry/opentelemetry-collector-contrib/pkg/pdatatest/ptracetest"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/featuregate"
	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.opentelemetry.io/collector/pdata/ptrace"
	"go.opentelemetry.io/collector/processor/processorhelper"
	"go.opentelemetry.io/collector/processor/processortest"

	"github.com/open-telemetry/opentelemetry-lambda/collector/processor/coldstartprocessor/internal/metadata"
)

func TestProcessor(t *testing.T) {
	executionTraceID := getTraceID()
	testCases := []struct {
		input         ptrace.Traces
		expected      ptrace.Traces
		expectedError error
		desc          string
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
				span.Attributes().PutBool("faas.coldstart", true)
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
				span.Attributes().PutBool("faas.coldstart", true)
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
				span.Attributes().PutBool("faas.coldstart", true)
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
			c := newColdstartProcessor(
				nil,
				nil,
				processortest.NewNopSettings(Type),
			)
			td, err := c.processTraces(t.Context(), tc.input)
			require.Equal(t, tc.expectedError, err)

			require.Equal(t, tc.reported, c.reported)
			require.NoError(t, compareTraces(tc.expected, td))
		})
	}
}

// TestInvocationSpanMarkedColdstart covers instrumentations that mark the first invocation span
// with faas.coldstart in addition to its invocation ID. That span belongs to its own trace and must
// not be held back as the cold start span and merged into the next invocation's trace.
func TestInvocationSpanMarkedColdstart(t *testing.T) {
	c := newColdstartProcessor(
		nil,
		nil,
		processortest.NewNopSettings(Type),
	)

	first := ptrace.NewTraces()
	rs := first.ResourceSpans().AppendEmpty()
	rs.Resource().Attributes().PutStr("resource-attr", "faas-execution")
	ss := rs.ScopeSpans().AppendEmpty()
	ss.Scope().SetName("app/execution")
	span := ss.Spans().AppendEmpty()
	firstTraceID := getTraceID()
	span.SetTraceID(firstTraceID)
	span.Attributes().PutBool("faas.coldstart", true)
	span.Attributes().PutStr("faas.invocation_id", "first-invocation")

	expectedFirst := ptrace.NewTraces()
	first.CopyTo(expectedFirst)

	output, err := c.processTraces(t.Context(), first)
	require.NoError(t, err)
	require.NoError(t, compareTraces(expectedFirst, output))
	require.False(t, c.reported)

	second := ptrace.NewTraces()
	rs = second.ResourceSpans().AppendEmpty()
	rs.Resource().Attributes().PutStr("resource-attr", "faas-execution")
	ss = rs.ScopeSpans().AppendEmpty()
	ss.Scope().SetName("app/execution")
	span = ss.Spans().AppendEmpty()
	span.SetTraceID(getTraceID())
	span.Attributes().PutStr("faas.invocation_id", "second-invocation")

	expectedSecond := ptrace.NewTraces()
	second.CopyTo(expectedSecond)

	output, err = c.processTraces(t.Context(), second)
	require.NoError(t, err)
	require.NoError(t, compareTraces(expectedSecond, output))
	require.False(t, c.reported)
}

// TestInvocationSpanMarkedColdstartPairsWithInitSpan verifies that an invocation span marked with
// faas.coldstart is still recorded as the execution span, so a later init span can be paired with it.
func TestInvocationSpanMarkedColdstartPairsWithInitSpan(t *testing.T) {
	c := newColdstartProcessor(
		nil,
		nil,
		processortest.NewNopSettings(Type),
	)

	executionTraceID := getTraceID()
	invocation := ptrace.NewTraces()
	rs := invocation.ResourceSpans().AppendEmpty()
	rs.Resource().Attributes().PutStr("resource-attr", "faas-execution")
	ss := rs.ScopeSpans().AppendEmpty()
	ss.Scope().SetName("app/execution")
	span := ss.Spans().AppendEmpty()
	span.SetTraceID(executionTraceID)
	span.Attributes().PutBool("faas.coldstart", true)
	span.Attributes().PutStr("faas.invocation_id", "first-invocation")

	output, err := c.processTraces(t.Context(), invocation)
	require.NoError(t, err)
	require.Equal(t, 1, output.SpanCount())
	require.Equal(t, executionTraceID, output.ResourceSpans().At(0).ScopeSpans().At(0).Spans().At(0).TraceID())
	require.False(t, c.reported)

	initTraces := ptrace.NewTraces()
	initSpan := initTraces.ResourceSpans().AppendEmpty().ScopeSpans().AppendEmpty().Spans().AppendEmpty()
	initSpan.SetTraceID(getTraceID())
	initSpan.Attributes().PutBool("faas.coldstart", true)
	initSpan.Attributes().PutBool("faas.initialization", true)

	output, err = c.processTraces(t.Context(), initTraces)
	require.NoError(t, err)
	require.True(t, c.reported)
	require.Equal(t, 1, output.SpanCount())

	pairedSpan := output.ResourceSpans().At(0).ScopeSpans().At(0).Spans().At(0)
	require.Equal(t, executionTraceID, pairedSpan.TraceID())
	attr, ok := output.ResourceSpans().At(0).Resource().Attributes().Get("resource-attr")
	require.True(t, ok)
	require.Equal(t, "faas-execution", attr.AsString())
	require.Equal(t, "app/execution", output.ResourceSpans().At(0).ScopeSpans().At(0).Scope().Name())
}

func TestMultipleProcessTraces(t *testing.T) {
	c := newColdstartProcessor(
		nil,
		nil,
		processortest.NewNopSettings(Type),
	)
	expected := ptrace.NewTraces()
	input := ptrace.NewTraces()
	addExecutionSpan(input, getTraceID())
	input.CopyTo(expected)
	output, err := c.processTraces(t.Context(), input)
	require.NoError(t, err)
	require.NoError(t, compareTraces(expected, output))
	require.False(t, c.reported)

	input = ptrace.NewTraces()
	expected = ptrace.NewTraces()
	span := input.ResourceSpans().AppendEmpty().ScopeSpans().AppendEmpty().Spans().AppendEmpty()
	span.Attributes().PutBool("faas.coldstart", true)
	span.Attributes().PutBool("faas.initialization", true)
	input.CopyTo(expected)
	output, err = c.processTraces(t.Context(), input)
	require.NoError(t, err)
	require.Equal(t, expected.SpanCount(), output.SpanCount())
	require.Error(t, compareTraces(expected, output))
	attr, ok := output.ResourceSpans().At(0).Resource().Attributes().Get("resource-attr")
	require.True(t, ok)
	require.Equal(t, "faas-execution", attr.AsString())
	require.Equal(t, "app/execution", output.ResourceSpans().At(0).ScopeSpans().At(0).Scope().Name())
	require.True(t, c.reported)

	c = newColdstartProcessor(
		nil,
		nil,
		processortest.NewNopSettings(Type),
	)
	input = ptrace.NewTraces()
	expected = ptrace.NewTraces()
	span = input.ResourceSpans().AppendEmpty().ScopeSpans().AppendEmpty().Spans().AppendEmpty()
	span.Attributes().PutBool("faas.coldstart", true)
	span.Attributes().PutBool("faas.initialization", true)
	input.CopyTo(expected)
	output, err = c.processTraces(t.Context(), input)
	require.Error(t, err)
	require.Equal(t, 0, output.SpanCount())
	require.False(t, c.reported)

	expected = ptrace.NewTraces()
	input = ptrace.NewTraces()
	addExecutionSpan(input, getTraceID())
	input.CopyTo(expected)
	output, err = c.processTraces(t.Context(), input)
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
	tid := pcommon.TraceID{}
	_, _ = crand.Read(tid[:])
	return tid
}

func addExecutionSpan(td ptrace.Traces, id pcommon.TraceID) {
	rs := td.ResourceSpans().AppendEmpty()
	rs.Resource().Attributes().PutStr("resource-attr", "faas-execution")
	ss := rs.ScopeSpans().AppendEmpty()
	ss.Scope().SetName("app/execution")
	span := ss.Spans().AppendEmpty()
	span.SetTraceID(id)
	span.Attributes().PutStr("faas.invocation_id", "af9d5aa4-a685-4c5f-a22b-444f80b3cc28")
}

func executionSpan(span ptrace.Span, id pcommon.TraceID) {
	span.SetTraceID(id)
	span.Attributes().PutStr("faas.invocation_id", "af9d5aa4-a685-4c5f-a22b-444f80b3cc28")
}

func initializationSpan(span ptrace.Span, id pcommon.TraceID) {
	span.SetTraceID(id)
	span.Attributes().PutBool("faas.coldstart", true)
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

// setGate sets a feature gate for the duration of a test and restores its original value afterwards.
func setGate(t *testing.T, gate *featuregate.Gate, enabled bool) {
	t.Helper()
	original := gate.IsEnabled()
	require.NoError(t, featuregate.GlobalRegistry().Set(gate.ID(), enabled))
	t.Cleanup(func() {
		require.NoError(t, featuregate.GlobalRegistry().Set(gate.ID(), original))
	})
}

// ignoreLegacyAttributes enables the feature gates that stop the processor from matching the
// legacy invocation ID attribute names, for the duration of a test.
func ignoreLegacyAttributes(t *testing.T, invocation, execution bool) {
	t.Helper()
	if invocation {
		setGate(t, metadata.ProcessorColdstartIgnoreLegacyInvocationFeatureGate, true)
	}
	if execution {
		setGate(t, metadata.ProcessorColdstartIgnoreLegacyExecutionFeatureGate, true)
	}
}

func TestLegacyGatesDisabledByDefault(t *testing.T) {
	require.False(t, metadata.ProcessorColdstartIgnoreLegacyInvocationFeatureGate.IsEnabled())
	require.False(t, metadata.ProcessorColdstartIgnoreLegacyExecutionFeatureGate.IsEnabled())
}

func TestFaasInvocationIDAttributeNames(t *testing.T) {
	tests := []struct {
		name             string
		attr             string
		ignoreInvocation bool
		ignoreExecution  bool
		want             bool
	}{
		{"faas.invocation.id, defaults", "faas.invocation.id", false, false, true},
		{"faas.invocation_id, defaults", "faas.invocation_id", false, false, true},
		{"faas.execution, defaults", "faas.execution", false, false, true},
		{"faas.invocation.id, all legacy ignored", "faas.invocation.id", true, true, true},
		{"faas.invocation_id, its gate enabled", "faas.invocation_id", true, false, false},
		{"faas.invocation_id, only the other gate enabled", "faas.invocation_id", false, true, true},
		{"faas.execution, its gate enabled", "faas.execution", false, true, false},
		{"faas.execution, only the other gate enabled", "faas.execution", true, false, true},
		{"unrelated attribute", "faas.coldstart", false, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ignoreLegacyAttributes(t, tt.ignoreInvocation, tt.ignoreExecution)

			span := ptrace.NewSpan()
			span.Attributes().PutStr(tt.attr, "af9d5aa4-a685-4c5f-a22b-444f80b3cc28")

			got, ok := faasInvocationID(span)
			require.Equal(t, tt.want, ok)
			if tt.want {
				require.Equal(t, "af9d5aa4-a685-4c5f-a22b-444f80b3cc28", got.AsString())
			}
		})
	}
}

func TestPairingByInvocationIDAttributeName(t *testing.T) {
	tests := []struct {
		name             string
		attr             string
		ignoreInvocation bool
		ignoreExecution  bool
		wantPaired       bool
	}{
		{"faas.invocation.id", "faas.invocation.id", false, false, true},
		{"faas.invocation_id", "faas.invocation_id", false, false, true},
		{"faas.execution", "faas.execution", false, false, true},
		{"faas.invocation.id with all legacy gates enabled", "faas.invocation.id", true, true, true},
		{"faas.invocation_id with its gate enabled", "faas.invocation_id", true, false, false},
		{"faas.execution with its gate enabled", "faas.execution", false, true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ignoreLegacyAttributes(t, tt.ignoreInvocation, tt.ignoreExecution)

			c := newColdstartProcessor(nil, nil, processortest.NewNopSettings(Type))

			// The cold start span arrives first and is held back until its execution span shows up.
			input := ptrace.NewTraces()
			coldstart := input.ResourceSpans().AppendEmpty().ScopeSpans().AppendEmpty().Spans().AppendEmpty()
			coldstart.Attributes().PutBool("faas.coldstart", true)
			_, err := c.processTraces(t.Context(), input)
			require.ErrorIs(t, err, processorhelper.ErrSkipProcessingData)

			executionTraceID := getTraceID()
			input = ptrace.NewTraces()
			execSpan := input.ResourceSpans().AppendEmpty().ScopeSpans().AppendEmpty().Spans().AppendEmpty()
			execSpan.SetTraceID(executionTraceID)
			execSpan.Attributes().PutStr(tt.attr, "af9d5aa4-a685-4c5f-a22b-444f80b3cc28")

			output, err := c.processTraces(t.Context(), input)
			require.NoError(t, err)
			require.Equal(t, tt.wantPaired, c.reported)

			if tt.wantPaired {
				// The held cold start span is released and joins the execution span's trace.
				require.Equal(t, 2, output.SpanCount())
				spans := output.ResourceSpans().At(0).ScopeSpans().At(0).Spans()
				for i := 0; i < spans.Len(); i++ {
					require.Equal(t, executionTraceID, spans.At(i).TraceID())
				}
			} else {
				// The execution span is not recognised, so the cold start span stays held back.
				require.Equal(t, 1, output.SpanCount())
			}
		})
	}
}

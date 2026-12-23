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

package coldstartprocessor

import (
	"testing"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/featuregate"
	"go.opentelemetry.io/collector/pdata/ptrace"
	"go.opentelemetry.io/collector/processor/processorhelper"
	"go.opentelemetry.io/collector/processor/processortest"
)

const (
	supportLegacyInvocationID = "processor.coldstart.supportLegacyInvocation"
	supportLegacyExecutionID  = "processor.coldstart.supportLegacyExecution"
)

// setGate sets a feature gate for the duration of a test and restores its default afterwards.
func setGate(t *testing.T, id string, enabled bool) {
	t.Helper()
	require.NoError(t, featuregate.GlobalRegistry().Set(id, enabled))
	t.Cleanup(func() {
		require.NoError(t, featuregate.GlobalRegistry().Set(id, !enabled))
	})
}

func TestLegacyGatesEnabledByDefault(t *testing.T) {
	require.True(t, supportLegacyInvocation.IsEnabled())
	require.True(t, supportLegacyExecution.IsEnabled())
}

func TestFaasInvocationIDAttributeNames(t *testing.T) {
	tests := []struct {
		name              string
		attr              string
		disableInvocation bool
		disableExecution  bool
		want              bool
	}{
		{"faas.invocation.id, defaults", "faas.invocation.id", false, false, true},
		{"faas.invocation_id, defaults", "faas.invocation_id", false, false, true},
		{"faas.execution, defaults", "faas.execution", false, false, true},
		{"faas.invocation.id, all legacy disabled", "faas.invocation.id", true, true, true},
		{"faas.invocation_id, its gate disabled", "faas.invocation_id", true, false, false},
		{"faas.invocation_id, only the other gate disabled", "faas.invocation_id", false, true, true},
		{"faas.execution, its gate disabled", "faas.execution", false, true, false},
		{"faas.execution, only the other gate disabled", "faas.execution", true, false, true},
		{"unrelated attribute", "faas.coldstart", false, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.disableInvocation {
				setGate(t, supportLegacyInvocationID, false)
			}
			if tt.disableExecution {
				setGate(t, supportLegacyExecutionID, false)
			}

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
		name              string
		attr              string
		disableInvocation bool
		disableExecution  bool
		wantPaired        bool
	}{
		{"faas.invocation.id", "faas.invocation.id", false, false, true},
		{"faas.invocation_id", "faas.invocation_id", false, false, true},
		{"faas.execution", "faas.execution", false, false, true},
		{"faas.invocation.id with all legacy gates disabled", "faas.invocation.id", true, true, true},
		{"faas.invocation_id with its gate disabled", "faas.invocation_id", true, false, false},
		{"faas.execution with its gate disabled", "faas.execution", false, true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.disableInvocation {
				setGate(t, supportLegacyInvocationID, false)
			}
			if tt.disableExecution {
				setGate(t, supportLegacyExecutionID, false)
			}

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

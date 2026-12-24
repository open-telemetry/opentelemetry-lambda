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

package telemetryapireceiver // import "github.com/open-telemetry/opentelemetry-lambda/collector/receiver/telemetryapireceiver"

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/featuregate"
	"go.opentelemetry.io/collector/pdata/pcommon"

	"github.com/open-telemetry/opentelemetry-lambda/collector/receiver/telemetryapireceiver/internal/metadata"
)

// setGate sets a feature gate for the duration of a test.
func setGate(t *testing.T, gate *featuregate.Gate, enabled bool) {
	t.Helper()
	previous := gate.IsEnabled()
	require.NoError(t, featuregate.GlobalRegistry().Set(gate.ID(), enabled))
	t.Cleanup(func() {
		require.NoError(t, featuregate.GlobalRegistry().Set(gate.ID(), previous))
	})
}

func TestPutFaaSInvocationID(t *testing.T) {
	const invocationID = "af9d5aa4-a685-4c5f-a22b-444f80b3cc28"

	tests := []struct {
		name          string
		emitV1450     bool
		dontEmitV1400 bool
		expected      map[string]any
	}{
		{
			name:     "default emits only the v1.40.0 attribute",
			expected: map[string]any{"faas.invocation_id": invocationID},
		},
		{
			name:      "EmitSemConvV1450 adds the v1.45.0 attribute",
			emitV1450: true,
			expected: map[string]any{
				"faas.invocation_id": invocationID,
				"faas.invocation.id": invocationID,
			},
		},
		{
			name:          "EmitSemConvV1450 and DontEmitSemConvV1400 emit only the v1.45.0 attribute",
			emitV1450:     true,
			dontEmitV1400: true,
			expected:      map[string]any{"faas.invocation.id": invocationID},
		},
		{
			name:          "DontEmitSemConvV1400 alone emits no invocation id",
			dontEmitV1400: true,
			expected:      map[string]any{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setGate(t, metadata.ReceiverTelemetryapiEmitSemConvV1450FeatureGate, tt.emitV1450)
			setGate(t, metadata.ReceiverTelemetryapiDontEmitSemConvV1400FeatureGate, tt.dontEmitV1400)

			attributes := pcommon.NewMap()
			putFaaSInvocationID(attributes, invocationID)

			assert.Equal(t, tt.expected, attributes.AsRaw())
		})
	}
}

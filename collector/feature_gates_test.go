// Copyright The OpenTelemetry Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/featuregate"
)

func TestConfigureFeatureGates(t *testing.T) {
	// Use existing gates without depending on a specific component or gate ID.
	registry := featuregate.GlobalRegistry()
	var alpha, beta *featuregate.Gate
	registry.VisitAll(func(g *featuregate.Gate) {
		if g.Stage() == featuregate.StageAlpha {
			alpha = g
		}
		if g.Stage() == featuregate.StageBeta {
			beta = g
		}
	})
	require.NotNil(t, alpha)
	require.NotNil(t, beta)

	for _, tt := range []struct {
		name      string
		value     string
		wantAlpha bool
		wantBeta  bool
	}{
		{name: "empty", wantBeta: true},
		{name: "enable", value: alpha.ID(), wantAlpha: true, wantBeta: true},
		{name: "disable", value: "-" + beta.ID()},
		{name: "multiple", value: "+" + alpha.ID() + ",-" + beta.ID(), wantAlpha: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			for _, gate := range []*featuregate.Gate{alpha, beta} {
				original := gate.IsEnabled()
				t.Cleanup(func() {
					assert.NoError(t, registry.Set(gate.ID(), original))
				})
			}
			t.Setenv("OTEL_LAMBDA_FEATUREGATES", tt.value)
			require.NoError(t, configureFeatureGates())
			assert.Equal(t, tt.wantAlpha, alpha.IsEnabled())
			assert.Equal(t, tt.wantBeta, beta.IsEnabled())
		})
	}
}

func TestConfigureFeatureGatesUnknown(t *testing.T) {
	t.Setenv("OTEL_LAMBDA_FEATUREGATES", "test.unknown")
	require.ErrorContains(t, configureFeatureGates(), "test.unknown")
}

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

package collector

import (
	"testing"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/component"
	"go.opentelemetry.io/collector/confmap"
	"go.opentelemetry.io/collector/otelcol"
	"go.uber.org/zap"

	"github.com/open-telemetry/opentelemetry-lambda/collector/lambdacomponents"
)

// Check the standard sending_queue for every exporter type and alias in this build.
func TestExporterSendingQueue(t *testing.T) {
	factories, err := lambdacomponents.Components("test")
	require.NoError(t, err)
	if len(factories.Exporters) == 0 {
		t.Skip("no exporters registered in this build")
	}

	type testCase struct {
		name      string
		config    string
		wantQueue bool
	}
	for typ, factory := range factories.Exporters {
		id := component.NewIDWithName(typ, "test")
		defaults := confmap.New()
		require.NoError(t, defaults.Marshal(factory.CreateDefaultConfig()))

		cases := []testCase{{name: "empty", config: "{}"}}
		// Exporters such as Prometheus Remote Write use a different queue key.
		if _, ok := defaults.ToStringMap()["sending_queue"]; ok {
			// The converter leaves the debug exporter's opt-in queue alone.
			cases = append(cases,
				testCase{name: "enabled", config: "{sending_queue: {enabled: true}}", wantQueue: factory.Type().String() == "debug"},
				testCase{name: "disabled", config: "{sending_queue: {enabled: false}}"},
			)
		}
		for _, tc := range cases {
			t.Run(typ.String()+"/"+tc.name, func(t *testing.T) {
				t.Setenv("OPENTELEMETRY_COLLECTOR_CONFIG_URI", "yaml:exporters: {"+id.String()+": "+tc.config+"}")
				c := NewCollector(zap.NewNop(), factories, "test", testConfig(t).Settings)
				provider, err := otelcol.NewConfigProvider(c.cfgProSet)
				require.NoError(t, err)
				cfg, err := provider.Get(t.Context(), factories)
				require.NoError(t, provider.Shutdown(t.Context()))
				require.NoError(t, err)
				require.Contains(t, cfg.Exporters, id)

				// A disabled exporterhelper queue marshals as nil.
				effective := confmap.New()
				require.NoError(t, effective.Marshal(cfg.Exporters[id]))
				if tc.wantQueue {
					require.NotNil(t, effective.Get("sending_queue"))
				} else {
					require.Nil(t, effective.Get("sending_queue"), "exporter %s still has a sending queue", id)
				}
			})
		}
	}
}

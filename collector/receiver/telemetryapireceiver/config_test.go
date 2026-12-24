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
	"fmt"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/component"
	"go.opentelemetry.io/collector/confmap"
	"go.opentelemetry.io/collector/confmap/confmaptest"

	"github.com/open-telemetry/opentelemetry-lambda/collector/receiver/telemetryapireceiver/internal/metadata"
)

func TestLoadConfig(t *testing.T) {
	t.Parallel()

	// Helper function to create expected Config
	createExpectedConfig := func(types []string) *Config {
		return &Config{
			MetricsBuilderConfig: metadata.NewDefaultMetricsBuilderConfig(),
			LogsBuilderConfig:    metadata.DefaultLogsBuilderConfig(),
			Port:                 12345,
			Types:                types,
			MetricsTemporality:   "",
			ExportIntervalMs:     60000,
			MaxReadRetries:       3,
		}
	}

	tests := []struct {
		expected component.Config
		id       component.ID
		name     string
	}{
		{
			name:     "default",
			id:       component.NewID(component.MustNewType("telemetryapi")),
			expected: NewFactory().CreateDefaultConfig(),
		},
		{
			name:     "all types",
			id:       component.NewIDWithName(component.MustNewType("telemetryapi"), "1"),
			expected: createExpectedConfig([]string{platform, function, extension}),
		},
		{
			name:     "platform only",
			id:       component.NewIDWithName(component.MustNewType("telemetryapi"), "2"),
			expected: createExpectedConfig([]string{platform}),
		},
		{
			name:     "function only",
			id:       component.NewIDWithName(component.MustNewType("telemetryapi"), "3"),
			expected: createExpectedConfig([]string{function}),
		},
		{
			name:     "extension only",
			id:       component.NewIDWithName(component.MustNewType("telemetryapi"), "4"),
			expected: createExpectedConfig([]string{extension}),
		},
		{
			name:     "platform and function",
			id:       component.NewIDWithName(component.MustNewType("telemetryapi"), "5"),
			expected: createExpectedConfig([]string{platform, function}),
		},
		{
			name:     "platform and extension",
			id:       component.NewIDWithName(component.MustNewType("telemetryapi"), "6"),
			expected: createExpectedConfig([]string{platform, extension}),
		},
		{
			name:     "function and extension",
			id:       component.NewIDWithName(component.MustNewType("telemetryapi"), "7"),
			expected: createExpectedConfig([]string{function, extension}),
		},
		{
			name:     "empty types",
			id:       component.NewIDWithName(component.MustNewType("telemetryapi"), "8"),
			expected: createExpectedConfig([]string{}),
		},
		{
			name:     "function and extension (alternative syntax)",
			id:       component.NewIDWithName(component.MustNewType("telemetryapi"), "9"),
			expected: createExpectedConfig([]string{function, extension}),
		},
		{
			name:     "function and extension (another syntax)",
			id:       component.NewIDWithName(component.MustNewType("telemetryapi"), "10"),
			expected: createExpectedConfig([]string{function, extension}),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cm, err := confmaptest.LoadConf(filepath.Join("testdata", "config.yaml"))
			require.NoError(t, err)

			factory := NewFactory()
			cfg := factory.CreateDefaultConfig()

			sub, err := cm.Sub(tt.id.String())
			require.NoError(t, err)
			require.NoError(t, sub.Unmarshal(cfg))
			require.NoError(t, confmap.Validate(cfg))

			require.Equal(t, tt.expected, cfg)
		})
	}
}

func TestValidate(t *testing.T) {
	testCases := []struct {
		expectedErr error
		cfg         *Config
		desc        string
	}{
		{
			desc:        "valid config",
			cfg:         &Config{},
			expectedErr: nil,
		},
		{
			desc: "invalid config",
			cfg: &Config{
				Types: []string{"invalid"},
			},
			expectedErr: fmt.Errorf("unknown extension type: invalid"),
		},
		{
			desc: "negative max read retries",
			cfg: &Config{
				MaxReadRetries: -1,
			},
			expectedErr: fmt.Errorf("max_read_retries value must be greater than or equal to 0"),
		},
		{
			desc: "log report with encoding",
			cfg: &Config{
				Encoding:  component.MustNewID("telemetry_api_encoding"),
				LogReport: true,
			},
			expectedErr: fmt.Errorf("log_report cannot be used with encoding, set it on the encoding extension instead"),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.desc, func(t *testing.T) {
			actualErr := validateReceiverConfig(tc.cfg)
			if tc.expectedErr != nil {
				require.EqualError(t, actualErr, tc.expectedErr.Error())
			} else {
				require.NoError(t, actualErr)
			}
		})
	}
}

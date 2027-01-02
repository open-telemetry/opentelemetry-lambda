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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/confmap"
	"go.opentelemetry.io/collector/exporter/exportertest"
	"go.opentelemetry.io/collector/otelcol"
	"go.opentelemetry.io/collector/receiver/receivertest"
	"go.opentelemetry.io/collector/service/telemetry/otelconftelemetry"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

func TestCollectorConfigLogLevelSuppressesCollectorInfoLogs(t *testing.T) {
	t.Setenv("OPENTELEMETRY_COLLECTOR_CONFIG_URI", "file:testdata/config-error-level.yaml")

	collectorLogs := &observer.ObservedLogs{}
	collector := NewCollector(zap.NewNop(), testFactories(t), "test", testConfig(t).Settings)
	collector.coreFunc = func(levelEnabler zapcore.LevelEnabler) zapcore.Core {
		var collectorObservedCore zapcore.Core
		collectorObservedCore, collectorLogs = observer.New(levelEnabler)
		return collectorObservedCore
	}

	ctx := t.Context()
	err := collector.Start(ctx)
	require.NoError(t, err)

	err = collector.Stop()
	require.NoError(t, err)

	// If the collector config log level is respected, there are no INFO logs
	infoLogs := collectorLogs.FilterLevelExact(zapcore.InfoLevel).All()
	assert.Empty(t, infoLogs,
		"INFO logs from the collector should be suppressed when config sets level: error")
}

func TestExtensionLogLevelDoesNotSuppressCollectorLogs(t *testing.T) {
	t.Setenv("OPENTELEMETRY_COLLECTOR_CONFIG_URI", "file:testdata/config-info-level.yaml")

	extensionObservedCore, extensionLogs := observer.New(zapcore.ErrorLevel)
	collectorLogs := &observer.ObservedLogs{}
	collector := NewCollector(zap.New(extensionObservedCore), testFactories(t), "test", testConfig(t).Settings)
	collector.coreFunc = func(levelEnabler zapcore.LevelEnabler) zapcore.Core {
		var collectorObservedCore zapcore.Core
		collectorObservedCore, collectorLogs = observer.New(levelEnabler)
		return collectorObservedCore
	}

	ctx := t.Context()
	err := collector.Start(ctx)
	require.NoError(t, err)

	err = collector.Stop()
	require.NoError(t, err)

	assert.NotEmpty(t, collectorLogs.FilterLevelExact(zapcore.InfoLevel).All(),
		"INFO logs from the collector should be emitted when collector config sets level: info")
	assert.Empty(t, extensionLogs.All(), "collector logs should not be written through the extension logger core")
}

func TestCollectorLogLevelDoesNotSuppressExtensionLogs(t *testing.T) {
	t.Setenv("OPENTELEMETRY_COLLECTOR_CONFIG_URI", "file:testdata/config-error-level.yaml")

	extensionObservedCore, extensionLogs := observer.New(zapcore.InfoLevel)
	collector := NewCollector(zap.New(extensionObservedCore), testFactories(t), "test", testConfig(t).Settings)
	collector.coreFunc = func(levelEnabler zapcore.LevelEnabler) zapcore.Core {
		collectorObservedCore, _ := observer.New(levelEnabler)
		return collectorObservedCore
	}

	ctx := t.Context()
	err := collector.Start(ctx)
	require.NoError(t, err)

	collector.logger.Info("extension log")

	err = collector.Stop()
	require.NoError(t, err)

	assert.Len(t, extensionLogs.FilterMessage("extension log").All(), 1,
		"extension logs should be controlled by the extension logger, not collector config")
}

func TestStartReturnsConfigError(t *testing.T) {
	t.Setenv("OPENTELEMETRY_COLLECTOR_CONFIG_URI", "file:testdata/config-invalid.yaml")

	cfg := testConfig(t)

	// Losing the error depends on goroutine timing, so check several times.
	for range 20 {
		collector := NewCollector(zap.NewNop(), testFactories(t), "test", cfg.Settings)
		collector.coreFunc = func(levelEnabler zapcore.LevelEnabler) zapcore.Core {
			collectorObservedCore, _ := observer.New(levelEnabler)
			return collectorObservedCore
		}

		err := collector.Start(t.Context())
		require.ErrorContains(t, err, "'service.telemetry.metrics' decoding failed")
	}
}

func testFactories(t *testing.T) otelcol.Factories {
	receivers, err := otelcol.MakeFactoryMap(receivertest.NewNopFactory())
	require.NoError(t, err)
	exporters, err := otelcol.MakeFactoryMap(exportertest.NewNopFactory())
	require.NoError(t, err)

	return otelcol.Factories{
		Receivers: receivers,
		Exporters: exporters,
		Telemetry: otelconftelemetry.NewFactory(),
	}
}

func testConfig(t *testing.T) Config {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Lambda-Extension-Identifier", "test-extension")
		_, _ = w.Write([]byte("{}"))
	}))
	defer server.Close()
	t.Setenv("AWS_LAMBDA_RUNTIME_API", strings.TrimPrefix(server.URL, "http://"))
	cfg, err := NewConfig(t.Context(), zap.NewNop())
	require.NoError(t, err)
	return cfg
}

func TestCollectorLambdaRegistration(t *testing.T) {
	t.Setenv("AWS_LAMBDA_INITIALIZATION_TYPE", "on-demand")
	t.Setenv("OPENTELEMETRY_COLLECTOR_CONFIG_URI", "yaml:account: ${awslambda:extensionAPI}")
	cfg := testConfig(t)
	require.Equal(t, "test-extension", cfg.ExtensionID)
	require.True(t, cfg.EnableListener)
	resolver, err := confmap.NewResolver(cfg.Settings.ResolverSettings)
	require.NoError(t, err)
	defer func() { assert.NoError(t, resolver.Shutdown(t.Context())) }()
	// The runtime omitted the account ID. Resolution must reuse that result
	// even though the registration endpoint is no longer available.
	_, err = resolver.Resolve(t.Context())
	require.ErrorContains(t, err, "did not return an account ID")
}

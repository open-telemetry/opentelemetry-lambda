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
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/component"
	"go.opentelemetry.io/collector/component/componenttest"
	"go.opentelemetry.io/collector/consumer"
	"go.opentelemetry.io/collector/consumer/consumertest"
	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.opentelemetry.io/collector/pdata/plog"
	"go.opentelemetry.io/collector/pdata/pmetric"
	"go.opentelemetry.io/collector/pdata/ptrace"
	"go.opentelemetry.io/collector/receiver/receivertest"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/open-telemetry/opentelemetry-lambda/collector/receiver/telemetryapireceiver/internal/metadata"
)

func TestDecodeErrorBodyLoggingIsConfigurable(t *testing.T) {
	const body = "invalid json"

	for _, captureBody := range []bool{false, true} {
		t.Run(fmt.Sprintf("capture_body_%t", captureBody), func(t *testing.T) {
			core, observedLogs := observer.New(zap.ErrorLevel)
			r := &telemetryAPIReceiver{
				logger:         zap.New(core),
				logRequestBody: captureBody,
			}

			request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
			response := httptest.NewRecorder()
			r.httpHandler(response, request)

			require.Equal(t, http.StatusOK, response.Code)
			require.Len(t, observedLogs.All(), 1)
			fields := observedLogs.All()[0].ContextMap()
			require.EqualValues(t, len(body), fields["http.request.body.size"])
			require.Equal(t, "encoding/json.SyntaxError", fields["exception.type"])
			require.Contains(t, fields, "json.decode.offset")
			if captureBody {
				require.Equal(t, body, fields["http.request.body.content"])
			} else {
				require.NotContains(t, fields, "http.request.body.content")
			}
		})
	}
}

func TestBodyReadErrorRetriesThenAcknowledgesAndResets(t *testing.T) {
	cfg := createDefaultConfig().(*Config)
	r := newTelemetryAPIReceiver(cfg, receivertest.NewNopSettings(Type))
	for i := 1; i <= 4; i++ {
		request := httptest.NewRequest(http.MethodPost, "/", http.NoBody)
		request.Body = errorReadCloser{}
		response := httptest.NewRecorder()
		r.httpHandler(response, request)

		if i <= 3 {
			require.Equal(t, http.StatusBadRequest, response.Code)
		} else {
			require.Equal(t, http.StatusOK, response.Code)
		}
	}

	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("[]"))
	response := httptest.NewRecorder()
	r.httpHandler(response, request)
	require.Equal(t, http.StatusOK, response.Code)

	request = httptest.NewRequest(http.MethodPost, "/", http.NoBody)
	request.Body = errorReadCloser{}
	response = httptest.NewRecorder()
	r.httpHandler(response, request)
	require.Equal(t, http.StatusBadRequest, response.Code)
}

type errorReadCloser struct{}

func (errorReadCloser) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }
func (errorReadCloser) Close() error             { return nil }

func TestListenOnAddress(t *testing.T) {
	testCases := []struct {
		testFunc func(*testing.T)
		desc     string
	}{
		{
			desc: "listen on address without AWS_SAM_LOCAL env variable",
			testFunc: func(t *testing.T) {
				addr := listenOnAddress()
				require.Equal(t, "sandbox.localdomain", addr)
			},
		},
		{
			desc: "listen on address with AWS_SAM_LOCAL env variable",
			testFunc: func(t *testing.T) {
				t.Setenv("AWS_SAM_LOCAL", "true")
				addr := listenOnAddress()
				require.Empty(t, addr)
			},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.desc, tc.testFunc)
	}
}

func TestBindListener(t *testing.T) {
	t.Setenv("AWS_SAM_LOCAL", "true")

	t.Run("dynamic port allocation", func(t *testing.T) {
		cfg := defaultTestConfig()
		cfg.Port = 0
		r := newTelemetryAPIReceiver(cfg, receivertest.NewNopSettings(Type))
		listener, addr, err := r.bindListener()
		require.NoError(t, err)
		require.NotEmpty(t, addr)
		require.NotNil(t, listener)
		t.Cleanup(func() { require.NoError(t, listener.Close()) })
		require.Contains(t, addr, ":")
	})

	t.Run("specific port", func(t *testing.T) {
		cfg := defaultTestConfig()
		cfg.Port = 4325
		r := newTelemetryAPIReceiver(cfg, receivertest.NewNopSettings(Type))
		listener, addr, err := r.bindListener()
		require.NoError(t, err)
		require.NotNil(t, listener)
		t.Cleanup(func() { require.NoError(t, listener.Close()) })
		require.Contains(t, addr, ":4325")
	})
}

type mockConsumer struct {
	metricBatches []pmetric.Metrics
	consumed      int
}

func defaultTestConfig() *Config {
	return createDefaultConfig().(*Config)
}

func (c *mockConsumer) ConsumeTraces(_ context.Context, td ptrace.Traces) error {
	c.consumed += td.SpanCount()
	return nil
}

func (*mockConsumer) ConsumeLogs(_ context.Context, _ plog.Logs) error {
	return nil
}

func (c *mockConsumer) ConsumeMetrics(_ context.Context, md pmetric.Metrics) error {
	c.metricBatches = append(c.metricBatches, md)
	return nil
}

func (*mockConsumer) Capabilities() consumer.Capabilities {
	return consumer.Capabilities{MutatesData: true}
}

func TestRecordMetrics(t *testing.T) {
	r := newTelemetryAPIReceiver(
		defaultTestConfig(),
		receivertest.NewNopSettings(Type),
	)

	slice := []event{
		{
			Type: "platform.initStart",
			Record: map[string]any{
				"functionName": "test-func",
			},
		},
		{
			Type: "platform.runtimeDone",
			Record: map[string]any{
				"status": "success",
				"metrics": map[string]any{
					"durationMs": 100.0,
				},
			},
		},
	}

	r.recordMetrics(slice)

	c := &mockConsumer{}
	r.registerMetricsConsumer(c)
	err := r.flushMetrics(t.Context())
	require.NoError(t, err)

	require.Len(t, c.metricBatches, 1)
	metrics := c.metricBatches[0]
	require.Equal(t, 3, metrics.MetricCount()) // coldstarts, invocations and duration

	foundColdstart := false
	foundInvocation := false
	foundDuration := false
	rm := metrics.ResourceMetrics().At(0)
	require.Zero(t, rm.Resource().Attributes().Len())
	sm := rm.ScopeMetrics().At(0)
	for i := 0; i < sm.Metrics().Len(); i++ {
		m := sm.Metrics().At(i)
		if m.Name() == "faas.coldstarts" {
			foundColdstart = true
		}
		if m.Name() == "faas.invocations" {
			foundInvocation = true
		}
		if m.Name() == "faas.invoke_duration" {
			foundDuration = true
		}
	}
	require.True(t, foundColdstart)
	require.True(t, foundInvocation)
	require.True(t, foundDuration)
}

func TestRecordMetricsRespectsDisabledMetric(t *testing.T) {
	config := metadata.NewDefaultMetricsBuilderConfig()
	config.Metrics.FaasColdstarts.Enabled = false
	cfg := defaultTestConfig()
	cfg.MetricsBuilderConfig = config
	r := newTelemetryAPIReceiver(
		cfg,
		receivertest.NewNopSettings(Type),
	)

	r.recordMetrics([]event{{
		Type:   "platform.initStart",
		Record: map[string]any{},
	}})
	c := &mockConsumer{}
	r.registerMetricsConsumer(c)
	require.NoError(t, r.flushMetrics(t.Context()))

	require.Empty(t, c.metricBatches)
}

func TestNewTelemetryAPIReceiverPreservesAllMetricsDisabled(t *testing.T) {
	cfg := defaultTestConfig()
	cfg.Metrics.FaasColdstarts.Enabled = false
	cfg.Metrics.FaasErrors.Enabled = false
	cfg.Metrics.FaasInitDuration.Enabled = false
	cfg.Metrics.FaasInvocations.Enabled = false
	cfg.Metrics.FaasInvokeDuration.Enabled = false
	cfg.Metrics.FaasMemUsage.Enabled = false
	cfg.Metrics.FaasTimeouts.Enabled = false

	r := newTelemetryAPIReceiver(cfg, receivertest.NewNopSettings(Type))
	require.Equal(t, metadata.MetricsConfig{}, r.metricsConfig)
}

func TestMetricTimestampMatchesEventTime(t *testing.T) {
	cfg := defaultTestConfig()
	cfg.ExportIntervalMs = 60000
	r := newTelemetryAPIReceiver(
		cfg,
		receivertest.NewNopSettings(Type),
	)
	c := &mockConsumer{}
	r.registerMetricsConsumer(c)

	const earliest = "2006-01-02T15:04:04.000Z"
	const latest = "2006-01-02T15:04:05.000Z"

	slice := []event{
		{
			Time: earliest,
			Type: "platform.initStart",
			Record: map[string]any{
				"functionName": "test-func",
			},
		},
		{
			Time: latest,
			Type: "platform.runtimeDone",
			Record: map[string]any{
				"status": "success",
				"metrics": map[string]any{
					"durationMs": 100.0,
				},
			},
		},
	}
	r.recordMetrics(slice)

	err := r.flushMetrics(t.Context())
	require.NoError(t, err)
	require.Len(t, c.metricBatches, 1)

	expected, err := time.Parse(time.RFC3339, latest)
	require.NoError(t, err)
	expectedTS := pcommon.NewTimestampFromTime(expected)

	sm := c.metricBatches[0].ResourceMetrics().At(0).ScopeMetrics().At(0)
	require.Positive(t, sm.Metrics().Len())
	for i := 0; i < sm.Metrics().Len(); i++ {
		m := sm.Metrics().At(i)
		switch m.Type() {
		case pmetric.MetricTypeSum:
			dps := m.Sum().DataPoints()
			for j := 0; j < dps.Len(); j++ {
				require.Equal(t, expectedTS, dps.At(j).Timestamp(), "sum metric %q dp %d", m.Name(), j)
			}
		case pmetric.MetricTypeHistogram:
			dps := m.Histogram().DataPoints()
			for j := 0; j < dps.Len(); j++ {
				require.Equal(t, expectedTS, dps.At(j).Timestamp(), "histogram metric %q dp %d", m.Name(), j)
			}
		case pmetric.MetricTypeGauge, pmetric.MetricTypeExponentialHistogram, pmetric.MetricTypeSummary:
			t.Fatalf("unexpected metric type %q for metric %q", m.Type(), m.Name())
		}
	}
}

func TestFlushMetricsIntervalImmediate(t *testing.T) {
	// Test immediate flush when interval = 0
	cfg := defaultTestConfig()
	cfg.ExportIntervalMs = 0
	r := newTelemetryAPIReceiver(
		cfg,
		receivertest.NewNopSettings(Type),
	)
	c := &mockConsumer{}
	r.registerMetricsConsumer(c)

	req := httptest.NewRequest(http.MethodPost, "http://localhost/", strings.NewReader(`[{"time":"2006-01-02T15:04:04.000Z", "type":"platform.initStart", "record": {"foo":"bar"}}]`))
	r.httpHandler(httptest.NewRecorder(), req)
	require.Len(t, c.metricBatches, 1)
}

func TestFlushMetricsIntervalDelayed(t *testing.T) {
	// Test delayed flush when interval > 0
	cfg := defaultTestConfig()
	cfg.ExportIntervalMs = 60000
	r := newTelemetryAPIReceiver(
		cfg,
		receivertest.NewNopSettings(Type),
	)
	c := &mockConsumer{}
	r.registerMetricsConsumer(c)

	req := httptest.NewRequest(http.MethodPost, "http://localhost/", strings.NewReader(`[{"time":"2006-01-02T15:04:04.000Z", "type":"platform.initStart", "record": {"foo":"bar"}}]`))
	r.httpHandler(httptest.NewRecorder(), req)
	require.Empty(t, c.metricBatches)

	err := r.flushMetrics(t.Context())
	require.NoError(t, err)
	require.Len(t, c.metricBatches, 1)
}

func TestShutdownFlushesMetrics(t *testing.T) {
	cfg := defaultTestConfig()
	cfg.ExportIntervalMs = 60000
	r := newTelemetryAPIReceiver(
		cfg,
		receivertest.NewNopSettings(Type),
	)
	c := &mockConsumer{}
	r.registerMetricsConsumer(c)

	req := httptest.NewRequest(http.MethodPost, "http://localhost/", strings.NewReader(`[{"time":"2006-01-02T15:04:04.000Z", "type":"platform.initStart", "record": {"foo":"bar"}}]`))
	r.httpHandler(httptest.NewRecorder(), req)
	require.Empty(t, c.metricBatches)

	err := r.Shutdown(t.Context())
	require.NoError(t, err)
	require.Len(t, c.metricBatches, 1)
}

func TestFlushMetricsNilConsumer(t *testing.T) {
	r := newTelemetryAPIReceiver(
		defaultTestConfig(),
		receivertest.NewNopSettings(Type),
	)

	slice := []event{
		{
			Type: "platform.initStart",
			Record: map[string]any{
				"functionName": "test-func",
			},
		},
	}
	r.recordMetrics(slice)

	err := r.flushMetrics(t.Context())
	require.NoError(t, err)
}

func TestFlushMetricsNoData(t *testing.T) {
	r := newTelemetryAPIReceiver(
		defaultTestConfig(),
		receivertest.NewNopSettings(Type),
	)
	c := &mockConsumer{}
	r.registerMetricsConsumer(c)

	err := r.flushMetrics(t.Context())
	require.NoError(t, err)
	require.Empty(t, c.metricBatches)
}

func TestHandler(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		desc          string
		body          string
		expectedSpans int
	}{
		{
			desc: "empty body",
			body: `{}`,
		},
		{
			desc: "invalid json",
			body: `invalid json`,
		},
		{
			desc: "valid event",
			body: `[{"time":"", "type":"", "record": {}}]`,
		},
		{
			desc: "valid event",
			body: `[{"time":"", "type":"platform.initStart", "record": {}}]`,
		},
		{
			desc: "valid start/end events",
			body: `[
				{"time":"2006-01-02T15:04:04.000Z", "type":"platform.initStart", "record": {}},
				{"time":"2006-01-02T15:04:05.000Z", "type":"platform.initRuntimeDone", "record": {}}
			]`,
			expectedSpans: 1,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.desc, func(t *testing.T) {
			consumer := mockConsumer{}
			r := newTelemetryAPIReceiver(
				defaultTestConfig(),
				receivertest.NewNopSettings(Type),
			)
			r.registerTracesConsumer(&consumer)
			req := httptest.NewRequest(http.MethodPost,
				"http://localhost:53612/someevent", strings.NewReader(tc.body))
			rec := httptest.NewRecorder()
			r.httpHandler(rec, req)
			require.Equal(t, tc.expectedSpans, consumer.consumed)
		})
	}
}

func TestHandlerLogs(t *testing.T) {
	runtimeAPI := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer runtimeAPI.Close()
	t.Setenv("AWS_LAMBDA_RUNTIME_API", runtimeAPI.Listener.Addr().String())
	t.Setenv("AWS_SAM_LOCAL", "true")

	const body = `[
        {"time":"2022-10-12T00:03:50.000Z", "type":"function", "record": "log line"},
        {"time":"2022-10-12T00:03:51.000Z", "type":"platform.report", "record": {"requestId": "test-id"}}
    ]`

	testCases := []struct {
		desc           string
		expected       []string
		updateEnabled  bool
		summaryEnabled bool
		logReport      bool
	}{
		{
			desc:          "summary disabled by default",
			expected:      []string{"log line"},
			updateEnabled: true,
		},
		{
			desc:           "summary enabled",
			expected:       []string{"log line", "REPORT RequestId: test-id"},
			updateEnabled:  true,
			summaryEnabled: true,
		},
		{
			desc:          "legacy log report enabled",
			expected:      []string{"log line", "REPORT RequestId: test-id"},
			updateEnabled: true,
			logReport:     true,
		},
		{
			desc:     "update disabled but function logs preserved",
			expected: []string{"log line"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.desc, func(t *testing.T) {
			cfg := defaultTestConfig()
			cfg.Events.FaasInvocationUpdate.Enabled = tc.updateEnabled
			cfg.Events.FaasInvocationSummary.Enabled = tc.summaryEnabled
			cfg.LogReport = tc.logReport

			r := newTelemetryAPIReceiver(cfg, receivertest.NewNopSettings(Type))
			sink := &consumertest.LogsSink{}
			r.registerLogsConsumer(sink)

			require.NoError(t, r.Start(t.Context(), componenttest.NewNopHost()))
			defer func() {
				require.NoError(t, r.Shutdown(t.Context()))
			}()

			req := httptest.NewRequest(
				http.MethodPost,
				"http://localhost/someevent",
				strings.NewReader(body),
			)
			r.httpHandler(httptest.NewRecorder(), req)

			var bodies []string
			for _, logs := range sink.AllLogs() {
				scopeLogs := logs.ResourceLogs().At(0).ScopeLogs().At(0)
				require.Equal(t, scopeName, scopeLogs.Scope().Name())

				for _, logRecord := range scopeLogs.LogRecords().All() {
					bodies = append(bodies, logRecord.Body().Str())
				}
			}

			require.Equal(t, tc.expected, bodies)
		})
	}
}

func TestPrepareLogs(t *testing.T) {
	testCases := []struct {
		disable    func(*Config)
		attributes map[string]any
		desc       string
		events     []string
	}{
		{
			desc:       "default",
			disable:    func(*Config) {},
			events:     []string{"aws.lambda.extension.update", "aws.lambda.logs.dropped"},
			attributes: map[string]any{"aws.lambda.initialization.type": "on-demand", "aws.lambda.runtime.version": "nodejs-14.v3"},
		},
		{
			desc:       "extension update disabled",
			disable:    func(cfg *Config) { cfg.Events.AwsLambdaExtensionUpdate.Enabled = false },
			events:     []string{"aws.lambda.logs.dropped"},
			attributes: map[string]any{"aws.lambda.initialization.type": "on-demand", "aws.lambda.runtime.version": "nodejs-14.v3"},
		},
		{
			desc:       "logs dropped disabled",
			disable:    func(cfg *Config) { cfg.Events.AwsLambdaLogsDropped.Enabled = false },
			events:     []string{"aws.lambda.extension.update"},
			attributes: map[string]any{"aws.lambda.initialization.type": "on-demand", "aws.lambda.runtime.version": "nodejs-14.v3"},
		},
		{
			desc: "initialization type disabled",
			disable: func(cfg *Config) {
				cfg.LogsBuilderConfig.ResourceAttributes.AwsLambdaInitializationType.Enabled = false
			},
			events:     []string{"aws.lambda.extension.update", "aws.lambda.logs.dropped"},
			attributes: map[string]any{"aws.lambda.runtime.version": "nodejs-14.v3"},
		},
		{
			desc: "runtime version disabled",
			disable: func(cfg *Config) {
				cfg.LogsBuilderConfig.ResourceAttributes.AwsLambdaRuntimeVersion.Enabled = false
			},
			events:     []string{"aws.lambda.extension.update", "aws.lambda.logs.dropped"},
			attributes: map[string]any{"aws.lambda.initialization.type": "on-demand"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.desc, func(t *testing.T) {
			cfg := defaultTestConfig()
			tc.disable(cfg)
			r := newTelemetryAPIReceiver(cfg, receivertest.NewNopSettings(Type))

			logs := plog.NewLogs()
			resourceLogs := logs.ResourceLogs().AppendEmpty()
			resourceLogs.Resource().Attributes().PutStr("aws.lambda.initialization.type", "on-demand")
			resourceLogs.Resource().Attributes().PutStr("aws.lambda.runtime.version", "nodejs-14.v3")
			logRecords := resourceLogs.ScopeLogs().AppendEmpty().LogRecords()
			logRecords.AppendEmpty().SetEventName("aws.lambda.extension.update")
			logRecords.AppendEmpty().SetEventName("aws.lambda.logs.dropped")

			r.prepareLogs(logs)

			var events []string
			for _, logRecord := range logRecords.All() {
				events = append(events, logRecord.EventName())
			}
			require.Equal(t, tc.events, events)
			require.Equal(t, tc.attributes, resourceLogs.Resource().Attributes().AsRaw())
		})
	}
}

type extensionHost map[component.ID]component.Component

func (h extensionHost) GetExtensions() map[component.ID]component.Component {
	return h
}

type fakeEncodingExtension struct {
	component.Component
	plog.Unmarshaler
}

func TestLoadLogsUnmarshaler(t *testing.T) {
	encodingID := component.MustNewID("fake_encoding")
	otherID := component.MustNewID("other")
	encoding := &fakeEncodingExtension{Unmarshaler: &plog.JSONUnmarshaler{}}
	host := extensionHost{encodingID: encoding, otherID: struct{ component.Component }{}}

	load := func(id component.ID) (plog.Unmarshaler, error) {
		cfg := defaultTestConfig()
		cfg.Encoding = id
		r := newTelemetryAPIReceiver(cfg, receivertest.NewNopSettings(Type))
		return r.loadLogsUnmarshaler(t.Context(), host)
	}

	unmarshaler, err := load(encodingID)
	require.NoError(t, err)
	require.Same(t, encoding, unmarshaler)

	_, err = load(otherID)
	require.EqualError(t, err, `extension "other" is not a logs unmarshaler`)

	_, err = load(component.MustNewID("missing"))
	require.EqualError(t, err, `unknown encoding extension "missing"`)
}

func TestCreatePlatformInitSpan(t *testing.T) {
	testCases := []struct {
		desc        string
		start       string
		end         string
		expected    int
		expectError bool
	}{
		{
			desc:        "no start/end times",
			expectError: true,
		},
		{
			desc:        "no end time",
			start:       "2006-01-02T15:04:05.000Z",
			expectError: true,
		},
		{
			desc:        "no start times",
			end:         "2006-01-02T15:04:05.000Z",
			expectError: true,
		},
		{
			desc:        "valid times",
			start:       "2006-01-02T15:04:04.000Z",
			end:         "2006-01-02T15:04:05.000Z",
			expected:    1,
			expectError: false,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.desc, func(t *testing.T) {
			r := newTelemetryAPIReceiver(
				defaultTestConfig(),
				receivertest.NewNopSettings(Type),
			)
			td, err := r.createPlatformInitSpan(make(map[string]any), tc.start, tc.end)
			if tc.expectError {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
				require.Equal(t, tc.expected, td.SpanCount())
				require.Zero(t, td.ResourceSpans().At(0).Resource().Attributes().Len())
			}
		})
	}
}

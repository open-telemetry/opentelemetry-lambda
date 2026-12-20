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
	"go.opentelemetry.io/collector/consumer"
	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.opentelemetry.io/collector/pdata/plog"
	"go.opentelemetry.io/collector/pdata/pmetric"
	"go.opentelemetry.io/collector/pdata/ptrace"
	"go.opentelemetry.io/collector/receiver/receivertest"
	semconv "go.opentelemetry.io/otel/semconv/v1.40.0"
	"go.opentelemetry.io/otel/semconv/v1.40.0/faasconv"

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
	r, err := newTelemetryAPIReceiver(cfg, receivertest.NewNopSettings(Type))
	require.NoError(t, err)
	for i := 1; i <= 4; i++ {
		request := httptest.NewRequest(http.MethodPost, "/", nil)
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

	request = httptest.NewRequest(http.MethodPost, "/", nil)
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
		desc     string
		testFunc func(*testing.T)
	}{
		{
			desc: "listen on address without AWS_SAM_LOCAL env variable",
			testFunc: func(t *testing.T) {
				addr := listenOnAddress()
				require.EqualValues(t, "sandbox.localdomain", addr)
			},
		},
		{
			desc: "listen on address with AWS_SAM_LOCAL env variable",
			testFunc: func(t *testing.T) {
				t.Setenv("AWS_SAM_LOCAL", "true")
				addr := listenOnAddress()
				require.EqualValues(t, "", addr)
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
		r, err := newTelemetryAPIReceiver(cfg, receivertest.NewNopSettings(Type))
		require.NoError(t, err)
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
		r, err := newTelemetryAPIReceiver(cfg, receivertest.NewNopSettings(Type))
		require.NoError(t, err)
		listener, addr, err := r.bindListener()
		require.NoError(t, err)
		require.NotNil(t, listener)
		t.Cleanup(func() { require.NoError(t, listener.Close()) })
		require.Contains(t, addr, ":4325")
	})
}

type mockConsumer struct {
	consumed      int
	metricBatches []pmetric.Metrics
}

func defaultTestConfig() *Config {
	return createDefaultConfig().(*Config)
}

func (c *mockConsumer) ConsumeTraces(ctx context.Context, td ptrace.Traces) error {
	c.consumed += td.SpanCount()
	return nil
}

func (c *mockConsumer) ConsumeLogs(ctx context.Context, td plog.Logs) error {
	return nil
}

func (c *mockConsumer) ConsumeMetrics(ctx context.Context, md pmetric.Metrics) error {
	c.metricBatches = append(c.metricBatches, md)
	return nil
}

func (c *mockConsumer) Capabilities() consumer.Capabilities {
	return consumer.Capabilities{MutatesData: true}
}

func TestRecordMetrics(t *testing.T) {
	r, err := newTelemetryAPIReceiver(
		defaultTestConfig(),
		receivertest.NewNopSettings(Type),
	)
	require.NoError(t, err)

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
	err = r.flushMetrics(context.Background())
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
		if m.Name() == (faasconv.Coldstarts{}).Name() {
			foundColdstart = true
		}
		if m.Name() == (faasconv.Invocations{}).Name() {
			foundInvocation = true
		}
		if m.Name() == (faasconv.InvokeDuration{}).Name() {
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
	r, err := newTelemetryAPIReceiver(
		cfg,
		receivertest.NewNopSettings(Type),
	)
	require.NoError(t, err)

	r.recordMetrics([]event{{
		Type:   "platform.initStart",
		Record: map[string]any{},
	}})
	c := &mockConsumer{}
	r.registerMetricsConsumer(c)
	require.NoError(t, r.flushMetrics(context.Background()))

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

	r, err := newTelemetryAPIReceiver(cfg, receivertest.NewNopSettings(Type))
	require.NoError(t, err)
	require.Equal(t, metadata.MetricsConfig{}, r.metricsConfig)
}

func TestMetricTimestampMatchesEventTime(t *testing.T) {
	cfg := defaultTestConfig()
	cfg.ExportIntervalMs = 60000
	r, err := newTelemetryAPIReceiver(
		cfg,
		receivertest.NewNopSettings(Type),
	)
	require.NoError(t, err)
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

	err = r.flushMetrics(context.Background())
	require.NoError(t, err)
	require.Len(t, c.metricBatches, 1)

	expected, err := time.Parse(time.RFC3339, latest)
	require.NoError(t, err)
	expectedTS := pcommon.NewTimestampFromTime(expected)

	sm := c.metricBatches[0].ResourceMetrics().At(0).ScopeMetrics().At(0)
	require.Greater(t, sm.Metrics().Len(), 0)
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
		}
	}
}

func TestFlushMetricsIntervalImmediate(t *testing.T) {
	// Test immediate flush when interval = 0
	cfg := defaultTestConfig()
	cfg.ExportIntervalMs = 0
	r, err := newTelemetryAPIReceiver(
		cfg,
		receivertest.NewNopSettings(Type),
	)
	require.NoError(t, err)
	c := &mockConsumer{}
	r.registerMetricsConsumer(c)

	req := httptest.NewRequest("POST", "http://localhost/", strings.NewReader(`[{"time":"2006-01-02T15:04:04.000Z", "type":"platform.initStart", "record": {"foo":"bar"}}]`))
	r.httpHandler(httptest.NewRecorder(), req)
	require.Len(t, c.metricBatches, 1)
}

func TestFlushMetricsIntervalDelayed(t *testing.T) {
	// Test delayed flush when interval > 0
	cfg := defaultTestConfig()
	cfg.ExportIntervalMs = 60000
	r, err := newTelemetryAPIReceiver(
		cfg,
		receivertest.NewNopSettings(Type),
	)
	require.NoError(t, err)
	c := &mockConsumer{}
	r.registerMetricsConsumer(c)

	req := httptest.NewRequest("POST", "http://localhost/", strings.NewReader(`[{"time":"2006-01-02T15:04:04.000Z", "type":"platform.initStart", "record": {"foo":"bar"}}]`))
	r.httpHandler(httptest.NewRecorder(), req)
	require.Len(t, c.metricBatches, 0)

	err = r.flushMetrics(context.Background())
	require.NoError(t, err)
	require.Len(t, c.metricBatches, 1)
}

func TestShutdownFlushesMetrics(t *testing.T) {
	cfg := defaultTestConfig()
	cfg.ExportIntervalMs = 60000
	r, err := newTelemetryAPIReceiver(
		cfg,
		receivertest.NewNopSettings(Type),
	)
	require.NoError(t, err)
	c := &mockConsumer{}
	r.registerMetricsConsumer(c)

	req := httptest.NewRequest("POST", "http://localhost/", strings.NewReader(`[{"time":"2006-01-02T15:04:04.000Z", "type":"platform.initStart", "record": {"foo":"bar"}}]`))
	r.httpHandler(httptest.NewRecorder(), req)
	require.Len(t, c.metricBatches, 0)

	err = r.Shutdown(context.Background())
	require.NoError(t, err)
	require.Len(t, c.metricBatches, 1)
}

func TestFlushMetricsNilConsumer(t *testing.T) {
	r, err := newTelemetryAPIReceiver(
		defaultTestConfig(),
		receivertest.NewNopSettings(Type),
	)
	require.NoError(t, err)

	slice := []event{
		{
			Type: "platform.initStart",
			Record: map[string]any{
				"functionName": "test-func",
			},
		},
	}
	r.recordMetrics(slice)

	err = r.flushMetrics(context.Background())
	require.NoError(t, err)
}

func TestFlushMetricsNoData(t *testing.T) {
	r, err := newTelemetryAPIReceiver(
		defaultTestConfig(),
		receivertest.NewNopSettings(Type),
	)
	require.NoError(t, err)
	c := &mockConsumer{}
	r.registerMetricsConsumer(c)

	err = r.flushMetrics(context.Background())
	require.NoError(t, err)
	require.Len(t, c.metricBatches, 0)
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
			r, err := newTelemetryAPIReceiver(
				defaultTestConfig(),
				receivertest.NewNopSettings(Type),
			)
			require.NoError(t, err)
			r.registerTracesConsumer(&consumer)
			req := httptest.NewRequest("POST",
				"http://localhost:53612/someevent", strings.NewReader(tc.body))
			rec := httptest.NewRecorder()
			r.httpHandler(rec, req)
			require.Equal(t, tc.expectedSpans, consumer.consumed)
		})
	}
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
			r, err := newTelemetryAPIReceiver(
				defaultTestConfig(),
				receivertest.NewNopSettings(Type),
			)
			require.NoError(t, err)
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

func TestCreateLogs(t *testing.T) {
	t.Parallel()

	type logInfo struct {
		logType           string
		timestamp         string
		body              string
		severityText      string
		containsRequestId bool
		requestId         string
		severityNumber    plog.SeverityNumber
		attributes        map[string]interface{}
	}

	testCases := []struct {
		desc         string
		slice        []event
		expectedLogs []logInfo
		expectError  bool
	}{
		{
			desc:         "no slice",
			expectedLogs: []logInfo{},
			expectError:  false,
		},
		{
			desc: "Invalid Timestamp",
			slice: []event{
				{
					Time:   "invalid",
					Type:   "function",
					Record: "[INFO] Hello world, I am an extension!",
				},
			},
			expectError: true,
		},
		{
			desc: "function text",
			slice: []event{
				{
					Time:   "2022-10-12T00:03:50.000Z",
					Type:   "function",
					Record: "[INFO] Hello world, I am an extension!",
				},
			},
			expectedLogs: []logInfo{
				{
					logType:           "function",
					timestamp:         "2022-10-12T00:03:50.000Z",
					body:              "[INFO] Hello world, I am an extension!",
					containsRequestId: false,
					severityNumber:    plog.SeverityNumberUnspecified,
				},
			},
			expectError: false,
		},
		{
			desc: "function text with requestId",
			slice: []event{
				{
					Time: "2022-10-12T00:03:50.000Z",
					Type: "platform.start",
					Record: map[string]any{
						"requestId": "34472c47-5ff0-4df5-a9ad-03776afa5473",
					},
				},
				{
					Time:   "2022-10-12T00:03:50.000Z",
					Type:   "function",
					Record: "[INFO] Hello world, I am an extension!",
				},
				{
					Time:   "2022-10-12T00:03:50.000Z",
					Type:   "platform.runtimeDone",
					Record: map[string]any{},
				},
			},
			expectedLogs: []logInfo{
				{
					logType:           "platform.start",
					timestamp:         "2022-10-12T00:03:50.000Z",
					body:              "",
					containsRequestId: true,
					requestId:         "34472c47-5ff0-4df5-a9ad-03776afa5473",
					severityNumber:    plog.SeverityNumberUnspecified,
				},
				{
					logType:           "function",
					timestamp:         "2022-10-12T00:03:50.000Z",
					body:              "[INFO] Hello world, I am an extension!",
					containsRequestId: true,
					requestId:         "34472c47-5ff0-4df5-a9ad-03776afa5473",
					severityNumber:    plog.SeverityNumberUnspecified,
				},
				{
					logType:           "platform.runtimeDone",
					timestamp:         "2022-10-12T00:03:50.000Z",
					body:              "",
					containsRequestId: true,
					requestId:         "34472c47-5ff0-4df5-a9ad-03776afa5473",
					severityNumber:    plog.SeverityNumberUnspecified,
				},
			},
			expectError: false,
		},
		{
			desc: "function json",
			slice: []event{
				{
					Time: "2022-10-12T00:03:50.000Z",
					Type: "function",
					Record: map[string]any{
						"timestamp": "2022-10-12T00:03:50.000Z",
						"level":     "INFO",
						"requestId": "79b4f56e-95b1-4643-9700-2807f4e68189",
						"message":   "Hello world, I am a function!",
					},
				},
			},
			expectedLogs: []logInfo{
				{
					logType:           "function",
					timestamp:         "2022-10-12T00:03:50.000Z",
					body:              "Hello world, I am a function!",
					containsRequestId: true,
					requestId:         "79b4f56e-95b1-4643-9700-2807f4e68189",
					severityText:      "Info",
					severityNumber:    plog.SeverityNumberInfo,
				},
			},
			expectError: false,
		},
		{
			desc: "function json with extra fields",
			slice: []event{
				{
					Time: "2026-02-26T20:15:32.000Z",
					Type: "function",
					Record: map[string]any{
						"timestamp":              "2026-02-26T20:15:32.000Z",
						"level":                  "INFO",
						"requestId":              "79b4f56e-95b1-4643-9700-2807f4e6",
						"message":                "Hello world, I am a function with extra data!",
						"extraString":            "stringValue",
						"extraNumber":            float64(2217),
						"extraFloat":             3.14,
						"extraBoolean":           true,
						"extraNull":              nil,
						"extraArrayOfStrings":    []any{"stringValue", "stringValue"},
						"extraArrayOfNumbers":    []any{float64(2217), float64(2217)},
						"extraArrayOfMixedTypes": []any{"stringValue", float64(2217), true, nil},
						"extraArrayWithNesting":  []any{"stringValue", []any{float64(2217), []any{true, nil}}},
						"extraObject": map[string]any{
							"stringValue":  "stringValue",
							"numberValue":  float64(2217),
							"booleanValue": true,
							"nullValue":    nil,
						},
						"extraObjectWithNesting": map[string]any{
							"stringValue":  "stringValue",
							"numberValue":  float64(2217),
							"booleanValue": true,
							"nullValue":    nil,
							"arrayValue":   []any{"stringValue", float64(2217)},
							"objectValue": map[string]any{
								"stringValue": "stringValue",
								"numberValue": float64(2217),
							},
						},
					},
				},
			},
			expectedLogs: []logInfo{
				{
					logType:           "function",
					timestamp:         "2026-02-26T20:15:32.000Z",
					body:              "Hello world, I am a function with extra data!",
					containsRequestId: true,
					requestId:         "79b4f56e-95b1-4643-9700-2807f4e6",
					severityText:      "Info",
					severityNumber:    plog.SeverityNumberInfo,
					attributes: map[string]any{
						"extraString":  "stringValue",
						"extraNumber":  float64(2217),
						"extraFloat":   float64(3.14),
						"extraBoolean": true,
						"extraNull":    nil,
						"extraArrayOfStrings": []any{
							"stringValue",
							"stringValue",
						},
						"extraArrayOfNumbers": []any{
							float64(2217),
							float64(2217),
						},
						"extraArrayOfMixedTypes": []any{
							"stringValue",
							float64(2217),
							true,
							nil,
						},
						"extraArrayWithNesting": []any{
							"stringValue",
							[]any{
								float64(2217),
								[]any{
									true, nil,
								},
							},
						},
						"extraObject": map[string]any{
							"stringValue":  "stringValue",
							"numberValue":  float64(2217),
							"booleanValue": true,
							"nullValue":    nil,
						},
						"extraObjectWithNesting": map[string]any{
							"stringValue":  "stringValue",
							"numberValue":  float64(2217),
							"booleanValue": true,
							"nullValue":    nil,
							"arrayValue": []any{
								"stringValue",
								float64(2217),
							},
							"objectValue": map[string]any{
								"stringValue": "stringValue",
								"numberValue": float64(2217),
							},
						},
					},
				},
			},
			expectError: false,
		},
		{
			desc: "function json with keeping reserved fields intact",
			slice: []event{
				{
					Time: "2026-02-26T20:15:32.000Z",
					Type: "function",
					Record: map[string]any{
						"timestamp": "2026-02-26T20:15:32.000Z",
						"level":     "INFO",
						"requestId": "79b4f56e-95b1-4643-9700-2807f4e6",
						"message":   "Hello world, I am a function with overriden type field!",
						"type":      "override",
					},
				},
			},
			expectedLogs: []logInfo{
				{
					logType:           "function",
					timestamp:         "2026-02-26T20:15:32.000Z",
					body:              "Hello world, I am a function with overriden type field!",
					containsRequestId: true,
					requestId:         "79b4f56e-95b1-4643-9700-2807f4e6",
					severityText:      "Info",
					severityNumber:    plog.SeverityNumberInfo,
				},
			},
			expectError: false,
		},
		{
			desc: "extension text",
			slice: []event{
				{
					Time:   "2022-10-12T00:03:50.000Z",
					Type:   "extension",
					Record: "[INFO] Hello world, I am an extension!",
				},
			},
			expectedLogs: []logInfo{
				{
					logType:           "extension",
					timestamp:         "2022-10-12T00:03:50.000Z",
					body:              "[INFO] Hello world, I am an extension!",
					containsRequestId: false,
					severityNumber:    plog.SeverityNumberUnspecified,
				},
			},
			expectError: false,
		},
		{
			desc: "extension json",
			slice: []event{
				{
					Time: "2022-10-12T00:03:50.000Z",
					Type: "extension",
					Record: map[string]any{
						"timestamp": "2022-10-12T00:03:50.000Z",
						"level":     "INFO",
						"requestId": "79b4f56e-95b1-4643-9700-2807f4e68689",
						"message":   "Hello world, I am an extension!",
					},
				},
			},
			expectedLogs: []logInfo{
				{
					logType:           "extension",
					timestamp:         "2022-10-12T00:03:50.000Z",
					body:              "Hello world, I am an extension!",
					containsRequestId: true,
					requestId:         "79b4f56e-95b1-4643-9700-2807f4e68689",
					severityText:      "Info",
					severityNumber:    plog.SeverityNumberInfo,
				},
			},
			expectError: false,
		},
		{
			desc: "extension json anything",
			slice: []event{
				{
					Time: "2022-10-12T00:03:50.000Z",
					Type: "extension",
					Record: map[string]any{
						"timestamp": "2022-10-12T00:03:50.000Z",
						"level":     "anything",
						"requestId": "79b4f56e-95b1-4643-9700-2807f4e68689",
						"message":   "Hello world, I am an extension!",
					},
				},
			},
			expectedLogs: []logInfo{
				{
					logType:           "extension",
					timestamp:         "2022-10-12T00:03:50.000Z",
					body:              "Hello world, I am an extension!",
					containsRequestId: true,
					requestId:         "79b4f56e-95b1-4643-9700-2807f4e68689",
					severityText:      "Unspecified",
					severityNumber:    plog.SeverityNumberUnspecified,
				},
			},
			expectError: false,
		},
		{
			desc: "platform.initStart",
			slice: []event{
				{
					Time:   "2022-10-12T00:03:50.000Z",
					Type:   "platform.initStart",
					Record: map[string]any{},
				},
			},
			expectedLogs: []logInfo{
				{
					logType:           "platform.initStart",
					timestamp:         "2022-10-12T00:03:50.000Z",
					body:              "",
					containsRequestId: false,
					severityNumber:    plog.SeverityNumberUnspecified,
				},
			},
			expectError: false,
		},
		{
			desc: "platform.initRuntimeDone",
			slice: []event{
				{
					Time:   "2022-10-12T00:03:50.000Z",
					Type:   "platform.initRuntimeDone",
					Record: map[string]any{},
				},
			},
			expectedLogs: []logInfo{
				{
					logType:           "platform.initRuntimeDone",
					timestamp:         "2022-10-12T00:03:50.000Z",
					body:              "",
					containsRequestId: false,
					severityNumber:    plog.SeverityNumberUnspecified,
				},
			},
			expectError: false,
		},
		{
			desc: "platform.initReport",
			slice: []event{
				{
					Time:   "2022-10-12T00:03:50.000Z",
					Type:   "platform.initReport",
					Record: map[string]any{},
				},
			},
			expectedLogs: []logInfo{
				{
					logType:           "platform.initReport",
					timestamp:         "2022-10-12T00:03:50.000Z",
					body:              "",
					containsRequestId: false,
					severityNumber:    plog.SeverityNumberUnspecified,
				},
			},
			expectError: false,
		},
		{
			desc: "platform.start",
			slice: []event{
				{
					Time: "2022-10-12T00:03:50.000Z",
					Type: "platform.start",
					Record: map[string]any{
						"requestId": "test-id",
					},
				},
			},
			expectedLogs: []logInfo{
				{
					logType:           "platform.start",
					timestamp:         "2022-10-12T00:03:50.000Z",
					body:              "",
					containsRequestId: true,
					requestId:         "test-id",
					severityNumber:    plog.SeverityNumberUnspecified,
				},
			},
			expectError: false,
		},
		{
			desc: "platform.runtimeDone",
			slice: []event{
				{
					Time:   "2022-10-12T00:03:50.000Z",
					Type:   "platform.runtimeDone",
					Record: map[string]any{},
				},
			},
			expectedLogs: []logInfo{
				{
					logType:           "platform.runtimeDone",
					timestamp:         "2022-10-12T00:03:50.000Z",
					body:              "",
					containsRequestId: false,
					severityNumber:    plog.SeverityNumberUnspecified,
				},
			},
			expectError: false,
		},
		{
			desc: "platform.report",
			slice: []event{
				{
					Time:   "2022-10-12T00:03:50.000Z",
					Type:   "platform.report",
					Record: map[string]any{},
				},
			},
			expectedLogs: []logInfo{
				{
					logType:           "platform.report",
					timestamp:         "2022-10-12T00:03:50.000Z",
					body:              "",
					containsRequestId: false,
					severityNumber:    plog.SeverityNumberUnspecified,
				},
			},
			expectError: false,
		},
		{
			desc: "platform.restoreStart",
			slice: []event{
				{
					Time:   "2022-10-12T00:03:50.000Z",
					Type:   "platform.restoreStart",
					Record: map[string]any{},
				},
			},
			expectedLogs: []logInfo{
				{
					logType:           "platform.restoreStart",
					timestamp:         "2022-10-12T00:03:50.000Z",
					body:              "",
					containsRequestId: false,
					severityNumber:    plog.SeverityNumberUnspecified,
				},
			},
			expectError: false,
		},
		{
			desc: "platform.restoreRuntimeDone",
			slice: []event{
				{
					Time:   "2022-10-12T00:03:50.000Z",
					Type:   "platform.restoreRuntimeDone",
					Record: map[string]any{},
				},
			},
			expectedLogs: []logInfo{
				{
					logType:           "platform.restoreRuntimeDone",
					timestamp:         "2022-10-12T00:03:50.000Z",
					body:              "",
					containsRequestId: false,
					severityNumber:    plog.SeverityNumberUnspecified,
				},
			},
			expectError: false,
		},
		{
			desc: "platform.restoreReport",
			slice: []event{
				{
					Time:   "2022-10-12T00:03:50.000Z",
					Type:   "platform.restoreReport",
					Record: map[string]any{},
				},
			},
			expectedLogs: []logInfo{
				{
					logType:           "platform.restoreReport",
					timestamp:         "2022-10-12T00:03:50.000Z",
					body:              "",
					containsRequestId: false,
					severityNumber:    plog.SeverityNumberUnspecified,
				},
			},
			expectError: false,
		},
		{
			desc: "platform.telemetrySubscription",
			slice: []event{
				{
					Time:   "2022-10-12T00:03:50.000Z",
					Type:   "platform.telemetrySubscription",
					Record: map[string]any{},
				},
			},
			expectedLogs: []logInfo{
				{
					logType:           "platform.telemetrySubscription",
					timestamp:         "2022-10-12T00:03:50.000Z",
					body:              "",
					containsRequestId: false,
					severityNumber:    plog.SeverityNumberUnspecified,
				},
			},
			expectError: false,
		},
		{
			desc: "platform.logsDropped",
			slice: []event{
				{
					Time:   "2022-10-12T00:03:50.000Z",
					Type:   "platform.logsDropped",
					Record: map[string]any{},
				},
			},
			expectedLogs: []logInfo{
				{
					logType:           "platform.logsDropped",
					timestamp:         "2022-10-12T00:03:50.000Z",
					body:              "",
					containsRequestId: false,
					severityNumber:    plog.SeverityNumberUnspecified,
				},
			},
			expectError: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.desc, func(t *testing.T) {
			cfg := defaultTestConfig()
			cfg.LogReport = true
			r, err := newTelemetryAPIReceiver(
				cfg,
				receivertest.NewNopSettings(Type),
			)
			require.NoError(t, err)
			log, err := r.createLogs(tc.slice)
			if tc.expectError {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, 1, log.ResourceLogs().Len())
			resourceLog := log.ResourceLogs().At(0)
			require.Zero(t, resourceLog.Resource().Attributes().Len())
			require.Equal(t, 1, resourceLog.ScopeLogs().Len())
			scopeLog := resourceLog.ScopeLogs().At(0)
			require.Equal(t, scopeName, scopeLog.Scope().Name())
			require.Equal(t, len(tc.expectedLogs), scopeLog.LogRecords().Len())

			for i, expected := range tc.expectedLogs {
				logRecord := scopeLog.LogRecords().At(i)
				require.Equal(t, "faas.invocation.update", logRecord.EventName())

				attr, ok := logRecord.Attributes().Get("type")
				require.True(t, ok)
				require.Equal(t, expected.logType, attr.Str())

				expectedTime, err := time.Parse(time.RFC3339, expected.timestamp)
				require.NoError(t, err)
				require.Equal(t, pcommon.NewTimestampFromTime(expectedTime), logRecord.Timestamp())

				requestId, ok := logRecord.Attributes().Get(string(semconv.FaaSInvocationIDKey))
				require.Equal(t, expected.containsRequestId, ok)
				if ok {
					require.Equal(t, expected.requestId, requestId.Str())
				}

				require.Equal(t, expected.severityText, logRecord.SeverityText())
				require.Equal(t, expected.severityNumber, logRecord.SeverityNumber())
				require.Equal(t, expected.body, logRecord.Body().Str())

				// Check expected attributes
				for key, value := range expected.attributes {
					attr, ok := logRecord.Attributes().Get(key)
					require.True(t, ok, "expected attribute %s not found", key)
					require.Equal(t, value, attr.AsRaw(), "expected attribute %s to have value %v, got %v", key, value, attr.AsRaw())
				}
			}
		})
	}
}

func TestCreateLogsRespectsDisabledEvent(t *testing.T) {
	cfg := defaultTestConfig()
	cfg.Events.FaasInvocationUpdate.Enabled = false
	r, err := newTelemetryAPIReceiver(cfg, receivertest.NewNopSettings(Type))
	require.NoError(t, err)

	logs, err := r.createLogs([]event{{
		Time:   "2022-10-12T00:03:50.000Z",
		Type:   "function",
		Record: "log line",
	}})
	require.NoError(t, err)
	require.Zero(t, logs.LogRecordCount())
}

func TestCreateLogsWithLogReport(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		desc               string
		slice              []event
		logReport          bool
		expectedLogRecords int
		expectedType       string
		expectedTimestamp  string
		expectedBody       string
		expectedAttributes map[string]interface{}
		expectError        bool
	}{
		{
			desc: "platform.report with logReport enabled - valid metrics",
			slice: []event{
				{
					Time: "2022-10-12T00:03:50.000Z",
					Type: "platform.report",
					Record: map[string]any{
						"requestId": "test-request-id-123",
						"status":    "success",
						"metrics": map[string]any{
							"durationMs":       123.45,
							"billedDurationMs": float64(124),
							"memorySizeMB":     float64(512),
							"maxMemoryUsedMB":  float64(256),
						},
					},
				},
			},
			logReport:          true,
			expectedLogRecords: 1,
			expectedType:       "platform.report",
			expectedTimestamp:  "2022-10-12T00:03:50.000Z",
			expectedBody:       "REPORT RequestId: test-request-id-123 Duration: 123.45 ms Billed Duration: 124 ms Memory Size: 512 MB Max Memory Used: 256 MB",
			expectError:        false,
		},
		{
			desc: "platform.report with logReport enabled - status failure adds Status suffix",
			slice: []event{
				{
					Time: "2022-10-12T00:03:50.000Z",
					Type: "platform.report",
					Record: map[string]any{
						"requestId": "test-request-id-123",
						"status":    "failure",
						"metrics": map[string]any{
							"durationMs":       123.45,
							"billedDurationMs": float64(124),
							"memorySizeMB":     float64(512),
							"maxMemoryUsedMB":  float64(256),
						},
					},
				},
			},
			logReport:          true,
			expectedLogRecords: 1,
			expectedType:       "platform.report",
			expectedTimestamp:  "2022-10-12T00:03:50.000Z",
			expectedBody:       "REPORT RequestId: test-request-id-123 Duration: 123.45 ms Billed Duration: 124 ms Memory Size: 512 MB Max Memory Used: 256 MB Status: failure",
			expectError:        false,
		},
		{
			desc: "platform.report with logReport disabled",
			slice: []event{
				{
					Time: "2022-10-12T00:03:50.000Z",
					Type: "platform.report",
					Record: map[string]any{
						"requestId": "test-request-id-123",
						"metrics": map[string]any{
							"durationMs":       123.45,
							"billedDurationMs": 124,
							"memorySizeMB":     512,
							"maxMemoryUsedMB":  256,
						},
					},
				},
			},
			logReport:          false,
			expectedLogRecords: 0,
			expectError:        false,
		},
		{
			desc: "platform.report with logReport enabled - missing requestId",
			slice: []event{
				{
					Time: "2022-10-12T00:03:50.000Z",
					Type: "platform.report",
					Record: map[string]any{
						"metrics": map[string]any{
							"durationMs":       123.45,
							"billedDurationMs": 124,
							"memorySizeMB":     512,
							"maxMemoryUsedMB":  256,
						},
					},
				},
			},
			logReport:          false,
			expectedLogRecords: 0,
			expectError:        false,
		},
		{
			desc: "platform.report with logReport enabled - invalid timestamp",
			slice: []event{
				{
					Time: "invalid-timestamp",
					Type: "platform.report",
					Record: map[string]any{
						"requestId": "test-request-id-123",
						"metrics": map[string]any{
							"durationMs":       123.45,
							"billedDurationMs": 124,
							"memorySizeMB":     512,
							"maxMemoryUsedMB":  256,
						},
					},
				},
			},
			logReport:          false,
			expectedLogRecords: 0,
			expectError:        false,
		},
		{
			desc: "platform.report with logReport enabled - missing metrics",
			slice: []event{
				{
					Time: "2022-10-12T00:03:50.000Z",
					Type: "platform.report",
					Record: map[string]any{
						"requestId": "test-request-id-123",
					},
				},
			},
			logReport:          false,
			expectedLogRecords: 0,
			expectError:        false,
		},
		{
			desc: "platform.report with logReport enabled - invalid metrics format",
			slice: []event{
				{
					Time: "2022-10-12T00:03:50.000Z",
					Type: "platform.report",
					Record: map[string]any{
						"requestId": "test-request-id-123",
						"metrics": map[string]any{
							"durationMs":       "invalid",
							"billedDurationMs": 124,
							"memorySizeMB":     512,
							"maxMemoryUsedMB":  256,
						},
					},
				},
			},
			logReport:          false,
			expectedLogRecords: 0,
			expectError:        false,
		},
		{
			desc: "platform.report with logReport enabled - record not a map",
			slice: []event{
				{
					Time:   "2022-10-12T00:03:50.000Z",
					Type:   "platform.report",
					Record: "invalid record format",
				},
			},
			logReport:          true,
			expectedLogRecords: 1,
			expectError:        false,
			expectedType:       "platform.report",
			expectedTimestamp:  "2022-10-12T00:03:50.000Z",
			expectedBody:       "invalid record format",
		},
		{
			desc: "platform.report with logReport enabled - with initDurationMs",
			slice: []event{
				{
					Time: "2022-10-12T00:03:50.000Z",
					Type: "platform.report",
					Record: map[string]any{
						"requestId": "test-request-id-123",
						"metrics": map[string]any{
							"durationMs":       123.45,
							"billedDurationMs": 124.0,
							"memorySizeMB":     512.0,
							"maxMemoryUsedMB":  256.0,
							"initDurationMs":   50.5,
						},
					},
				},
			},
			logReport:          true,
			expectedLogRecords: 1,
			expectedType:       "platform.report",
			expectedTimestamp:  "2022-10-12T00:03:50.000Z",
			expectedBody:       "REPORT RequestId: test-request-id-123 Duration: 123.45 ms Billed Duration: 124 ms Memory Size: 512 MB Max Memory Used: 256 MB Init Duration: 50.50 ms",
			expectError:        false,
		},
		{
			desc: "platform.report with logReport enabled - with invalid initDurationMs type",
			slice: []event{
				{
					Time: "2022-10-12T00:03:50.000Z",
					Type: "platform.report",
					Record: map[string]any{
						"requestId": "test-request-id-123",
						"metrics": map[string]any{
							"durationMs":       123.45,
							"billedDurationMs": 124.0,
							"memorySizeMB":     512.0,
							"maxMemoryUsedMB":  256.0,
							"initDurationMs":   "invalid-string",
						},
					},
				},
			},
			logReport:          true,
			expectedLogRecords: 1,
			expectedType:       "platform.report",
			expectedTimestamp:  "2022-10-12T00:03:50.000Z",
			expectedBody:       "REPORT RequestId: test-request-id-123 Duration: 123.45 ms Billed Duration: 124 ms Memory Size: 512 MB Max Memory Used: 256 MB",
			expectError:        false,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.desc, func(t *testing.T) {
			cfg := defaultTestConfig()
			cfg.LogReport = tc.logReport
			r, err := newTelemetryAPIReceiver(
				cfg,
				receivertest.NewNopSettings(Type),
			)
			require.NoError(t, err)
			log, err := r.createLogs(tc.slice)
			if tc.expectError {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
				require.Equal(t, 1, log.ResourceLogs().Len())
				resourceLog := log.ResourceLogs().At(0)
				require.Equal(t, 1, resourceLog.ScopeLogs().Len())
				scopeLog := resourceLog.ScopeLogs().At(0)
				require.Equal(t, scopeName, scopeLog.Scope().Name())
				require.Equal(t, tc.expectedLogRecords, scopeLog.LogRecords().Len())
				if scopeLog.LogRecords().Len() > 0 {
					logRecord := scopeLog.LogRecords().At(0)
					attr, ok := logRecord.Attributes().Get("type")
					require.True(t, ok)
					require.Equal(t, tc.expectedType, attr.Str())
					if tc.expectedTimestamp != "" {
						expectedTime, err := time.Parse(time.RFC3339, tc.expectedTimestamp)
						require.NoError(t, err)
						require.Equal(t, pcommon.NewTimestampFromTime(expectedTime), logRecord.Timestamp())
					} else {
						// For invalid timestamps, no timestamp should be set (zero value)
						require.Equal(t, pcommon.Timestamp(0), logRecord.Timestamp())
					}
					require.Equal(t, tc.expectedBody, logRecord.Body().Str())
				}
			}
		})
	}
}

func TestCreatePlatformMessage(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		desc            string
		requestId       string
		functionVersion string
		eventType       string
		record          map[string]interface{}
		expected        string
	}{
		{
			desc:            "platform.start with requestId and functionVersion",
			requestId:       "test-request-id",
			functionVersion: "$LATEST",
			eventType:       "platform.start",
			record:          map[string]interface{}{},
			expected:        "START RequestId: test-request-id Version: $LATEST",
		},
		{
			desc:            "platform.start with empty requestId",
			requestId:       "",
			functionVersion: "$LATEST",
			eventType:       "platform.start",
			record:          map[string]interface{}{},
			expected:        "",
		},
		{
			desc:            "platform.start with empty functionVersion",
			requestId:       "test-request-id",
			functionVersion: "",
			eventType:       "platform.start",
			record:          map[string]interface{}{},
			expected:        "",
		},
		{
			desc:            "platform.runtimeDone with requestId and functionVersion",
			requestId:       "test-request-id",
			functionVersion: "v1.0.0",
			eventType:       "platform.runtimeDone",
			record:          map[string]interface{}{},
			expected:        "END RequestId: test-request-id Version: v1.0.0",
		},
		{
			desc:            "platform.runtimeDone with empty requestId",
			requestId:       "",
			functionVersion: "v1.0.0",
			eventType:       "platform.runtimeDone",
			record:          map[string]interface{}{},
			expected:        "",
		},
		{
			desc:            "platform.runtimeDone with empty functionVersion",
			requestId:       "test-request-id",
			functionVersion: "",
			eventType:       "platform.runtimeDone",
			record:          map[string]interface{}{},
			expected:        "",
		},
		{
			desc:            "platform.report with valid metrics",
			requestId:       "test-request-id",
			functionVersion: "$LATEST",
			eventType:       "platform.report",
			record: map[string]interface{}{
				"metrics": map[string]interface{}{
					"durationMs":       100.5,
					"billedDurationMs": 101.0,
					"memorySizeMB":     128.0,
					"maxMemoryUsedMB":  64.0,
				},
			},
			expected: "REPORT RequestId: test-request-id Duration: 100.50 ms Billed Duration: 101 ms Memory Size: 128 MB Max Memory Used: 64 MB",
		},
		{
			desc:            "platform.report with status success does not add Status suffix",
			requestId:       "test-request-id",
			functionVersion: "$LATEST",
			eventType:       "platform.report",
			record: map[string]interface{}{
				"status": "success",
				"metrics": map[string]interface{}{
					"durationMs":       100.5,
					"billedDurationMs": 101.0,
					"memorySizeMB":     128.0,
					"maxMemoryUsedMB":  64.0,
				},
			},
			expected: "REPORT RequestId: test-request-id Duration: 100.50 ms Billed Duration: 101 ms Memory Size: 128 MB Max Memory Used: 64 MB",
		},
		{
			desc:            "platform.report with status timeout adds Status suffix",
			requestId:       "test-request-id",
			functionVersion: "$LATEST",
			eventType:       "platform.report",
			record: map[string]interface{}{
				"status": "timeout",
				"metrics": map[string]interface{}{
					"durationMs":       100.5,
					"billedDurationMs": 101.0,
					"memorySizeMB":     128.0,
					"maxMemoryUsedMB":  64.0,
				},
			},
			expected: "REPORT RequestId: test-request-id Duration: 100.50 ms Billed Duration: 101 ms Memory Size: 128 MB Max Memory Used: 64 MB Status: timeout",
		},
		{
			desc:            "platform.report with missing metrics",
			requestId:       "test-request-id",
			functionVersion: "$LATEST",
			eventType:       "platform.report",
			record:          map[string]interface{}{},
			expected:        "REPORT RequestId: test-request-id",
		},
		{
			desc:            "platform.initStart with runtimeVersion and runtimeVersionArn",
			requestId:       "",
			functionVersion: "",
			eventType:       "platform.initStart",
			record: map[string]interface{}{
				"runtimeVersion":    "python:3.9",
				"runtimeVersionArn": "arn:aws:lambda:us-east-1::runtime:python:3.9",
			},
			expected: "INIT_START Runtime Version: python:3.9 Runtime Version ARN: arn:aws:lambda:us-east-1::runtime:python:3.9",
		},
		{
			desc:            "platform.initStart with only runtimeVersion",
			requestId:       "",
			functionVersion: "",
			eventType:       "platform.initStart",
			record: map[string]interface{}{
				"runtimeVersion": "nodejs:18",
			},
			expected: "INIT_START Runtime Version: nodejs:18 Runtime Version ARN: ",
		},
		{
			desc:            "platform.initStart with only runtimeVersionArn",
			requestId:       "",
			functionVersion: "",
			eventType:       "platform.initStart",
			record: map[string]interface{}{
				"runtimeVersionArn": "arn:aws:lambda:us-east-1::runtime:go:1.x",
			},
			expected: "INIT_START Runtime Version:  Runtime Version ARN: arn:aws:lambda:us-east-1::runtime:go:1.x",
		},
		{
			desc:            "platform.initStart with empty record",
			requestId:       "",
			functionVersion: "",
			eventType:       "platform.initStart",
			record:          map[string]interface{}{},
			expected:        "",
		},
		{
			desc:            "platform.initRuntimeDone with status success",
			requestId:       "",
			functionVersion: "",
			eventType:       "platform.initRuntimeDone",
			record: map[string]interface{}{
				"status": "success",
			},
			expected: "INIT_RUNTIME_DONE Status: success",
		},
		{
			desc:            "platform.initRuntimeDone with status failure",
			requestId:       "",
			functionVersion: "",
			eventType:       "platform.initRuntimeDone",
			record: map[string]interface{}{
				"status": "failure",
			},
			expected: "INIT_RUNTIME_DONE Status: failure",
		},
		{
			desc:            "platform.initRuntimeDone with empty status",
			requestId:       "",
			functionVersion: "",
			eventType:       "platform.initRuntimeDone",
			record: map[string]interface{}{
				"status": "",
			},
			expected: "",
		},
		{
			desc:            "platform.initRuntimeDone with missing status",
			requestId:       "",
			functionVersion: "",
			eventType:       "platform.initRuntimeDone",
			record:          map[string]interface{}{},
			expected:        "",
		},
		{
			desc:            "platform.initReport with all fields",
			requestId:       "",
			functionVersion: "",
			eventType:       "platform.initReport",
			record: map[string]interface{}{
				"initializationType": "on-demand",
				"phase":              "init",
				"status":             "success",
				"metrics": map[string]interface{}{
					"durationMs": 250.75,
				},
			},
			expected: "INIT_REPORT Initialization Type: on-demand Phase: init Status: success Duration: 250.75 ms",
		},
		{
			desc:            "platform.initReport with provisioned-concurrency",
			requestId:       "",
			functionVersion: "",
			eventType:       "platform.initReport",
			record: map[string]interface{}{
				"initializationType": "provisioned-concurrency",
				"phase":              "init",
				"status":             "success",
				"metrics": map[string]interface{}{
					"durationMs": 100.0,
				},
			},
			expected: "INIT_REPORT Initialization Type: provisioned-concurrency Phase: init Status: success Duration: 100.00 ms",
		},
		{
			desc:            "platform.initReport with empty record",
			requestId:       "",
			functionVersion: "",
			eventType:       "platform.initReport",
			record:          map[string]interface{}{},
			expected:        "",
		},
		{
			desc:            "platform.initReport with only initType",
			requestId:       "",
			functionVersion: "",
			eventType:       "platform.initReport",
			record: map[string]interface{}{
				"initializationType": "on-demand",
			},
			expected: "INIT_REPORT Initialization Type: on-demand Phase:  Status:  Duration: 0.00 ms",
		},
		{
			desc:            "platform.restoreStart with runtimeVersion and runtimeVersionArn",
			requestId:       "",
			functionVersion: "",
			eventType:       "platform.restoreStart",
			record: map[string]interface{}{
				"runtimeVersion":    "python:3.9",
				"runtimeVersionArn": "arn:aws:lambda:us-east-1::runtime:python:3.9",
			},
			expected: "RESTORE_START Runtime Version: python:3.9 Runtime Version ARN: arn:aws:lambda:us-east-1::runtime:python:3.9",
		},
		{
			desc:            "platform.restoreStart with empty record",
			requestId:       "",
			functionVersion: "",
			eventType:       "platform.restoreStart",
			record:          map[string]interface{}{},
			expected:        "",
		},
		{
			desc:            "platform.restoreRuntimeDone with status",
			requestId:       "",
			functionVersion: "",
			eventType:       "platform.restoreRuntimeDone",
			record: map[string]interface{}{
				"status": "success",
			},
			expected: "RESTORE_RUNTIME_DONE Status: success",
		},
		{
			desc:            "platform.restoreRuntimeDone with empty status",
			requestId:       "",
			functionVersion: "",
			eventType:       "platform.restoreRuntimeDone",
			record: map[string]interface{}{
				"status": "",
			},
			expected: "",
		},
		{
			desc:            "platform.restoreReport with status and duration",
			requestId:       "",
			functionVersion: "",
			eventType:       "platform.restoreReport",
			record: map[string]interface{}{
				"status": "success",
				"metrics": map[string]interface{}{
					"durationMs": 50.25,
				},
			},
			expected: "RESTORE_REPORT Status: success Duration: 50.25 ms",
		},
		{
			desc:            "platform.restoreReport with empty status",
			requestId:       "",
			functionVersion: "",
			eventType:       "platform.restoreReport",
			record: map[string]interface{}{
				"status": "",
				"metrics": map[string]interface{}{
					"durationMs": 50.25,
				},
			},
			expected: "",
		},
		{
			desc:            "platform.restoreReport with zero duration",
			requestId:       "",
			functionVersion: "",
			eventType:       "platform.restoreReport",
			record: map[string]interface{}{
				"status": "success",
				"metrics": map[string]interface{}{
					"durationMs": 0.0,
				},
			},
			expected: "RESTORE_REPORT Status: success Duration: 0.00 ms",
		},
		{
			desc:            "platform.restoreReport with no duration",
			requestId:       "",
			functionVersion: "",
			eventType:       "platform.restoreReport",
			record: map[string]interface{}{
				"status":  "success",
				"metrics": map[string]interface{}{},
			},
			expected: "",
		},
		{
			desc:            "platform.telemetrySubscription with name and types",
			requestId:       "",
			functionVersion: "",
			eventType:       "platform.telemetrySubscription",
			record: map[string]interface{}{
				"name":  "my-extension",
				"types": []interface{}{"platform", "function"},
			},
			expected: "TELEMETRY: my-extension Subscribed Types: [platform function]",
		},
		{
			desc:            "platform.telemetrySubscription with empty name",
			requestId:       "",
			functionVersion: "",
			eventType:       "platform.telemetrySubscription",
			record: map[string]interface{}{
				"name":  "",
				"types": []interface{}{"platform"},
			},
			expected: "",
		},
		{
			desc:            "platform.extension with all fields",
			requestId:       "",
			functionVersion: "",
			eventType:       "platform.extension",
			record: map[string]interface{}{
				"name":   "my-extension",
				"state":  "Ready",
				"events": []interface{}{"INVOKE", "SHUTDOWN"},
			},
			expected: "EXTENSION Name: my-extension State: Ready Events: [INVOKE SHUTDOWN]",
		},
		{
			desc:            "platform.extension with empty name",
			requestId:       "",
			functionVersion: "",
			eventType:       "platform.extension",
			record: map[string]interface{}{
				"name":   "",
				"state":  "Ready",
				"events": []interface{}{"INVOKE"},
			},
			expected: "",
		},
		{
			desc:            "platform.logsDropped with all fields",
			requestId:       "",
			functionVersion: "",
			eventType:       "platform.logsDropped",
			record: map[string]interface{}{
				"droppedRecords": float64(10),
				"droppedBytes":   float64(1024),
				"reason":         "Consumer is too slow",
			},
			expected: "LOGS_DROPPED DroppedRecords: 10 DroppedBytes: 1024 Reason: Consumer is too slow",
		},
		{
			desc:            "platform.logsDropped with empty reason",
			requestId:       "",
			functionVersion: "",
			eventType:       "platform.logsDropped",
			record: map[string]interface{}{
				"droppedRecords": float64(10),
				"droppedBytes":   float64(1024),
				"reason":         "",
			},
			expected: "",
		},
		{
			desc:            "unknown event type",
			requestId:       "test-id",
			functionVersion: "v1",
			eventType:       "platform.unknown",
			record:          map[string]interface{}{},
			expected:        "",
		},
		{
			desc:            "function event type",
			requestId:       "test-id",
			functionVersion: "v1",
			eventType:       "function",
			record:          map[string]interface{}{},
			expected:        "",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.desc, func(t *testing.T) {
			result := createPlatformMessage(tc.requestId, tc.functionVersion, tc.eventType, tc.record)
			require.Equal(t, tc.expected, result)
		})
	}
}

func TestSeverityTextToNumber(t *testing.T) {
	t.Parallel()

	goldenMapping := map[string]plog.SeverityNumber{
		"TRACE":    plog.SeverityNumberTrace,
		"TRACE2":   plog.SeverityNumberTrace2,
		"TRACE3":   plog.SeverityNumberTrace3,
		"TRACE4":   plog.SeverityNumberTrace4,
		"DEBUG":    plog.SeverityNumberDebug,
		"DEBUG2":   plog.SeverityNumberDebug2,
		"DEBUG3":   plog.SeverityNumberDebug3,
		"DEBUG4":   plog.SeverityNumberDebug4,
		"INFO":     plog.SeverityNumberInfo,
		"INFO2":    plog.SeverityNumberInfo2,
		"INFO3":    plog.SeverityNumberInfo3,
		"INFO4":    plog.SeverityNumberInfo4,
		"WARN":     plog.SeverityNumberWarn,
		"WARN2":    plog.SeverityNumberWarn2,
		"WARN3":    plog.SeverityNumberWarn3,
		"WARN4":    plog.SeverityNumberWarn4,
		"ERROR":    plog.SeverityNumberError,
		"ERROR2":   plog.SeverityNumberError2,
		"ERROR3":   plog.SeverityNumberError3,
		"ERROR4":   plog.SeverityNumberError4,
		"FATAL":    plog.SeverityNumberFatal,
		"FATAL2":   plog.SeverityNumberFatal2,
		"FATAL3":   plog.SeverityNumberFatal3,
		"FATAL4":   plog.SeverityNumberFatal4,
		"CRITICAL": plog.SeverityNumberFatal,
		"ALL":      plog.SeverityNumberTrace,
		"WARNING":  plog.SeverityNumberWarn,
	}
	for level, number := range goldenMapping {
		require.Equal(t, number, severityTextToNumber(level))
	}

	others := []string{"", "UNKNOWN", "other", "anything"}
	for _, level := range others {
		require.Equal(t, plog.SeverityNumberUnspecified, severityTextToNumber(level))
	}
}

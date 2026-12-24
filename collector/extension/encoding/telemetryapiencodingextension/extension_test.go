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

package telemetryapiencodingextension // import "github.com/open-telemetry/opentelemetry-lambda/collector/extension/encoding/telemetryapiencodingextension"

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/extension/extensiontest"
	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.opentelemetry.io/collector/pdata/plog"

	"github.com/open-telemetry/opentelemetry-lambda/collector/extension/encoding/telemetryapiencodingextension/internal/metadata"
)

func TestUnmarshalLogs(t *testing.T) {
	t.Parallel()

	e := newExtension(&Config{}, extensiontest.NewNopSettings(metadata.Type))

	_, err := e.UnmarshalLogs([]byte("invalid json"))
	require.Error(t, err)

	logs, err := e.UnmarshalLogs([]byte(`[{"time":"2022-10-12T00:00:15.064Z","type":"platform.start","record":{"requestId":"34472a47-5ff0-4df9-a9ad-03776afa5473","version":"$LATEST"}}]`))
	require.NoError(t, err)
	require.Equal(t, 1, logs.LogRecordCount())

	logs, err = e.UnmarshalLogs([]byte(`[{"time":"2022-10-12T00:00:16.064Z","type":"function","record":"Hello world"}]`))
	require.NoError(t, err)
	require.Equal(t, 1, logs.LogRecordCount())
	logRecord := logs.ResourceLogs().At(0).ScopeLogs().At(0).LogRecords().At(0)
	require.Equal(t, "Hello world", logRecord.Body().Str())
	requestID, ok := logRecord.Attributes().Get("faas.invocation_id")
	require.True(t, ok)
	require.Equal(t, "34472a47-5ff0-4df9-a9ad-03776afa5473", requestID.Str())
}

func TestCreateLogs(t *testing.T) {
	t.Parallel()

	type logInfo struct {
		attributes        map[string]any
		logType           string
		timestamp         string
		body              string
		severityText      string
		requestID         string
		severityNumber    plog.SeverityNumber
		containsRequestID bool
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
					containsRequestID: false,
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
					containsRequestID: true,
					requestID:         "34472c47-5ff0-4df5-a9ad-03776afa5473",
					severityNumber:    plog.SeverityNumberUnspecified,
				},
				{
					logType:           "function",
					timestamp:         "2022-10-12T00:03:50.000Z",
					body:              "[INFO] Hello world, I am an extension!",
					containsRequestID: true,
					requestID:         "34472c47-5ff0-4df5-a9ad-03776afa5473",
					severityNumber:    plog.SeverityNumberUnspecified,
				},
				{
					logType:           "platform.runtimeDone",
					timestamp:         "2022-10-12T00:03:50.000Z",
					body:              "",
					containsRequestID: true,
					requestID:         "34472c47-5ff0-4df5-a9ad-03776afa5473",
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
					containsRequestID: true,
					requestID:         "79b4f56e-95b1-4643-9700-2807f4e68189",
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
					containsRequestID: true,
					requestID:         "79b4f56e-95b1-4643-9700-2807f4e6",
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
						"message":   "Hello world, I am a function with overridden type field!",
						"type":      "override",
					},
				},
			},
			expectedLogs: []logInfo{
				{
					logType:           "function",
					timestamp:         "2026-02-26T20:15:32.000Z",
					body:              "Hello world, I am a function with overridden type field!",
					containsRequestID: true,
					requestID:         "79b4f56e-95b1-4643-9700-2807f4e6",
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
					containsRequestID: false,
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
					containsRequestID: true,
					requestID:         "79b4f56e-95b1-4643-9700-2807f4e68689",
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
					containsRequestID: true,
					requestID:         "79b4f56e-95b1-4643-9700-2807f4e68689",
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
					containsRequestID: false,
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
					containsRequestID: false,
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
					containsRequestID: false,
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
					containsRequestID: true,
					requestID:         "test-id",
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
					containsRequestID: false,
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
					containsRequestID: false,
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
					containsRequestID: false,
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
					containsRequestID: false,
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
					containsRequestID: false,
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
					containsRequestID: false,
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
					containsRequestID: false,
					severityNumber:    plog.SeverityNumberUnspecified,
				},
			},
			expectError: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.desc, func(t *testing.T) {
			e := newExtension(&Config{LogReport: true}, extensiontest.NewNopSettings(metadata.Type))
			log, err := e.createLogs(tc.slice)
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

				requestID, ok := logRecord.Attributes().Get("faas.invocation_id")
				require.Equal(t, expected.containsRequestID, ok)
				if ok {
					require.Equal(t, expected.requestID, requestID.Str())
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

func TestCreateLogsWithLogReport(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		expectedAttributes map[string]any
		desc               string
		expectedType       string
		expectedTimestamp  string
		expectedBody       string
		slice              []event
		expectedLogRecords int
		logReport          bool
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
			e := newExtension(&Config{LogReport: tc.logReport}, extensiontest.NewNopSettings(metadata.Type))
			log, err := e.createLogs(tc.slice)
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
		requestID       string
		functionVersion string
		eventType       string
		record          map[string]any
		expected        string
	}{
		{
			desc:            "platform.start with requestID and functionVersion",
			requestID:       "test-request-id",
			functionVersion: "$LATEST",
			eventType:       "platform.start",
			record:          map[string]any{},
			expected:        "START RequestId: test-request-id Version: $LATEST",
		},
		{
			desc:            "platform.start with empty requestId",
			requestID:       "",
			functionVersion: "$LATEST",
			eventType:       "platform.start",
			record:          map[string]any{},
			expected:        "",
		},
		{
			desc:            "platform.start with empty functionVersion",
			requestID:       "test-request-id",
			functionVersion: "",
			eventType:       "platform.start",
			record:          map[string]any{},
			expected:        "",
		},
		{
			desc:            "platform.runtimeDone with requestID and functionVersion",
			requestID:       "test-request-id",
			functionVersion: "v1.0.0",
			eventType:       "platform.runtimeDone",
			record:          map[string]any{},
			expected:        "END RequestId: test-request-id Version: v1.0.0",
		},
		{
			desc:            "platform.runtimeDone with empty requestId",
			requestID:       "",
			functionVersion: "v1.0.0",
			eventType:       "platform.runtimeDone",
			record:          map[string]any{},
			expected:        "",
		},
		{
			desc:            "platform.runtimeDone with empty functionVersion",
			requestID:       "test-request-id",
			functionVersion: "",
			eventType:       "platform.runtimeDone",
			record:          map[string]any{},
			expected:        "",
		},
		{
			desc:            "platform.report with valid metrics",
			requestID:       "test-request-id",
			functionVersion: "$LATEST",
			eventType:       "platform.report",
			record: map[string]any{
				"metrics": map[string]any{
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
			requestID:       "test-request-id",
			functionVersion: "$LATEST",
			eventType:       "platform.report",
			record: map[string]any{
				"status": "success",
				"metrics": map[string]any{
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
			requestID:       "test-request-id",
			functionVersion: "$LATEST",
			eventType:       "platform.report",
			record: map[string]any{
				"status": "timeout",
				"metrics": map[string]any{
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
			requestID:       "test-request-id",
			functionVersion: "$LATEST",
			eventType:       "platform.report",
			record:          map[string]any{},
			expected:        "REPORT RequestId: test-request-id",
		},
		{
			desc:            "platform.initStart with runtimeVersion and runtimeVersionArn",
			requestID:       "",
			functionVersion: "",
			eventType:       "platform.initStart",
			record: map[string]any{
				"runtimeVersion":    "python:3.9",
				"runtimeVersionArn": "arn:aws:lambda:us-east-1::runtime:python:3.9",
			},
			expected: "INIT_START Runtime Version: python:3.9 Runtime Version ARN: arn:aws:lambda:us-east-1::runtime:python:3.9",
		},
		{
			desc:            "platform.initStart with only runtimeVersion",
			requestID:       "",
			functionVersion: "",
			eventType:       "platform.initStart",
			record: map[string]any{
				"runtimeVersion": "nodejs:18",
			},
			expected: "INIT_START Runtime Version: nodejs:18 Runtime Version ARN: ",
		},
		{
			desc:            "platform.initStart with only runtimeVersionArn",
			requestID:       "",
			functionVersion: "",
			eventType:       "platform.initStart",
			record: map[string]any{
				"runtimeVersionArn": "arn:aws:lambda:us-east-1::runtime:go:1.x",
			},
			expected: "INIT_START Runtime Version:  Runtime Version ARN: arn:aws:lambda:us-east-1::runtime:go:1.x",
		},
		{
			desc:            "platform.initStart with empty record",
			requestID:       "",
			functionVersion: "",
			eventType:       "platform.initStart",
			record:          map[string]any{},
			expected:        "",
		},
		{
			desc:            "platform.initRuntimeDone with status success",
			requestID:       "",
			functionVersion: "",
			eventType:       "platform.initRuntimeDone",
			record: map[string]any{
				"status": "success",
			},
			expected: "INIT_RUNTIME_DONE Status: success",
		},
		{
			desc:            "platform.initRuntimeDone with status failure",
			requestID:       "",
			functionVersion: "",
			eventType:       "platform.initRuntimeDone",
			record: map[string]any{
				"status": "failure",
			},
			expected: "INIT_RUNTIME_DONE Status: failure",
		},
		{
			desc:            "platform.initRuntimeDone with empty status",
			requestID:       "",
			functionVersion: "",
			eventType:       "platform.initRuntimeDone",
			record: map[string]any{
				"status": "",
			},
			expected: "",
		},
		{
			desc:            "platform.initRuntimeDone with missing status",
			requestID:       "",
			functionVersion: "",
			eventType:       "platform.initRuntimeDone",
			record:          map[string]any{},
			expected:        "",
		},
		{
			desc:            "platform.initReport with all fields",
			requestID:       "",
			functionVersion: "",
			eventType:       "platform.initReport",
			record: map[string]any{
				"initializationType": "on-demand",
				"phase":              "init",
				"status":             "success",
				"metrics": map[string]any{
					"durationMs": 250.75,
				},
			},
			expected: "INIT_REPORT Initialization Type: on-demand Phase: init Status: success Duration: 250.75 ms",
		},
		{
			desc:            "platform.initReport with provisioned-concurrency",
			requestID:       "",
			functionVersion: "",
			eventType:       "platform.initReport",
			record: map[string]any{
				"initializationType": "provisioned-concurrency",
				"phase":              "init",
				"status":             "success",
				"metrics": map[string]any{
					"durationMs": 100.0,
				},
			},
			expected: "INIT_REPORT Initialization Type: provisioned-concurrency Phase: init Status: success Duration: 100.00 ms",
		},
		{
			desc:            "platform.initReport with empty record",
			requestID:       "",
			functionVersion: "",
			eventType:       "platform.initReport",
			record:          map[string]any{},
			expected:        "",
		},
		{
			desc:            "platform.initReport with only initType",
			requestID:       "",
			functionVersion: "",
			eventType:       "platform.initReport",
			record: map[string]any{
				"initializationType": "on-demand",
			},
			expected: "INIT_REPORT Initialization Type: on-demand Phase:  Status:  Duration: 0.00 ms",
		},
		{
			desc:            "platform.restoreStart with runtimeVersion and runtimeVersionArn",
			requestID:       "",
			functionVersion: "",
			eventType:       "platform.restoreStart",
			record: map[string]any{
				"runtimeVersion":    "python:3.9",
				"runtimeVersionArn": "arn:aws:lambda:us-east-1::runtime:python:3.9",
			},
			expected: "RESTORE_START Runtime Version: python:3.9 Runtime Version ARN: arn:aws:lambda:us-east-1::runtime:python:3.9",
		},
		{
			desc:            "platform.restoreStart with empty record",
			requestID:       "",
			functionVersion: "",
			eventType:       "platform.restoreStart",
			record:          map[string]any{},
			expected:        "",
		},
		{
			desc:            "platform.restoreRuntimeDone with status",
			requestID:       "",
			functionVersion: "",
			eventType:       "platform.restoreRuntimeDone",
			record: map[string]any{
				"status": "success",
			},
			expected: "RESTORE_RUNTIME_DONE Status: success",
		},
		{
			desc:            "platform.restoreRuntimeDone with empty status",
			requestID:       "",
			functionVersion: "",
			eventType:       "platform.restoreRuntimeDone",
			record: map[string]any{
				"status": "",
			},
			expected: "",
		},
		{
			desc:            "platform.restoreReport with status and duration",
			requestID:       "",
			functionVersion: "",
			eventType:       "platform.restoreReport",
			record: map[string]any{
				"status": "success",
				"metrics": map[string]any{
					"durationMs": 50.25,
				},
			},
			expected: "RESTORE_REPORT Status: success Duration: 50.25 ms",
		},
		{
			desc:            "platform.restoreReport with empty status",
			requestID:       "",
			functionVersion: "",
			eventType:       "platform.restoreReport",
			record: map[string]any{
				"status": "",
				"metrics": map[string]any{
					"durationMs": 50.25,
				},
			},
			expected: "",
		},
		{
			desc:            "platform.restoreReport with zero duration",
			requestID:       "",
			functionVersion: "",
			eventType:       "platform.restoreReport",
			record: map[string]any{
				"status": "success",
				"metrics": map[string]any{
					"durationMs": 0.0,
				},
			},
			expected: "RESTORE_REPORT Status: success Duration: 0.00 ms",
		},
		{
			desc:            "platform.restoreReport with no duration",
			requestID:       "",
			functionVersion: "",
			eventType:       "platform.restoreReport",
			record: map[string]any{
				"status":  "success",
				"metrics": map[string]any{},
			},
			expected: "",
		},
		{
			desc:            "platform.telemetrySubscription with name and types",
			requestID:       "",
			functionVersion: "",
			eventType:       "platform.telemetrySubscription",
			record: map[string]any{
				"name":  "my-extension",
				"types": []any{"platform", "function"},
			},
			expected: "TELEMETRY: my-extension Subscribed Types: [platform function]",
		},
		{
			desc:            "platform.telemetrySubscription with empty name",
			requestID:       "",
			functionVersion: "",
			eventType:       "platform.telemetrySubscription",
			record: map[string]any{
				"name":  "",
				"types": []any{"platform"},
			},
			expected: "",
		},
		{
			desc:            "platform.extension with all fields",
			requestID:       "",
			functionVersion: "",
			eventType:       "platform.extension",
			record: map[string]any{
				"name":   "my-extension",
				"state":  "Ready",
				"events": []any{"INVOKE", "SHUTDOWN"},
			},
			expected: "EXTENSION Name: my-extension State: Ready Events: [INVOKE SHUTDOWN]",
		},
		{
			desc:            "platform.extension with empty name",
			requestID:       "",
			functionVersion: "",
			eventType:       "platform.extension",
			record: map[string]any{
				"name":   "",
				"state":  "Ready",
				"events": []any{"INVOKE"},
			},
			expected: "",
		},
		{
			desc:            "platform.logsDropped with all fields",
			requestID:       "",
			functionVersion: "",
			eventType:       "platform.logsDropped",
			record: map[string]any{
				"droppedRecords": float64(10),
				"droppedBytes":   float64(1024),
				"reason":         "Consumer is too slow",
			},
			expected: "LOGS_DROPPED DroppedRecords: 10 DroppedBytes: 1024 Reason: Consumer is too slow",
		},
		{
			desc:            "platform.logsDropped with empty reason",
			requestID:       "",
			functionVersion: "",
			eventType:       "platform.logsDropped",
			record: map[string]any{
				"droppedRecords": float64(10),
				"droppedBytes":   float64(1024),
				"reason":         "",
			},
			expected: "",
		},
		{
			desc:            "unknown event type",
			requestID:       "test-id",
			functionVersion: "v1",
			eventType:       "platform.unknown",
			record:          map[string]any{},
			expected:        "",
		},
		{
			desc:            "function event type",
			requestID:       "test-id",
			functionVersion: "v1",
			eventType:       "function",
			record:          map[string]any{},
			expected:        "",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.desc, func(t *testing.T) {
			result := createPlatformMessage(tc.requestID, tc.functionVersion, tc.eventType, tc.record)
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

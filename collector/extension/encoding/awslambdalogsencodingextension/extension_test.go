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

package awslambdalogsencodingextension // import "github.com/open-telemetry/opentelemetry-lambda/collector/extension/encoding/awslambdalogsencodingextension"

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/component"
	"go.opentelemetry.io/collector/extension/extensiontest"
	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.opentelemetry.io/collector/pdata/plog"

	"github.com/open-telemetry/opentelemetry-lambda/collector/extension/encoding/awslambdalogsencodingextension/internal/metadata"
)

func newTestExtension(t *testing.T, cfg *Config) *encodingExtension {
	t.Helper()
	e, err := newExtension(t.Context(), cfg, extensiontest.NewNopSettings(metadata.Type))
	require.NoError(t, err)
	return e
}

func TestUnmarshalLogs(t *testing.T) {
	t.Parallel()

	const (
		startID = "34472a47-5ff0-4df9-a9ad-03776afa5473"
		otherID = "79b4f56e-95b1-4643-9700-2807f4e68189"
	)

	testCases := []struct {
		inheritedID       any
		desc              string
		trackInvocationID bool
	}{
		{
			desc:              "invocation ID tracking enabled",
			trackInvocationID: true,
			inheritedID:       startID,
		},
		{
			desc: "invocation ID tracking disabled",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.desc, func(t *testing.T) {
			e := newTestExtension(t, &Config{TrackInvocationID: tc.trackInvocationID})

			_, err := e.UnmarshalLogs([]byte("invalid json"))
			require.Error(t, err)

			requireLog := func(event, body string, requestID any) {
				t.Helper()
				logs, err := e.UnmarshalLogs([]byte(event))
				require.NoError(t, err)
				require.Equal(t, 1, logs.LogRecordCount())
				logRecord := logs.ResourceLogs().At(0).ScopeLogs().At(0).LogRecords().At(0)
				require.Equal(t, body, logRecord.Body().AsString())
				require.Equal(t, requestID, logRecord.Attributes().AsRaw()["faas.invocation_id"])
			}

			requireLog(`[{"time":"2022-10-12T00:00:15.064Z","type":"platform.start","record":{"requestId":"`+startID+`","version":"$LATEST"}}]`,
				"START RequestId: "+startID+" Version: $LATEST", startID)
			requireLog(`[{"time":"2022-10-12T00:00:16.064Z","type":"function","record":"text log"}]`, "text log", tc.inheritedID)
			requireLog(`[{"time":"2022-10-12T00:00:17.064Z","type":"function","record":{"message":"JSON log"}}]`, `{"message":"JSON log"}`, tc.inheritedID)
			requireLog(`[{"time":"2022-10-12T00:00:18.064Z","type":"function","record":{"requestId":"`+otherID+`","message":"log with ID"}}]`, `{"message":"log with ID","requestId":"`+otherID+`"}`, otherID)
		})
	}
}

func TestUnmarshalLogsWithoutTypeOrRecord(t *testing.T) {
	t.Parallel()

	eventTime := pcommon.NewTimestampFromTime(time.Date(2022, 10, 12, 0, 3, 50, 0, time.UTC))

	testCases := []struct {
		expectedBody       map[string]any
		expectedAttributes map[string]any
		desc               string
		event              string
		expectedTime       pcommon.Timestamp
		expectedSeverity   plog.SeverityNumber
	}{
		{
			desc:               "no type and no record",
			event:              `{"msg":"hello","userId":"user-123"}`,
			expectedBody:       map[string]any{"msg": "hello", "userId": "user-123"},
			expectedAttributes: map[string]any{},
		},
		{
			desc:               "no type",
			event:              `{"time":"2022-10-12T00:03:50.000Z","record":"hello"}`,
			expectedBody:       map[string]any{"time": "2022-10-12T00:03:50.000Z", "record": "hello"},
			expectedAttributes: map[string]any{},
			expectedTime:       eventTime,
		},
		{
			desc:               "no record",
			event:              `{"time":"2022-10-12T00:03:50.000Z","type":"platform.report"}`,
			expectedBody:       map[string]any{"time": "2022-10-12T00:03:50.000Z", "type": "platform.report"},
			expectedAttributes: map[string]any{},
			expectedTime:       eventTime,
		},
		{
			desc:               "level, request ID and timestamp",
			event:              `{"level":"error","requestId":"test-id","timestamp":"2022-10-12T00:03:50.000Z"}`,
			expectedBody:       map[string]any{"level": "error", "requestId": "test-id", "timestamp": "2022-10-12T00:03:50.000Z"},
			expectedAttributes: map[string]any{"faas.invocation_id": "test-id"},
			expectedTime:       eventTime,
			expectedSeverity:   plog.SeverityNumberError,
		},
		{
			desc:               "time and type that are not strings",
			event:              `{"time":1665533030000,"type":1,"record":"hello"}`,
			expectedBody:       map[string]any{"time": float64(1665533030000), "type": float64(1), "record": "hello"},
			expectedAttributes: map[string]any{},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.desc, func(t *testing.T) {
			logs, err := newTestExtension(t, &Config{}).UnmarshalLogs([]byte("[" + tc.event + "]"))
			require.NoError(t, err)
			require.Equal(t, 1, logs.LogRecordCount())

			logRecord := logs.ResourceLogs().At(0).ScopeLogs().At(0).LogRecords().At(0)
			require.Equal(t, tc.expectedBody, logRecord.Body().AsRaw())
			require.Equal(t, tc.expectedAttributes, logRecord.Attributes().AsRaw())
			require.Equal(t, tc.expectedTime, logRecord.Timestamp())
			require.NotZero(t, logRecord.ObservedTimestamp())
			require.Equal(t, tc.expectedSeverity, logRecord.SeverityNumber())
			require.Empty(t, logRecord.EventName())
		})
	}
}

func TestUnmarshalTextLogs(t *testing.T) {
	t.Parallel()

	const (
		trackedID = "34472a47-5ff0-4df9-a9ad-03776afa5473"
		lineID    = "79b4f56e-95b1-4643-9700-2807f4e68189"
		prefix    = "2022-10-12T00:03:49.000Z\t" + lineID + "\tINFO\t"
	)

	// Every text log must decode to the same log record as the event in the JSON log format.
	testCases := []struct {
		record    map[string]any
		desc      string
		eventType string
		text      string
	}{
		{
			desc: "message",
			text: prefix + "Hello World\n",
			record: map[string]any{
				"timestamp": "2022-10-12T00:03:49.000Z", "level": "INFO", "requestId": lineID, "message": "Hello World",
			},
		},
		{
			desc: "JSON message",
			text: prefix + `{"msg":"hello","userId":"user-123"}` + "\n",
			record: map[string]any{
				"timestamp": "2022-10-12T00:03:49.000Z", "level": "INFO", "requestId": lineID, "message": `{"msg":"hello","userId":"user-123"}`,
			},
		},
		{
			desc:      "extension log",
			eventType: "extension",
			text:      prefix + "Hello World\n",
			record: map[string]any{
				"timestamp": "2022-10-12T00:03:49.000Z", "level": "INFO", "requestId": lineID, "message": "Hello World",
			},
		},
		{
			desc: "tabs and line breaks in the message",
			text: prefix + "one\ttwo\nthree\n\n",
			record: map[string]any{
				"timestamp": "2022-10-12T00:03:49.000Z", "level": "INFO", "requestId": lineID, "message": "one\ttwo\nthree\n",
			},
		},
		{
			desc: "empty message",
			text: prefix + "\n",
			record: map[string]any{
				"timestamp": "2022-10-12T00:03:49.000Z", "level": "INFO", "requestId": lineID, "message": "",
			},
		},
		{
			desc: "dash as request ID",
			text: "2022-10-12T00:03:49.000Z\t-\tERROR\tfailed\n",
			record: map[string]any{
				"timestamp": "2022-10-12T00:03:49.000Z", "level": "ERROR", "message": "failed",
			},
		},
		{
			desc: "undefined as request ID",
			text: "2022-10-12T00:03:49.000Z\tundefined\tERROR\tfailed\n",
			record: map[string]any{
				"timestamp": "2022-10-12T00:03:49.000Z", "level": "ERROR", "message": "failed",
			},
		},
		{
			desc: "unknown level",
			text: "2022-10-12T00:03:49.000Z\t" + lineID + "\tOTHER\thello\n",
			record: map[string]any{
				"timestamp": "2022-10-12T00:03:49.000Z", "level": "OTHER", "requestId": lineID, "message": "hello",
			},
		},
		{
			desc: "empty request ID and .NET level",
			text: "2022-10-12T00:03:49.000Z\t\tfail\tfailed\n",
			record: map[string]any{
				"timestamp": "2022-10-12T00:03:49.000Z", "level": "fail", "message": "failed",
			},
		},
	}

	for _, tc := range testCases {
		for _, trackInvocationID := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/tracking=%t", tc.desc, trackInvocationID), func(t *testing.T) {
				eventType := cmp.Or(tc.eventType, "function")
				decode := func(e *encodingExtension, record any) plog.LogRecord {
					t.Helper()
					buf, err := json.Marshal([]event{{Time: "2022-10-12T00:03:50.000Z", Type: eventType, Record: record}})
					require.NoError(t, err)
					logs, err := e.UnmarshalLogs(buf)
					require.NoError(t, err)
					require.Equal(t, 1, logs.LogRecordCount())
					return logs.ResourceLogs().At(0).ScopeLogs().At(0).LogRecords().At(0)
				}

				e := newTestExtension(t, &Config{TrackInvocationID: trackInvocationID})
				e.updateCurrentRequestID(trackedID)
				actual, expected := decode(e, tc.text), decode(e, tc.record)

				require.Equal(t, tc.record, actual.Body().AsRaw())
				require.Equal(t, "2022-10-12T00:03:49Z", actual.Timestamp().AsTime().Format(time.RFC3339))

				require.Equal(t, expected.Body().AsRaw(), actual.Body().AsRaw())
				require.Equal(t, expected.Timestamp(), actual.Timestamp())
				require.Equal(t, expected.SeverityNumber(), actual.SeverityNumber())
				require.Equal(t, expected.SeverityText(), actual.SeverityText())
				require.Equal(t, expected.EventName(), actual.EventName())

				attributes := map[string]any{"type": eventType}
				if id, ok := tc.record["requestId"]; ok {
					attributes["faas.invocation_id"] = id
				} else if trackInvocationID {
					attributes["faas.invocation_id"] = trackedID
				}
				require.Equal(t, attributes, expected.Attributes().AsRaw())
				attributes["log.record.original"] = tc.text
				require.Equal(t, attributes, actual.Attributes().AsRaw())

				// The request ID of a log does not replace the tracked one.
				require.Equal(t, trackInvocationID, e.getCurrentRequestID() == trackedID)
			})
		}
	}
}

func TestUnmarshalOtherTextLogs(t *testing.T) {
	t.Parallel()

	const requestID = "79b4f56e-95b1-4643-9700-2807f4e68189"

	testCases := []struct {
		desc      string
		eventType string
		text      string
	}{
		{desc: "no prefix", text: "Plain text written directly to stdout\n"},
		{desc: "invalid timestamp", text: "12/10/2022\t" + requestID + "\tINFO\thello\n"},
		{desc: "invalid request ID", text: "2022-10-12T00:03:49.000Z\tuser-123\tINFO\thello\n"},
		{desc: "no message", text: "2022-10-12T00:03:49.000Z\t" + requestID + "\tINFO\n"},
		{desc: "Python", text: "[INFO]\t2022-10-12T00:03:49.000Z\t" + requestID + "\thello\n"},
		{desc: "platform event", eventType: "platform.report", text: "2022-10-12T00:03:49.000Z\t" + requestID + "\tINFO\thello\n"},
	}

	for _, tc := range testCases {
		t.Run(tc.desc, func(t *testing.T) {
			e := newTestExtension(t, &Config{})
			buf, err := json.Marshal([]event{{Time: "2022-10-12T00:03:50.000Z", Type: cmp.Or(tc.eventType, "function"), Record: tc.text}})
			require.NoError(t, err)
			logs, err := e.UnmarshalLogs(buf)
			require.NoError(t, err)
			require.Equal(t, 1, logs.LogRecordCount())

			logRecord := logs.ResourceLogs().At(0).ScopeLogs().At(0).LogRecords().At(0)
			require.Equal(t, tc.text, logRecord.Body().Str())
			require.Equal(t, "2022-10-12T00:03:50Z", logRecord.Timestamp().AsTime().Format(time.RFC3339))
			require.Equal(t, plog.SeverityNumberUnspecified, logRecord.SeverityNumber())
			expectedAttributes := map[string]any{"type": cmp.Or(tc.eventType, "function")}
			require.Equal(t, expectedAttributes, logRecord.Attributes().AsRaw())
		})
	}
}

type extensionHost map[component.ID]component.Component

func (h extensionHost) GetExtensions() map[component.ID]component.Component {
	return h
}

type fakeObjectEncoder struct {
	component.Component
	unmarshal func(buf []byte, logRecords plog.LogRecordSlice) error
}

func (f *fakeObjectEncoder) UnmarshalLogs(buf []byte) (plog.Logs, error) {
	logs := plog.NewLogs()
	return logs, f.unmarshal(buf, logs.ResourceLogs().AppendEmpty().ScopeLogs().AppendEmpty().LogRecords())
}

func newFallbackObjectExtension(t *testing.T, unmarshal func(buf []byte, logRecords plog.LogRecordSlice) error) *encodingExtension {
	t.Helper()
	encoderID := component.MustNewID("fake_object")
	e := newTestExtension(t, &Config{FallbackObjectEncoder: encoderID, TrackInvocationID: true})
	require.NoError(t, e.Start(t.Context(), extensionHost{encoderID: &fakeObjectEncoder{unmarshal: unmarshal}}))
	return e
}

func TestUnmarshalLogsFallbackObjectEncoder(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		desc              string
		eventType         string
		record            string
		expectedBody      string
		expectedEventName string
		expectedTime      string
		expectedSeverity  plog.SeverityNumber
		expectedFallback  bool
	}{
		{
			desc:             "JSON without message",
			eventType:        "function",
			record:           `{"level":"error","msg":"hello"}`,
			expectedBody:     `{"level":"error","msg":"hello"}`,
			expectedTime:     "2022-10-12T00:03:50.000Z",
			expectedSeverity: plog.SeverityNumberError,
			expectedFallback: true,
		},
		{
			desc:             "JSON with another timestamp format",
			eventType:        "extension",
			record:           `{"message":"hello","timestamp":"12/10/2022"}`,
			expectedBody:     `{"message":"hello","timestamp":"12/10/2022"}`,
			expectedTime:     "2022-10-12T00:03:50.000Z",
			expectedFallback: true,
		},
		{
			desc:             "AWS JSON",
			eventType:        "function",
			record:           `{"level":"INFO","message":"hello","timestamp":"2022-10-12T00:03:49.000Z"}`,
			expectedBody:     `{"level":"INFO","message":"hello","timestamp":"2022-10-12T00:03:49.000Z"}`,
			expectedTime:     "2022-10-12T00:03:49.000Z",
			expectedSeverity: plog.SeverityNumberInfo,
			expectedFallback: true,
		},
		{
			desc:             "text with a prefix",
			eventType:        "function",
			record:           `"2022-10-12T00:03:49.000Z\t-\tWARN\thello\n"`,
			expectedBody:     `{"level":"WARN","message":"hello","timestamp":"2022-10-12T00:03:49.000Z"}`,
			expectedTime:     "2022-10-12T00:03:49.000Z",
			expectedSeverity: plog.SeverityNumberWarn,
			expectedFallback: true,
		},
		{
			desc:             "JSON in text",
			eventType:        "function",
			record:           `" {\"msg\":\"hello\"}\n"`,
			expectedBody:     " {\"msg\":\"hello\"}\n",
			expectedTime:     "2022-10-12T00:03:50.000Z",
			expectedFallback: true,
		},
		{
			desc:         "text",
			eventType:    "function",
			record:       `"{hello}"`,
			expectedBody: "{hello}",
			expectedTime: "2022-10-12T00:03:50.000Z",
		},
		{
			desc:         "JSON in text with a number that is too large",
			eventType:    "function",
			record:       `"{\"size\":1e999}"`,
			expectedBody: `{"size":1e999}`,
			expectedTime: "2022-10-12T00:03:50.000Z",
		},
		{
			desc:         "null in text",
			eventType:    "function",
			record:       `"null"`,
			expectedBody: "null",
			expectedTime: "2022-10-12T00:03:50.000Z",
		},
		{
			desc:         "number in text",
			eventType:    "function",
			record:       `"123"`,
			expectedBody: "123",
			expectedTime: "2022-10-12T00:03:50.000Z",
		},
		{
			desc:              "platform event",
			eventType:         "platform.initRuntimeDone",
			record:            `{"status":"success"}`,
			expectedBody:      "INIT_RUNTIME_DONE Status: success",
			expectedEventName: "faas.invocation.update",
			expectedTime:      "2022-10-12T00:03:50.000Z",
		},
		{
			desc:         "platform event with JSON in text",
			eventType:    "platform.initRuntimeDone",
			record:       `"{\"status\":\"success\"}"`,
			expectedBody: `{"status":"success"}`,
			expectedTime: "2022-10-12T00:03:50.000Z",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.desc, func(t *testing.T) {
			usedFallback := false
			e := newFallbackObjectExtension(t, func(buf []byte, logRecords plog.LogRecordSlice) error {
				usedFallback = true
				logRecords.AppendEmpty().Body().SetStr(string(buf))
				return nil
			})
			e.updateCurrentRequestID("test-id")

			logs, err := e.UnmarshalLogs([]byte(`[{"time":"2022-10-12T00:03:50.000Z","type":"` + tc.eventType + `","record":` + tc.record + `}]`))
			require.NoError(t, err)
			require.Equal(t, tc.expectedFallback, usedFallback)
			require.Equal(t, 1, logs.LogRecordCount())

			logRecord := logs.ResourceLogs().At(0).ScopeLogs().At(0).LogRecords().At(0)
			expectedTime, err := time.Parse(time.RFC3339, tc.expectedTime)
			require.NoError(t, err)
			require.Equal(t, tc.expectedBody, logRecord.Body().Str())
			require.Equal(t, pcommon.NewTimestampFromTime(expectedTime), logRecord.Timestamp())
			require.NotZero(t, logRecord.ObservedTimestamp())
			require.Equal(t, tc.expectedSeverity, logRecord.SeverityNumber())
			require.Equal(t, tc.expectedEventName, logRecord.EventName())
			attributes := map[string]any{"type": tc.eventType, "faas.invocation_id": "test-id"}
			if strings.HasPrefix(tc.eventType, platformPrefix) {
				_, hasOriginal := logRecord.Attributes().Get("log.record.original")
				require.False(t, hasOriginal)
			} else {
				var original any
				require.NoError(t, json.Unmarshal([]byte(tc.record), &original))
				if !reflect.DeepEqual(original, logRecord.Body().AsRaw()) {
					attributes["log.record.original"] = original
				}
			}
			require.Equal(t, attributes, logRecord.Attributes().AsRaw())
		})
	}
}

func TestUnmarshalLogsFallbackObjectEncoderCombinesBodies(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		expectedBody any
		desc         string
		bodies       []string
	}{
		{
			desc: "no body",
		},
		{
			desc:         "one body",
			bodies:       []string{"first"},
			expectedBody: "first",
		},
		{
			desc:         "many bodies",
			bodies:       []string{"first", "second"},
			expectedBody: []any{"first", "second"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.desc, func(t *testing.T) {
			e := newFallbackObjectExtension(t, func(_ []byte, logRecords plog.LogRecordSlice) error {
				for _, body := range tc.bodies {
					logRecords.AppendEmpty().Body().SetStr(body)
				}
				return nil
			})

			logs, err := e.UnmarshalLogs([]byte(`[{"time":"2022-10-12T00:03:50.000Z","type":"function","record":{"msg":"hello"}}]`))
			require.NoError(t, err)
			require.Equal(t, 1, logs.LogRecordCount())
			require.Equal(t, tc.expectedBody, logs.ResourceLogs().At(0).ScopeLogs().At(0).LogRecords().At(0).Body().AsRaw())
		})
	}
}

func TestUnmarshalLogsFallbackObjectEncoderError(t *testing.T) {
	t.Parallel()

	e := newFallbackObjectExtension(t, func([]byte, plog.LogRecordSlice) error { return errors.New("bad log") })

	logs, err := e.UnmarshalLogs([]byte(`[
		{"time":"2022-10-12T00:03:50.000Z","type":"function","record":{"msg":"hello"}},
		{"time":"2022-10-12T00:03:50.000Z","type":"function","record":"valid"}
	]`))
	require.EqualError(t, err, "failed to decode JSON log: bad log")
	require.Equal(t, 1, logs.LogRecordCount())
	require.Equal(t, "valid", logs.ResourceLogs().At(0).ScopeLogs().At(0).LogRecords().At(0).Body().Str())
}

func TestFallbackObjectEncoderConfig(t *testing.T) {
	t.Parallel()

	encoderID := component.MustNewID("fake_object")
	e := newTestExtension(t, &Config{FallbackObjectEncoder: encoderID})

	require.Equal(t, []component.ID{encoderID}, e.Dependencies())
	require.EqualError(t, e.Start(t.Context(), extensionHost{}), `unknown encoding extension "fake_object"`)
	require.EqualError(t, e.Start(t.Context(), extensionHost{encoderID: struct{ component.Component }{}}), `extension "fake_object" is not a logs unmarshaler`)

	require.Empty(t, newTestExtension(t, &Config{}).Dependencies())

	settings := extensiontest.NewNopSettings(metadata.Type)
	_, err := NewFactory().Create(t.Context(), settings, &Config{FallbackObjectEncoder: settings.ID})
	require.ErrorContains(t, err, "fallback_object_encoder cannot be the extension itself")
}

type fakeStringEncoder struct {
	component.Component
	unmarshal func(buf []byte, logRecords plog.LogRecordSlice) error
}

func (f *fakeStringEncoder) UnmarshalLogs(buf []byte) (plog.Logs, error) {
	logs := plog.NewLogs()
	return logs, f.unmarshal(buf, logs.ResourceLogs().AppendEmpty().ScopeLogs().AppendEmpty().LogRecords())
}

func newFallbackStringExtension(t *testing.T, unmarshal func(buf []byte, logRecords plog.LogRecordSlice) error) *encodingExtension {
	t.Helper()
	encoderID := component.MustNewID("fake_string")
	e := newTestExtension(t, &Config{FallbackStringEncoder: encoderID, TrackInvocationID: true})
	require.NoError(t, e.Start(t.Context(), extensionHost{encoderID: &fakeStringEncoder{unmarshal: unmarshal}}))
	return e
}

func TestUnmarshalLogsFallbackStringEncoder(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		expectedBody     any
		desc             string
		eventType        string
		recordJSON       string
		expectedFallback bool
	}{
		{
			desc:             "generic plain-text log",
			eventType:        "function",
			recordJSON:       `"plain text written directly to stdout"`,
			expectedBody:     "decoded: plain text written directly to stdout",
			expectedFallback: true,
		},
		{
			desc:             "generic bracketed text log",
			eventType:        "extension",
			recordJSON:       `"[INFO] Hello world, I am an extension!"`,
			expectedBody:     "decoded: [INFO] Hello world, I am an extension!",
			expectedFallback: true,
		},
		{
			desc:       "AWS text log",
			eventType:  "function",
			recordJSON: `"2022-10-12T00:03:50.000Z\t34472a47-5ff0-4df9-a9ad-03776afa5473\tINFO\tHello world"`,
			expectedBody: map[string]any{
				"timestamp": "2022-10-12T00:03:50.000Z",
				"requestId": "34472a47-5ff0-4df9-a9ad-03776afa5473",
				"level":     "INFO",
				"message":   "Hello world",
			},
		},
		{
			desc:       "AWS text log with trailing newline",
			eventType:  "function",
			recordJSON: `"2022-10-12T00:03:50.000Z\t34472a47-5ff0-4df9-a9ad-03776afa5473\tINFO\tHello world\n"`,
			expectedBody: map[string]any{
				"timestamp": "2022-10-12T00:03:50.000Z",
				"requestId": "34472a47-5ff0-4df9-a9ad-03776afa5473",
				"level":     "INFO",
				"message":   "Hello world",
			},
		},
		{
			desc:         "JSON log",
			eventType:    "function",
			recordJSON:   `{"message":"JSON log"}`,
			expectedBody: map[string]any{"message": "JSON log"},
		},
		{
			desc:       "structured JSON log",
			eventType:  "function",
			recordJSON: `{"message":"JSON log","context":{"items":["a",2]}}`,
			expectedBody: map[string]any{
				"message": "JSON log",
				"context": map[string]any{"items": []any{"a", float64(2)}},
			},
		},
		{
			desc:         "platform event",
			eventType:    "platform.initRuntimeDone",
			recordJSON:   `{"status":"success"}`,
			expectedBody: "INIT_RUNTIME_DONE Status: success",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.desc, func(t *testing.T) {
			usedFallback := false
			e := newFallbackStringExtension(t, func(buf []byte, logRecords plog.LogRecordSlice) error {
				usedFallback = true
				logRecords.AppendEmpty().Body().SetStr("decoded: " + string(buf))
				return nil
			})
			e.updateCurrentRequestID("test-id")

			logs, err := e.UnmarshalLogs([]byte(`[{"time":"2022-10-12T00:03:50.000Z","type":"` + tc.eventType + `","record":` + tc.recordJSON + `}]`))
			require.NoError(t, err)
			require.Equal(t, tc.expectedFallback, usedFallback)
			require.Equal(t, 1, logs.LogRecordCount())

			logRecord := logs.ResourceLogs().At(0).ScopeLogs().At(0).LogRecords().At(0)
			require.Equal(t, tc.expectedBody, logRecord.Body().AsRaw())
			require.Equal(t, tc.eventType, logRecord.Attributes().AsRaw()["type"])
			if strings.HasPrefix(tc.eventType, platformPrefix) {
				_, hasOriginal := logRecord.Attributes().Get("log.record.original")
				require.False(t, hasOriginal)
			} else {
				var original any
				require.NoError(t, json.Unmarshal([]byte(tc.recordJSON), &original))
				if reflect.DeepEqual(original, logRecord.Body().AsRaw()) {
					_, hasOriginal := logRecord.Attributes().Get("log.record.original")
					require.False(t, hasOriginal)
				} else {
					require.Equal(t, original, logRecord.Attributes().AsRaw()["log.record.original"])
				}
			}
		})
	}
}

func TestUnmarshalLogsFallbackStringEncoderUnset(t *testing.T) {
	t.Parallel()

	e := newTestExtension(t, &Config{TrackInvocationID: true})
	require.NoError(t, e.Start(t.Context(), extensionHost{}))
	e.updateCurrentRequestID("test-id")

	logs, err := e.UnmarshalLogs([]byte(`[{"time":"2022-10-12T00:03:50.000Z","type":"function","record":"plain text written directly to stdout"}]`))
	require.NoError(t, err)
	require.Equal(t, 1, logs.LogRecordCount())
	logRecord := logs.ResourceLogs().At(0).ScopeLogs().At(0).LogRecords().At(0)
	require.Equal(t, "plain text written directly to stdout", logRecord.Body().Str())
	require.Equal(t, "test-id", logRecord.Attributes().AsRaw()["faas.invocation_id"])
}

func TestUnmarshalLogsFallbackStringEncoderError(t *testing.T) {
	t.Parallel()

	e := newFallbackStringExtension(t, func([]byte, plog.LogRecordSlice) error { return errors.New("bad log") })

	logs, err := e.UnmarshalLogs([]byte(`[
		{"time":"2022-10-12T00:03:50.000Z","type":"function","record":"plain text"},
		{"time":"2022-10-12T00:03:50.000Z","type":"function","record":"2022-10-12T00:03:50.000Z\t34472a47-5ff0-4df9-a9ad-03776afa5473\tINFO\tHello world"}
	]`))
	require.EqualError(t, err, "failed to decode text log: bad log")
	require.Equal(t, 1, logs.LogRecordCount())
	require.Equal(t, map[string]any{
		"timestamp": "2022-10-12T00:03:50.000Z",
		"requestId": "34472a47-5ff0-4df9-a9ad-03776afa5473",
		"level":     "INFO",
		"message":   "Hello world",
	}, logs.ResourceLogs().At(0).ScopeLogs().At(0).LogRecords().At(0).Body().AsRaw())
}

func TestFallbackStringEncoderConfig(t *testing.T) {
	t.Parallel()

	encoderID := component.MustNewID("fake_string")
	e := newTestExtension(t, &Config{FallbackStringEncoder: encoderID})

	require.Equal(t, []component.ID{encoderID}, e.Dependencies())
	require.EqualError(t, e.Start(t.Context(), extensionHost{}), `unknown encoding extension "fake_string"`)
	require.EqualError(t, e.Start(t.Context(), extensionHost{encoderID: struct{ component.Component }{}}), `extension "fake_string" is not a logs unmarshaler`)

	require.Empty(t, newTestExtension(t, &Config{}).Dependencies())
	require.NoError(t, newTestExtension(t, &Config{}).Start(t.Context(), extensionHost{}))

	settings := extensiontest.NewNopSettings(metadata.Type)
	_, err := NewFactory().Create(t.Context(), settings, &Config{FallbackStringEncoder: settings.ID})
	require.ErrorContains(t, err, "fallback_string_encoder cannot be the extension itself")
}

func TestCreateLogs(t *testing.T) {
	t.Parallel()

	type logInfo struct {
		jsonBody          map[string]any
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
			desc: "Invalid timestamps with a valid function log",
			slice: []event{
				{
					Time:   "invalid",
					Type:   "platform.report",
					Record: map[string]any{"requestId": "test-id"},
				},
				{
					Time:   "2022-10-12T00:03:50.000Z",
					Type:   "function",
					Record: map[string]any{"timestamp": "invalid", "message": "invalid record"},
				},
				{
					Time:   "2022-10-12T00:03:50.000Z",
					Type:   "function",
					Record: "Hello world",
				},
			},
			expectedLogs: []logInfo{
				{
					logType:   "function",
					timestamp: "2022-10-12T00:03:50.000Z",
					jsonBody:  map[string]any{"timestamp": "invalid", "message": "invalid record"},
				},
				{
					logType:   "function",
					timestamp: "2022-10-12T00:03:50.000Z",
					body:      "Hello world",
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
					body:              "START RequestId: 34472c47-5ff0-4df5-a9ad-03776afa5473",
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
					body:              "END RequestId: 34472c47-5ff0-4df5-a9ad-03776afa5473",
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
					logType:   "function",
					timestamp: "2022-10-12T00:03:50.000Z",
					jsonBody: map[string]any{
						"timestamp": "2022-10-12T00:03:50.000Z",
						"level":     "INFO",
						"requestId": "79b4f56e-95b1-4643-9700-2807f4e68189",
						"message":   "Hello world, I am a function!",
					},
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
					containsRequestID: true,
					requestID:         "79b4f56e-95b1-4643-9700-2807f4e6",
					severityText:      "Info",
					severityNumber:    plog.SeverityNumberInfo,
					jsonBody: map[string]any{
						"timestamp":    "2026-02-26T20:15:32.000Z",
						"level":        "INFO",
						"requestId":    "79b4f56e-95b1-4643-9700-2807f4e6",
						"message":      "Hello world, I am a function with extra data!",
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
					logType:   "function",
					timestamp: "2026-02-26T20:15:32.000Z",
					jsonBody: map[string]any{
						"timestamp": "2026-02-26T20:15:32.000Z",
						"level":     "INFO",
						"requestId": "79b4f56e-95b1-4643-9700-2807f4e6",
						"message":   "Hello world, I am a function with overridden type field!",
						"type":      "override",
					},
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
					logType:   "extension",
					timestamp: "2022-10-12T00:03:50.000Z",
					jsonBody: map[string]any{
						"timestamp": "2022-10-12T00:03:50.000Z",
						"level":     "INFO",
						"requestId": "79b4f56e-95b1-4643-9700-2807f4e68689",
						"message":   "Hello world, I am an extension!",
					},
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
					logType:   "extension",
					timestamp: "2022-10-12T00:03:50.000Z",
					jsonBody: map[string]any{
						"timestamp": "2022-10-12T00:03:50.000Z",
						"level":     "anything",
						"requestId": "79b4f56e-95b1-4643-9700-2807f4e68689",
						"message":   "Hello world, I am an extension!",
					},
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
					body:              "START RequestId: test-id",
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
			e := newTestExtension(t, &Config{TrackInvocationID: true})
			log, err := e.createLogs(tc.slice)
			if tc.expectError {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			require.Equal(t, 1, log.ResourceLogs().Len())
			resourceLog := log.ResourceLogs().At(0)
			require.Zero(t, resourceLog.Resource().Attributes().Len())
			require.Equal(t, 1, resourceLog.ScopeLogs().Len())
			scopeLog := resourceLog.ScopeLogs().At(0)
			require.Equal(t, len(tc.expectedLogs), scopeLog.LogRecords().Len())

			for i, expected := range tc.expectedLogs {
				logRecord := scopeLog.LogRecords().At(i)
				expectedEventName := ""
				if strings.HasPrefix(expected.logType, platformPrefix) {
					expectedEventName = "faas.invocation.update"
					switch expected.logType {
					case platformInitReport, platformReport, platformRestoreReport:
						expectedEventName = "faas.invocation.summary"
					}
				}
				require.Equal(t, expectedEventName, logRecord.EventName())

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
				if expected.jsonBody != nil {
					require.Equal(t, expected.jsonBody, logRecord.Body().AsRaw())
				} else {
					require.Equal(t, expected.body, logRecord.Body().Str())
				}
			}
		})
	}
}

func TestCreateLogsPlatformReport(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		expectedAttributes map[string]any
		desc               string
		expectedType       string
		expectedTimestamp  string
		expectedBody       string
		slice              []event
		expectedLogRecords int
		expectError        bool
	}{
		{
			desc: "platform.report - valid metrics",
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
			expectedLogRecords: 1,
			expectedType:       "platform.report",
			expectedTimestamp:  "2022-10-12T00:03:50.000Z",
			expectedBody:       "REPORT RequestId: test-request-id-123 Duration: 123.45 ms Billed Duration: 124 ms Memory Size: 512 MB Max Memory Used: 256 MB",
			expectError:        false,
		},
		{
			desc: "platform.report - status failure adds Status suffix",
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
			expectedLogRecords: 1,
			expectedType:       "platform.report",
			expectedTimestamp:  "2022-10-12T00:03:50.000Z",
			expectedBody:       "REPORT RequestId: test-request-id-123 Duration: 123.45 ms Billed Duration: 124 ms Memory Size: 512 MB Max Memory Used: 256 MB Status: failure",
			expectError:        false,
		},
		{
			desc: "platform.report - missing requestId",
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
			expectedLogRecords: 1,
			expectedType:       "platform.report",
			expectedTimestamp:  "2022-10-12T00:03:50.000Z",
			expectedBody:       "",
			expectError:        false,
		},
		{
			desc: "platform.report - invalid timestamp",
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
			expectError: true,
		},
		{
			desc: "platform.report - missing metrics",
			slice: []event{
				{
					Time: "2022-10-12T00:03:50.000Z",
					Type: "platform.report",
					Record: map[string]any{
						"requestId": "test-request-id-123",
					},
				},
			},
			expectedLogRecords: 1,
			expectedType:       "platform.report",
			expectedTimestamp:  "2022-10-12T00:03:50.000Z",
			expectedBody:       "REPORT RequestId: test-request-id-123",
			expectError:        false,
		},
		{
			desc: "platform.report - invalid metrics format",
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
			expectedLogRecords: 1,
			expectedType:       "platform.report",
			expectedTimestamp:  "2022-10-12T00:03:50.000Z",
			expectedBody:       "REPORT RequestId: test-request-id-123",
			expectError:        false,
		},
		{
			desc: "platform.report - record not a map",
			slice: []event{
				{
					Time:   "2022-10-12T00:03:50.000Z",
					Type:   "platform.report",
					Record: "invalid record format",
				},
			},
			expectedLogRecords: 1,
			expectError:        false,
			expectedType:       "platform.report",
			expectedTimestamp:  "2022-10-12T00:03:50.000Z",
			expectedBody:       "invalid record format",
		},
		{
			desc: "platform.report - with initDurationMs",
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
			expectedLogRecords: 1,
			expectedType:       "platform.report",
			expectedTimestamp:  "2022-10-12T00:03:50.000Z",
			expectedBody:       "REPORT RequestId: test-request-id-123 Duration: 123.45 ms Billed Duration: 124 ms Memory Size: 512 MB Max Memory Used: 256 MB Init Duration: 50.50 ms",
			expectError:        false,
		},
		{
			desc: "platform.report - with invalid initDurationMs type",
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
			expectedLogRecords: 1,
			expectedType:       "platform.report",
			expectedTimestamp:  "2022-10-12T00:03:50.000Z",
			expectedBody:       "REPORT RequestId: test-request-id-123 Duration: 123.45 ms Billed Duration: 124 ms Memory Size: 512 MB Max Memory Used: 256 MB",
			expectError:        false,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.desc, func(t *testing.T) {
			e := newTestExtension(t, &Config{TrackInvocationID: true})
			log, err := e.createLogs(tc.slice)
			if tc.expectError {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
				require.Equal(t, 1, log.ResourceLogs().Len())
				resourceLog := log.ResourceLogs().At(0)
				require.Equal(t, 1, resourceLog.ScopeLogs().Len())
				scopeLog := resourceLog.ScopeLogs().At(0)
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
		desc      string
		requestID string
		eventType string
		record    map[string]any
		expected  string
	}{
		{
			desc:      "platform.start with requestID and version",
			requestID: "test-request-id",
			eventType: "platform.start",
			record:    map[string]any{"version": "$LATEST"},
			expected:  "START RequestId: test-request-id Version: $LATEST",
		},
		{
			desc:      "platform.start with empty requestId",
			requestID: "",
			eventType: "platform.start",
			record:    map[string]any{"version": "$LATEST"},
			expected:  "",
		},
		{
			desc:      "platform.start without version",
			requestID: "test-request-id",
			eventType: "platform.start",
			record:    map[string]any{},
			expected:  "START RequestId: test-request-id",
		},
		{
			desc:      "platform.runtimeDone with requestID",
			requestID: "test-request-id",
			eventType: "platform.runtimeDone",
			record:    map[string]any{},
			expected:  "END RequestId: test-request-id",
		},
		{
			desc:      "platform.runtimeDone with empty requestId",
			requestID: "",
			eventType: "platform.runtimeDone",
			record:    map[string]any{},
			expected:  "",
		},
		{
			desc:      "platform.report with valid metrics",
			requestID: "test-request-id",
			eventType: "platform.report",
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
			desc:      "platform.report with status success does not add Status suffix",
			requestID: "test-request-id",
			eventType: "platform.report",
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
			desc:      "platform.report with status timeout adds Status suffix",
			requestID: "test-request-id",
			eventType: "platform.report",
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
			desc:      "platform.report with missing metrics",
			requestID: "test-request-id",
			eventType: "platform.report",
			record:    map[string]any{},
			expected:  "REPORT RequestId: test-request-id",
		},
		{
			desc:      "platform.initStart with runtimeVersion and runtimeVersionArn",
			requestID: "",
			eventType: "platform.initStart",
			record: map[string]any{
				"runtimeVersion":    "python:3.9",
				"runtimeVersionArn": "arn:aws:lambda:us-east-1::runtime:python:3.9",
			},
			expected: "INIT_START Runtime Version: python:3.9 Runtime Version ARN: arn:aws:lambda:us-east-1::runtime:python:3.9",
		},
		{
			desc:      "platform.initStart with only runtimeVersion",
			requestID: "",
			eventType: "platform.initStart",
			record: map[string]any{
				"runtimeVersion": "nodejs:18",
			},
			expected: "INIT_START Runtime Version: nodejs:18 Runtime Version ARN: ",
		},
		{
			desc:      "platform.initStart with only runtimeVersionArn",
			requestID: "",
			eventType: "platform.initStart",
			record: map[string]any{
				"runtimeVersionArn": "arn:aws:lambda:us-east-1::runtime:go:1.x",
			},
			expected: "INIT_START Runtime Version:  Runtime Version ARN: arn:aws:lambda:us-east-1::runtime:go:1.x",
		},
		{
			desc:      "platform.initStart with empty record",
			requestID: "",
			eventType: "platform.initStart",
			record:    map[string]any{},
			expected:  "",
		},
		{
			desc:      "platform.initRuntimeDone with status success",
			requestID: "",
			eventType: "platform.initRuntimeDone",
			record: map[string]any{
				"status": "success",
			},
			expected: "INIT_RUNTIME_DONE Status: success",
		},
		{
			desc:      "platform.initRuntimeDone with status failure",
			requestID: "",
			eventType: "platform.initRuntimeDone",
			record: map[string]any{
				"status": "failure",
			},
			expected: "INIT_RUNTIME_DONE Status: failure",
		},
		{
			desc:      "platform.initRuntimeDone with empty status",
			requestID: "",
			eventType: "platform.initRuntimeDone",
			record: map[string]any{
				"status": "",
			},
			expected: "",
		},
		{
			desc:      "platform.initRuntimeDone with missing status",
			requestID: "",
			eventType: "platform.initRuntimeDone",
			record:    map[string]any{},
			expected:  "",
		},
		{
			desc:      "platform.initReport with all fields",
			requestID: "",
			eventType: "platform.initReport",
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
			desc:      "platform.initReport with provisioned-concurrency",
			requestID: "",
			eventType: "platform.initReport",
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
			desc:      "platform.initReport with empty record",
			requestID: "",
			eventType: "platform.initReport",
			record:    map[string]any{},
			expected:  "",
		},
		{
			desc:      "platform.initReport with only initType",
			requestID: "",
			eventType: "platform.initReport",
			record: map[string]any{
				"initializationType": "on-demand",
			},
			expected: "INIT_REPORT Initialization Type: on-demand Phase:  Status:  Duration: 0.00 ms",
		},
		{
			desc:      "platform.restoreStart with runtimeVersion and runtimeVersionArn",
			requestID: "",
			eventType: "platform.restoreStart",
			record: map[string]any{
				"runtimeVersion":    "python:3.9",
				"runtimeVersionArn": "arn:aws:lambda:us-east-1::runtime:python:3.9",
			},
			expected: "RESTORE_START Runtime Version: python:3.9 Runtime Version ARN: arn:aws:lambda:us-east-1::runtime:python:3.9",
		},
		{
			desc:      "platform.restoreStart with empty record",
			requestID: "",
			eventType: "platform.restoreStart",
			record:    map[string]any{},
			expected:  "",
		},
		{
			desc:      "platform.restoreRuntimeDone with status",
			requestID: "",
			eventType: "platform.restoreRuntimeDone",
			record: map[string]any{
				"status": "success",
			},
			expected: "RESTORE_RUNTIME_DONE Status: success",
		},
		{
			desc:      "platform.restoreRuntimeDone with empty status",
			requestID: "",
			eventType: "platform.restoreRuntimeDone",
			record: map[string]any{
				"status": "",
			},
			expected: "",
		},
		{
			desc:      "platform.restoreReport with status and duration",
			requestID: "",
			eventType: "platform.restoreReport",
			record: map[string]any{
				"status": "success",
				"metrics": map[string]any{
					"durationMs": 50.25,
				},
			},
			expected: "RESTORE_REPORT Status: success Duration: 50.25 ms",
		},
		{
			desc:      "platform.restoreReport with empty status",
			requestID: "",
			eventType: "platform.restoreReport",
			record: map[string]any{
				"status": "",
				"metrics": map[string]any{
					"durationMs": 50.25,
				},
			},
			expected: "",
		},
		{
			desc:      "platform.restoreReport with zero duration",
			requestID: "",
			eventType: "platform.restoreReport",
			record: map[string]any{
				"status": "success",
				"metrics": map[string]any{
					"durationMs": 0.0,
				},
			},
			expected: "RESTORE_REPORT Status: success Duration: 0.00 ms",
		},
		{
			desc:      "platform.restoreReport with no duration",
			requestID: "",
			eventType: "platform.restoreReport",
			record: map[string]any{
				"status":  "success",
				"metrics": map[string]any{},
			},
			expected: "",
		},
		{
			desc:      "platform.telemetrySubscription with name and types",
			requestID: "",
			eventType: "platform.telemetrySubscription",
			record: map[string]any{
				"name":  "my-extension",
				"types": []any{"platform", "function"},
			},
			expected: "TELEMETRY: my-extension Subscribed Types: [platform function]",
		},
		{
			desc:      "platform.telemetrySubscription with empty name",
			requestID: "",
			eventType: "platform.telemetrySubscription",
			record: map[string]any{
				"name":  "",
				"types": []any{"platform"},
			},
			expected: "",
		},
		{
			desc:      "platform.extension with all fields",
			requestID: "",
			eventType: "platform.extension",
			record: map[string]any{
				"name":   "my-extension",
				"state":  "Ready",
				"events": []any{"INVOKE", "SHUTDOWN"},
			},
			expected: "EXTENSION Name: my-extension State: Ready Events: [INVOKE SHUTDOWN]",
		},
		{
			desc:      "platform.extension with empty name",
			requestID: "",
			eventType: "platform.extension",
			record: map[string]any{
				"name":   "",
				"state":  "Ready",
				"events": []any{"INVOKE"},
			},
			expected: "",
		},
		{
			desc:      "platform.logsDropped with all fields",
			requestID: "",
			eventType: "platform.logsDropped",
			record: map[string]any{
				"droppedRecords": float64(10),
				"droppedBytes":   float64(1024),
				"reason":         "Consumer is too slow",
			},
			expected: "LOGS_DROPPED DroppedRecords: 10 DroppedBytes: 1024 Reason: Consumer is too slow",
		},
		{
			desc:      "platform.logsDropped with empty reason",
			requestID: "",
			eventType: "platform.logsDropped",
			record: map[string]any{
				"droppedRecords": float64(10),
				"droppedBytes":   float64(1024),
				"reason":         "",
			},
			expected: "",
		},
		{
			desc:      "unknown event type",
			requestID: "test-id",
			eventType: "platform.unknown",
			record:    map[string]any{},
			expected:  "",
		},
		{
			desc:      "function event type",
			requestID: "test-id",
			eventType: "function",
			record:    map[string]any{},
			expected:  "",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.desc, func(t *testing.T) {
			result := createPlatformMessage(tc.requestID, tc.eventType, tc.record)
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
		"TRCE":     plog.SeverityNumberTrace,
		"DBUG":     plog.SeverityNumberDebug,
		"FAIL":     plog.SeverityNumberError,
		"CRIT":     plog.SeverityNumberFatal,
	}
	for level, number := range goldenMapping {
		require.Equal(t, number, severityTextToNumber(level))
	}

	others := []string{"", "UNKNOWN", "other", "anything"}
	for _, level := range others {
		require.Equal(t, plog.SeverityNumberUnspecified, severityTextToNumber(level))
	}
}

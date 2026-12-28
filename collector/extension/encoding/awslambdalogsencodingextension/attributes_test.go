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

package awslambdalogsencodingextension

import (
	"testing"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/extension/extensiontest"
	"go.opentelemetry.io/collector/featuregate"
	"go.opentelemetry.io/collector/pdata/plog"

	"github.com/open-telemetry/opentelemetry-lambda/collector/extension/encoding/awslambdalogsencodingextension/internal/metadata"
)

func setGates(t *testing.T, emit, skip bool) {
	t.Helper()
	for gate, enabled := range map[*featuregate.Gate]bool{
		metadata.ExtensionAwsLambdaLogsEncodingEmitFieldsUsingSemconvFeatureGate: emit,
		metadata.ExtensionAwsLambdaLogsEncodingSkipNonSemconvFieldsFeatureGate:   skip,
	} {
		previous := gate.IsEnabled()
		require.NoError(t, featuregate.GlobalRegistry().Set(gate.ID(), enabled))
		t.Cleanup(func() { require.NoError(t, featuregate.GlobalRegistry().Set(gate.ID(), previous)) })
	}
}

func unmarshalEvent(t *testing.T, event string) plog.LogRecord {
	t.Helper()
	e := newTestExtension(t, &Config{})
	logs, err := e.UnmarshalLogs([]byte("[" + event + "]"))
	require.NoError(t, err)
	require.Equal(t, 1, logs.LogRecordCount())
	return logs.ResourceLogs().At(0).ScopeLogs().At(0).LogRecords().At(0)
}

func TestSemconvFields(t *testing.T) {
	setGates(t, true, true)

	testCases := []struct {
		attributes map[string]any
		eventType  string
		record     string
		eventName  string
		body       string
	}{
		{
			eventType: "platform.initStart",
			record: `{"initializationType":"on-demand","phase":"init","runtimeVersion":"nodejs-14.v3","runtimeVersionArn":"arn",
				"functionName":"myFunction","functionVersion":"$LATEST","instanceId":"82561ce0","instanceMaxMemory":268435456}`,
			eventName: "faas.invocation.update",
			body:      "INIT_START Runtime Version: nodejs-14.v3 Runtime Version ARN: arn",
			attributes: map[string]any{
				"aws.lambda.initialization.phase": "init",
				"aws.lambda.initialization.type":  "on-demand",
				"aws.lambda.runtime.arn":          "arn",
				"aws.lambda.runtime.version":      "nodejs-14.v3",
				"faas.max_memory":                 int64(268435456),
			},
		},
		{
			eventType: "platform.initRuntimeDone",
			record: `{"initializationType":"on-demand","phase":"init","status":"error","errorType":"Runtime.ExitError",
				"spans":[{"name":"someTimeSpan","start":"2022-06-02T12:02:33.913Z","durationMs":70.5}]}`,
			eventName: "faas.invocation.update",
			body:      "INIT_RUNTIME_DONE Status: error",
			attributes: map[string]any{
				"aws.lambda.initialization.phase": "init",
				"aws.lambda.initialization.type":  "on-demand",
				"aws.lambda.spans": []any{
					map[string]any{"name": "someTimeSpan", "start_time": "2022-06-02T12:02:33.913Z", "duration": 0.0705},
				},
				"aws.lambda.status": "error",
				"error.type":        "Runtime.ExitError",
			},
		},
		{
			eventType: "platform.initReport",
			record:    `{"initializationType":"on-demand","phase":"init","status":"success","metrics":{"durationMs":125.5}}`,
			eventName: "faas.invocation.update",
			body:      "INIT_REPORT Initialization Type: on-demand Phase: init Status: success Duration: 125.50 ms",
			attributes: map[string]any{
				"aws.lambda.initialization.phase": "init",
				"aws.lambda.initialization.type":  "on-demand",
				"aws.lambda.status":               "success",
				"faas.init.duration":              0.1255,
			},
		},
		{
			eventType: "platform.start",
			record: `{"requestId":"6d68ca91","version":"$LATEST",
				"tracing":{"spanId":"54565fb41ac79632","type":"X-Amzn-Trace-Id","value":"Root=1-62e900b2-710d76f009d6e7785905449a"}}`,
			eventName: "faas.invocation.update",
			body:      "START RequestId: 6d68ca91 Version: $LATEST",
			attributes: map[string]any{
				"aws.lambda.tracing.span_id": "54565fb41ac79632",
				"aws.lambda.tracing.type":    "X-Amzn-Trace-Id",
				"aws.lambda.tracing.value":   "Root=1-62e900b2-710d76f009d6e7785905449a",
				"faas.invocation_id":         "6d68ca91",
			},
		},
		{
			eventType: "platform.runtimeDone",
			record:    `{"requestId":"6d68ca91","status":"success","metrics":{"durationMs":140.0,"producedBytes":16}}`,
			eventName: "faas.invocation.update",
			body:      "END RequestId: 6d68ca91",
			attributes: map[string]any{
				"aws.lambda.produced_bytes": int64(16),
				"aws.lambda.status":         "success",
				"faas.invocation.duration":  0.14,
				"faas.invocation_id":        "6d68ca91",
			},
		},
		{
			eventType: "platform.report",
			record: `{"requestId":"6d68ca91","status":"timeout","metrics":{"billedDurationMs":694,"durationMs":693.92,
				"initDurationMs":397.5,"maxMemoryUsedMB":84,"memorySizeMB":128,"restoreDurationMs":250}}`,
			eventName: "faas.invocation.summary",
			body: "REPORT RequestId: 6d68ca91 Duration: 693.92 ms Billed Duration: 694 ms Memory Size: 128 MB" +
				" Max Memory Used: 84 MB Init Duration: 397.50 ms Status: timeout",
			attributes: map[string]any{
				"aws.lambda.restore.duration":      0.25,
				"aws.lambda.status":                "timeout",
				"faas.init.duration":               0.3975,
				"faas.invocation.billed_duration":  0.694,
				"faas.invocation.duration":         0.69392,
				"faas.invocation.memory.max_usage": int64(88080384),
				"faas.invocation_id":               "6d68ca91",
				"faas.max_memory":                  int64(134217728),
			},
		},
		{
			eventType: "platform.restoreReport",
			record:    `{"status":"success","metrics":{"durationMs":15.5}}`,
			eventName: "faas.invocation.update",
			body:      "RESTORE_REPORT Status: success Duration: 15.50 ms",
			attributes: map[string]any{
				"aws.lambda.restore.duration": 0.0155,
				"aws.lambda.status":           "success",
			},
		},
		{
			eventType: "platform.extension",
			record:    `{"name":"my-extension","state":"Ready","events":["INVOKE","SHUTDOWN"]}`,
			eventName: "faas.invocation.update",
			body:      "EXTENSION Name: my-extension State: Ready Events: [INVOKE SHUTDOWN]",
			attributes: map[string]any{
				"aws.lambda.extension.events": []any{"INVOKE", "SHUTDOWN"},
				"aws.lambda.extension.name":   "my-extension",
				"aws.lambda.extension.state":  "Ready",
			},
		},
		{
			eventType: "platform.telemetrySubscription",
			record:    `{"name":"my-extension","state":"Subscribed","types":["platform","function"]}`,
			eventName: "faas.invocation.update",
			body:      "TELEMETRY: my-extension Subscribed Types: [platform function]",
			attributes: map[string]any{
				"aws.lambda.extension.name":               "my-extension",
				"aws.lambda.extension.state":              "Subscribed",
				"aws.lambda.telemetry.subscription_types": []any{"platform", "function"},
			},
		},
		{
			eventType: "platform.logsDropped",
			record:    `{"droppedBytes":12345,"droppedRecords":123,"reason":"slow consumer"}`,
			eventName: "faas.invocation.update",
			body:      "LOGS_DROPPED DroppedRecords: 123 DroppedBytes: 12345 Reason: slow consumer",
			attributes: map[string]any{
				"aws.lambda.logs_dropped.bytes":   int64(12345),
				"aws.lambda.logs_dropped.reason":  "slow consumer",
				"aws.lambda.logs_dropped.records": int64(123),
			},
		},
		{
			eventType:  "function",
			record:     `{"timestamp":"2022-10-12T00:03:50.000Z","level":"INFO","message":"hello","status":"paid"}`,
			body:       `{"level":"INFO","message":"hello","status":"paid","timestamp":"2022-10-12T00:03:50.000Z"}`,
			attributes: map[string]any{},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.eventType, func(t *testing.T) {
			logRecord := unmarshalEvent(t, `{"time":"2022-10-12T00:03:50.000Z","type":"`+tc.eventType+`","record":`+tc.record+`}`)
			require.Equal(t, tc.eventName, logRecord.EventName())
			require.Equal(t, tc.body, logRecord.Body().AsString())
			tc.attributes["aws.lambda.telemetry.type"] = tc.eventType
			require.Equal(t, tc.attributes, logRecord.Attributes().AsRaw())
		})
	}
}

func TestSemconvFieldsWithoutType(t *testing.T) {
	setGates(t, true, false)
	require.Empty(t, unmarshalEvent(t, `{"msg":"hello"}`).Attributes().AsRaw())
}

func TestSemconvFieldsFeatureGates(t *testing.T) {
	const report = `{"time":"2022-10-12T00:03:50.000Z","type":"platform.report","record":{"requestId":"id","status":"success"}}`

	testCases := []struct {
		attributes map[string]any
		desc       string
		eventName  string
		emit       bool
		skip       bool
	}{
		{
			desc:       "disabled",
			eventName:  "faas.invocation.update",
			attributes: map[string]any{"faas.invocation_id": "id", "type": "platform.report"},
		},
		{
			desc:      "emit",
			emit:      true,
			eventName: "faas.invocation.summary",
			attributes: map[string]any{
				"aws.lambda.status":         "success",
				"aws.lambda.telemetry.type": "platform.report",
				"faas.invocation_id":        "id",
				"type":                      "platform.report",
			},
		},
		{
			desc:      "emit and skip",
			emit:      true,
			skip:      true,
			eventName: "faas.invocation.summary",
			attributes: map[string]any{
				"aws.lambda.status":         "success",
				"aws.lambda.telemetry.type": "platform.report",
				"faas.invocation_id":        "id",
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.desc, func(t *testing.T) {
			setGates(t, tc.emit, tc.skip)
			logRecord := unmarshalEvent(t, report)
			require.Equal(t, tc.eventName, logRecord.EventName())
			require.Equal(t, tc.attributes, logRecord.Attributes().AsRaw())
		})
	}
}

func TestSkipNonSemconvFieldsRequiresEmit(t *testing.T) {
	setGates(t, false, true)
	_, err := NewFactory().Create(t.Context(), extensiontest.NewNopSettings(metadata.Type), createDefaultConfig())
	require.ErrorIs(t, err, errSkipRequiresEmit)
}

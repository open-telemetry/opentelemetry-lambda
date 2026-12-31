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

func unmarshalEvent(t *testing.T, event string) plog.ResourceLogs {
	t.Helper()
	return unmarshalEventWith(t, newTestExtension(t, &Config{}), event)
}

func unmarshalEventWith(t *testing.T, e *encodingExtension, event string) plog.ResourceLogs {
	t.Helper()
	logs, err := e.UnmarshalLogs([]byte("[" + event + "]"))
	require.NoError(t, err)
	require.Equal(t, 1, logs.LogRecordCount())
	return logs.ResourceLogs().At(0)
}

func firstLogRecord(resourceLogs plog.ResourceLogs) plog.LogRecord {
	return resourceLogs.ScopeLogs().At(0).LogRecords().At(0)
}

func TestSemconvFields(t *testing.T) {
	setGates(t, true, true)

	testCases := []struct {
		attributes         map[string]any
		resourceAttributes map[string]any
		scopeAttributes    map[string]any
		eventType          string
		record             string
		body               string
	}{
		{
			eventType: "platform.initStart",
			record: `{"initializationType":"on-demand","phase":"init","runtimeVersion":"nodejs-14.v3","runtimeVersionArn":"arn",
				"functionName":"myFunction","functionVersion":"$LATEST","instanceId":"82561ce0","instanceMaxMemory":268435456}`,
			body: "INIT_START Runtime Version: nodejs-14.v3 Runtime Version ARN: arn",
			attributes: map[string]any{
				"aws.lambda.initialization.phase": "init",
				"faas.invocation.stage.name":      "init",
			},
			resourceAttributes: map[string]any{
				"aws.lambda.initialization.type": "on-demand",
				"aws.lambda.runtime.version":     "nodejs-14.v3",
			},
		},
		{
			eventType: "platform.initRuntimeDone",
			record: `{"initializationType":"on-demand","phase":"init","status":"error","errorType":"Runtime.ExitError",
				"spans":[{"name":"someTimeSpan","start":"2022-06-02T12:02:33.913Z","durationMs":70.5}]}`,
			body: "INIT_RUNTIME_DONE Status: error",
			attributes: map[string]any{
				"aws.lambda.initialization.phase": "init",
				"error.type":                      "Runtime.ExitError",
				"faas.invocation.stage.name":      "init",
				"faas.invocation.stage.result":    "error",
			},
			resourceAttributes: map[string]any{"aws.lambda.initialization.type": "on-demand"},
		},
		{
			eventType: "platform.initReport",
			record:    `{"initializationType":"on-demand","phase":"init","status":"success","metrics":{"durationMs":125.5}}`,
			body:      "INIT_REPORT Initialization Type: on-demand Phase: init Status: success Duration: 125.50 ms",
			attributes: map[string]any{
				"aws.lambda.initialization.phase": "init",
				"faas.invocation.stage.duration":  0.1255,
				"faas.invocation.stage.name":      "init",
				"faas.invocation.stage.result":    "success",
			},
			resourceAttributes: map[string]any{"aws.lambda.initialization.type": "on-demand"},
		},
		{
			eventType: "platform.start",
			record: `{"requestId":"6d68ca91","version":"$LATEST",
				"tracing":{"spanId":"54565fb41ac79632","type":"X-Amzn-Trace-Id","value":"Root=1-62e900b2-710d76f009d6e7785905449a"}}`,
			body: "START RequestId: 6d68ca91 Version: $LATEST",
			attributes: map[string]any{
				"faas.invocation.id":         "6d68ca91",
				"faas.invocation.stage.name": "execution",
				"faas.invocation_id":         "6d68ca91",
			},
		},
		{
			eventType: "platform.runtimeDone",
			record:    `{"requestId":"6d68ca91","status":"success","metrics":{"durationMs":140.0,"producedBytes":16}}`,
			body:      "END RequestId: 6d68ca91",
			attributes: map[string]any{
				"faas.invocation.id":              "6d68ca91",
				"faas.invocation.network.io.data": int64(16),
				"faas.invocation.stage.duration":  0.14,
				"faas.invocation.stage.name":      "execution",
				"faas.invocation.stage.result":    "success",
				"faas.invocation_id":              "6d68ca91",
			},
		},
		{
			eventType: "platform.report",
			record: `{"requestId":"6d68ca91","status":"timeout","metrics":{"billedDurationMs":694,"durationMs":693.92,
				"initDurationMs":397.5,"maxMemoryUsedMB":84,"memorySizeMB":128,"restoreDurationMs":250}}`,
			body: "REPORT RequestId: 6d68ca91 Duration: 693.92 ms Billed Duration: 694 ms Memory Size: 128 MB" +
				" Max Memory Used: 84 MB Init Duration: 397.50 ms Status: timeout",
			attributes: map[string]any{
				"faas.invocation.billed_duration":  0.694,
				"faas.invocation.duration":         0.69392,
				"faas.invocation.id":               "6d68ca91",
				"faas.invocation.memory.limit":     int64(134217728),
				"faas.invocation.memory.max_usage": int64(88080384),
				"faas.invocation.stage.name":       "execution",
				"faas.invocation.stage.result":     "timeout",
				"faas.invocation_id":               "6d68ca91",
			},
		},
		{
			eventType:          "platform.restoreStart",
			record:             `{"runtimeVersion":"nodejs-14.v3","runtimeVersionArn":"arn"}`,
			body:               "RESTORE_START Runtime Version: nodejs-14.v3 Runtime Version ARN: arn",
			attributes:         map[string]any{"faas.invocation.stage.name": "restore"},
			resourceAttributes: map[string]any{"aws.lambda.runtime.version": "nodejs-14.v3"},
		},
		{
			eventType: "platform.restoreRuntimeDone",
			record:    `{"status":"success"}`,
			body:      "RESTORE_RUNTIME_DONE Status: success",
			attributes: map[string]any{
				"faas.invocation.stage.name":   "restore",
				"faas.invocation.stage.result": "success",
			},
		},
		{
			eventType: "platform.restoreReport",
			record:    `{"status":"success","metrics":{"durationMs":15.5}}`,
			body:      "RESTORE_REPORT Status: success Duration: 15.50 ms",
			attributes: map[string]any{
				"faas.invocation.stage.duration": 0.0155,
				"faas.invocation.stage.name":     "restore",
				"faas.invocation.stage.result":   "success",
			},
		},
		{
			eventType:       "platform.extension",
			record:          `{"name":"my-extension","state":"Ready","events":["INVOKE","SHUTDOWN"]}`,
			body:            "EXTENSION Name: my-extension State: Ready Events: [INVOKE SHUTDOWN]",
			attributes:      map[string]any{"aws.lambda.extension.state": "Ready"},
			scopeAttributes: map[string]any{"aws.lambda.extension.name": "my-extension"},
		},
		{
			eventType:       "platform.telemetrySubscription",
			record:          `{"name":"my-extension","state":"Subscribed","types":["platform","function"]}`,
			body:            "TELEMETRY: my-extension Subscribed Types: [platform function]",
			attributes:      map[string]any{"aws.lambda.extension.state": "Subscribed"},
			scopeAttributes: map[string]any{"aws.lambda.extension.name": "my-extension"},
		},
		{
			eventType: "platform.logsDropped",
			record:    `{"droppedBytes":12345,"droppedRecords":123,"reason":"slow consumer"}`,
			body:      "LOGS_DROPPED DroppedRecords: 123 DroppedBytes: 12345 Reason: slow consumer",
			attributes: map[string]any{
				"aws.lambda.logs.bytes":       int64(12345),
				"aws.lambda.logs.drop_reason": "slow consumer",
				"aws.lambda.logs.records":     int64(123),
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
			resourceLogs := unmarshalEvent(t, `{"time":"2022-10-12T00:03:50.000Z","type":"`+tc.eventType+`","record":`+tc.record+`}`)
			scopeLogs := resourceLogs.ScopeLogs().At(resourceLogs.ScopeLogs().Len() - 1)
			logRecord := scopeLogs.LogRecords().At(0)
			require.Equal(t, tc.body, logRecord.Body().AsString())
			require.Equal(t, tc.attributes, logRecord.Attributes().AsRaw())
			if tc.resourceAttributes == nil {
				tc.resourceAttributes = map[string]any{}
			}
			require.Equal(t, tc.resourceAttributes, resourceLogs.Resource().Attributes().AsRaw())
			if tc.scopeAttributes == nil {
				tc.scopeAttributes = map[string]any{}
			}
			require.Equal(t, tc.scopeAttributes, scopeLogs.Scope().Attributes().AsRaw())
		})
	}
}

func TestResourceAttributesAreKept(t *testing.T) {
	setGates(t, true, false)
	e := newTestExtension(t, &Config{})
	unmarshalEventWith(t, e, `{"time":"2022-10-12T00:03:50.000Z","type":"platform.initStart","record":{"initializationType":"on-demand","runtimeVersion":"nodejs-14.v3"}}`)
	resourceLogs := unmarshalEventWith(t, e, `{"time":"2022-10-12T00:03:51.000Z","type":"function","record":"hello"}`)
	require.Equal(t, map[string]any{
		"aws.lambda.initialization.type": "on-demand",
		"aws.lambda.runtime.version":     "nodejs-14.v3",
	}, resourceLogs.Resource().Attributes().AsRaw())
}

func TestSemconvFieldsWithoutType(t *testing.T) {
	setGates(t, true, false)
	require.Empty(t, firstLogRecord(unmarshalEvent(t, `{"msg":"hello"}`)).Attributes().AsRaw())
}

func TestSemconvFieldsFeatureGates(t *testing.T) {
	const report = `{"time":"2022-10-12T00:03:50.000Z","type":"platform.report","record":{"requestId":"id","status":"success"}}`

	testCases := []struct {
		attributes map[string]any
		desc       string
		emit       bool
		skip       bool
	}{
		{
			desc:       "disabled",
			attributes: map[string]any{"faas.invocation_id": "id", "type": "platform.report"},
		},
		{
			desc: "emit",
			emit: true,
			attributes: map[string]any{
				"faas.invocation.id":           "id",
				"faas.invocation.stage.name":   "execution",
				"faas.invocation.stage.result": "success",
				"faas.invocation_id":           "id",
				"type":                         "platform.report",
			},
		},
		{
			desc: "emit and skip",
			emit: true,
			skip: true,
			attributes: map[string]any{
				"faas.invocation.id":           "id",
				"faas.invocation.stage.name":   "execution",
				"faas.invocation.stage.result": "success",
				"faas.invocation_id":           "id",
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.desc, func(t *testing.T) {
			setGates(t, tc.emit, tc.skip)
			logRecord := firstLogRecord(unmarshalEvent(t, report))
			require.Equal(t, tc.attributes, logRecord.Attributes().AsRaw())
		})
	}
}

func TestSkipNonSemconvFieldsRequiresEmit(t *testing.T) {
	setGates(t, false, true)
	_, err := NewFactory().Create(t.Context(), extensiontest.NewNopSettings(metadata.Type), createDefaultConfig())
	require.ErrorIs(t, err, errSkipRequiresEmit)
}

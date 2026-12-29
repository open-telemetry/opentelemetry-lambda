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
	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.opentelemetry.io/collector/pdata/plog"
	semconv "go.opentelemetry.io/otel/semconv/v1.40.0"
)

const (
	attributeExtensionName           = "aws.lambda.extension.name"
	attributeExtensionState          = "aws.lambda.extension.state"
	attributeInitializationPhase     = "aws.lambda.initialization.phase"
	attributeInitializationType      = "aws.lambda.initialization.type"
	attributeLogsBytes               = "aws.lambda.logs.bytes"
	attributeLogsDropReason          = "aws.lambda.logs.drop_reason"
	attributeLogsRecords             = "aws.lambda.logs.records"
	attributeRuntimeVersion          = "aws.lambda.runtime.version"
	attributeInvocationBilled        = "faas.invocation.billed_duration"
	attributeInvocationDuration      = "faas.invocation.duration"
	attributeInvocationID            = "faas.invocation.id"
	attributeInvocationMaxMemoryUsed = "faas.invocation.memory.max_usage"
	attributeInvocationMemoryLimit   = "faas.invocation.memory.limit"
	attributeInvocationNetworkIOData = "faas.invocation.network.io.data"
	attributeStageDuration           = "faas.invocation.stage.duration"
	attributeStageName               = "faas.invocation.stage.name"
	attributeStageResult             = "faas.invocation.stage.result"

	bytesPerMB            = 1024 * 1024
	millisecondsPerSecond = 1000
)

func putResourceAttributes(attributes pcommon.Map, record map[string]any) {
	putString(attributes, attributeInitializationType, record["initializationType"])
	putString(attributes, attributeRuntimeVersion, record["runtimeVersion"])
}

func extensionScopeLogs(resourceLogs plog.ResourceLogs, name string) plog.ScopeLogs {
	for _, scopeLogs := range resourceLogs.ScopeLogs().All() {
		if v, ok := scopeLogs.Scope().Attributes().Get(attributeExtensionName); ok && v.Str() == name {
			return scopeLogs
		}
	}
	scopeLogs := resourceLogs.ScopeLogs().AppendEmpty()
	scopeLogs.Scope().Attributes().PutStr(attributeExtensionName, name)
	return scopeLogs
}

func putPlatformAttributes(attributes pcommon.Map, eventType string, record map[string]any) {
	switch eventType {
	case platformExtension, platformTelemetrySubscription:
		putString(attributes, attributeExtensionState, record["state"])
		return
	case platformLogsDropped:
		putInt(attributes, attributeLogsBytes, record["droppedBytes"], 1)
		putInt(attributes, attributeLogsRecords, record["droppedRecords"], 1)
		putString(attributes, attributeLogsDropReason, record["reason"])
		return
	}

	putString(attributes, string(semconv.ErrorTypeKey), record["errorType"])
	putString(attributes, attributeInitializationPhase, record["phase"])
	putString(attributes, attributeStageName, stageName(eventType))
	putString(attributes, attributeStageResult, record["status"])

	metrics, _ := record["metrics"].(map[string]any)
	if eventType == platformReport {
		putSeconds(attributes, attributeInvocationBilled, metrics["billedDurationMs"])
		putSeconds(attributes, attributeInvocationDuration, metrics["durationMs"])
		putInt(attributes, attributeInvocationMaxMemoryUsed, metrics["maxMemoryUsedMB"], bytesPerMB)
		putInt(attributes, attributeInvocationMemoryLimit, metrics["memorySizeMB"], bytesPerMB)
		return
	}
	putSeconds(attributes, attributeStageDuration, metrics["durationMs"])
	putInt(attributes, attributeInvocationNetworkIOData, metrics["producedBytes"], 1)
}

func stageName(eventType string) string {
	switch eventType {
	case platformInitStart, platformInitRuntimeDone, platformInitReport:
		return "init"
	case platformRestoreStart, platformRestoreRuntimeDone, platformRestoreReport:
		return "restore"
	case platformStart, platformRuntimeDone, platformReport:
		return "execution"
	default:
		return ""
	}
}

func putString(attributes pcommon.Map, key string, value any) {
	if s, _ := value.(string); s != "" {
		attributes.PutStr(key, s)
	}
}

func putInt(attributes pcommon.Map, key string, value any, factor float64) {
	if v, ok := value.(float64); ok {
		attributes.PutInt(key, int64(v*factor))
	}
}

func putSeconds(attributes pcommon.Map, key string, milliseconds any) {
	if v, ok := milliseconds.(float64); ok {
		attributes.PutDouble(key, v/millisecondsPerSecond)
	}
}

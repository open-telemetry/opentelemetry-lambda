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
	semconv "go.opentelemetry.io/otel/semconv/v1.40.0"
)

const (
	eventInvocationSummary = "faas.invocation.summary"
	eventInvocationUpdate  = "faas.invocation.update"

	attributeExtensionEvents         = "aws.lambda.extension.events"
	attributeExtensionName           = "aws.lambda.extension.name"
	attributeExtensionState          = "aws.lambda.extension.state"
	attributeInitializationPhase     = "aws.lambda.initialization.phase"
	attributeInitializationType      = "aws.lambda.initialization.type"
	attributeLogsDroppedBytes        = "aws.lambda.logs_dropped.bytes"
	attributeLogsDroppedReason       = "aws.lambda.logs_dropped.reason"
	attributeLogsDroppedRecords      = "aws.lambda.logs_dropped.records"
	attributeProducedBytes           = "aws.lambda.produced_bytes"
	attributeRestoreDuration         = "aws.lambda.restore.duration"
	attributeRuntimeARN              = "aws.lambda.runtime.arn"
	attributeRuntimeVersion          = "aws.lambda.runtime.version"
	attributeSpans                   = "aws.lambda.spans"
	attributeStatus                  = "aws.lambda.status"
	attributeSubscriptionTypes       = "aws.lambda.telemetry.subscription_types"
	attributeTelemetryType           = "aws.lambda.telemetry.type"
	attributeTracingSpanID           = "aws.lambda.tracing.span_id"
	attributeTracingType             = "aws.lambda.tracing.type"
	attributeTracingValue            = "aws.lambda.tracing.value"
	attributeInitDuration            = "faas.init.duration"
	attributeInvocationBilled        = "faas.invocation.billed_duration"
	attributeInvocationDuration      = "faas.invocation.duration"
	attributeInvocationMaxMemoryUsed = "faas.invocation.memory.max_usage"

	bytesPerMB            = 1024 * 1024
	millisecondsPerSecond = 1000
)

func putPlatformAttributes(attributes pcommon.Map, eventType string, record map[string]any) {
	putString(attributes, string(semconv.ErrorTypeKey), record["errorType"])
	putString(attributes, attributeStatus, record["status"])
	putString(attributes, attributeInitializationPhase, record["phase"])
	putString(attributes, attributeInitializationType, record["initializationType"])
	putString(attributes, attributeRuntimeARN, record["runtimeVersionArn"])
	putString(attributes, attributeRuntimeVersion, record["runtimeVersion"])
	putInt(attributes, string(semconv.FaaSMaxMemoryKey), record["instanceMaxMemory"], 1)
	putSpans(attributes, record["spans"])

	tracing, _ := record["tracing"].(map[string]any)
	putString(attributes, attributeTracingSpanID, tracing["spanId"])
	putString(attributes, attributeTracingType, tracing["type"])
	putString(attributes, attributeTracingValue, tracing["value"])

	metrics, _ := record["metrics"].(map[string]any)
	putSeconds(attributes, attributeInvocationBilled, metrics["billedDurationMs"])
	putSeconds(attributes, attributeInitDuration, metrics["initDurationMs"])
	putSeconds(attributes, attributeRestoreDuration, metrics["restoreDurationMs"])
	putInt(attributes, attributeInvocationMaxMemoryUsed, metrics["maxMemoryUsedMB"], bytesPerMB)
	putInt(attributes, string(semconv.FaaSMaxMemoryKey), metrics["memorySizeMB"], bytesPerMB)
	putInt(attributes, attributeProducedBytes, metrics["producedBytes"], 1)

	switch eventType {
	case platformInitReport:
		putSeconds(attributes, attributeInitDuration, metrics["durationMs"])
	case platformRestoreReport:
		putSeconds(attributes, attributeRestoreDuration, metrics["durationMs"])
	case platformReport, platformRuntimeDone:
		putSeconds(attributes, attributeInvocationDuration, metrics["durationMs"])
	case platformExtension:
		putString(attributes, attributeExtensionName, record["name"])
		putString(attributes, attributeExtensionState, record["state"])
		putStrings(attributes, attributeExtensionEvents, record["events"])
	case platformTelemetrySubscription:
		putString(attributes, attributeExtensionName, record["name"])
		putString(attributes, attributeExtensionState, record["state"])
		putStrings(attributes, attributeSubscriptionTypes, record["types"])
	case platformLogsDropped:
		putInt(attributes, attributeLogsDroppedBytes, record["droppedBytes"], 1)
		putInt(attributes, attributeLogsDroppedRecords, record["droppedRecords"], 1)
		putString(attributes, attributeLogsDroppedReason, record["reason"])
	}
}

func putString(attributes pcommon.Map, key string, value any) {
	if s, _ := value.(string); s != "" {
		attributes.PutStr(key, s)
	}
}

func putStrings(attributes pcommon.Map, key string, value any) {
	values, ok := value.([]any)
	if !ok {
		return
	}
	slice := attributes.PutEmptySlice(key)
	for _, v := range values {
		if s, ok := v.(string); ok {
			slice.AppendEmpty().SetStr(s)
		}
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

func putSpans(attributes pcommon.Map, value any) {
	spans, ok := value.([]any)
	if !ok {
		return
	}
	slice := attributes.PutEmptySlice(attributeSpans)
	for _, v := range spans {
		if span, ok := v.(map[string]any); ok {
			entry := slice.AppendEmpty().SetEmptyMap()
			putString(entry, "name", span["name"])
			putString(entry, "start_time", span["start"])
			putSeconds(entry, "duration", span["durationMs"])
		}
	}
}

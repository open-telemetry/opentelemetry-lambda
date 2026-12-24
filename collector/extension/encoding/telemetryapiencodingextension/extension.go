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
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/open-telemetry/opentelemetry-collector-contrib/extension/encoding"
	"go.opentelemetry.io/collector/component"
	"go.opentelemetry.io/collector/extension"
	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.opentelemetry.io/collector/pdata/plog"
	semconv "go.opentelemetry.io/otel/semconv/v1.40.0"
	"go.uber.org/zap"

	"github.com/open-telemetry/opentelemetry-lambda/collector/extension/awslambdaextension/telemetryapi"
)

const (
	initTypeEnvVar                 = "AWS_LAMBDA_INITIALIZATION_TYPE"
	lambdaManagedInstancesInitType = "lambda-managed-instances"
	// scopeName is the scope the Telemetry API receiver has always used for these logs.
	scopeName              = "github.com/open-telemetry/opentelemetry-lambda/collector/receiver/telemetryapi"
	telemetrySuccessStatus = "success"

	platformReportLogFmt                = "REPORT RequestId: %s"
	platformStartLogFmt                 = "START RequestId: %s Version: %s"
	platformRuntimeDoneLogFmt           = "END RequestId: %s Version: %s"
	platformInitStartLogFmt             = "INIT_START Runtime Version: %s Runtime Version ARN: %s"
	platformInitRuntimeDoneLogFmt       = "INIT_RUNTIME_DONE Status: %s"
	platformInitReportLogFmt            = "INIT_REPORT Initialization Type: %s Phase: %s Status: %s Duration: %.2f ms"
	platformRestoreStartLogFmt          = "RESTORE_START Runtime Version: %s Runtime Version ARN: %s"
	platformRestoreRuntimeDoneLogFmt    = "RESTORE_RUNTIME_DONE Status: %s"
	platformRestoreReportLogFmt         = "RESTORE_REPORT Status: %s Duration: %.2f ms"
	platformTelemetrySubscriptionLogFmt = "TELEMETRY: %s Subscribed Types: %v"
	platformExtensionLogFmt             = "EXTENSION Name: %s State: %s Events: %v"
	platformLogsDroppedLogFmt           = "LOGS_DROPPED DroppedRecords: %.0f DroppedBytes: %.0f Reason: %s"
)

var _ encoding.LogsUnmarshalerExtension = (*encodingExtension)(nil)

type encodingExtension struct {
	logger                  *zap.Logger
	currentFaasInvocationID string
	faasFunctionVersion     string
	mu                      sync.Mutex
	lambdaManagedInstances  bool
	logReport               bool
}

func newExtension(cfg *Config, settings extension.Settings) *encodingExtension {
	return &encodingExtension{
		logger:                 settings.Logger,
		lambdaManagedInstances: os.Getenv(initTypeEnvVar) == lambdaManagedInstancesInitType,
		logReport:              cfg.LogReport,
	}
}

func (*encodingExtension) Start(context.Context, component.Host) error {
	return nil
}

func (*encodingExtension) Shutdown(context.Context) error {
	return nil
}

func (e *encodingExtension) UnmarshalLogs(buf []byte) (plog.Logs, error) {
	var slice []event
	if err := json.Unmarshal(buf, &slice); err != nil {
		return plog.Logs{}, fmt.Errorf("failed to unmarshal Telemetry API events: %w", err)
	}

	e.mu.Lock()
	defer e.mu.Unlock()
	return e.createLogs(slice)
}

func (*encodingExtension) getRecordRequestID(record map[string]any) string {
	if record != nil {
		if requestID, ok := record["requestId"].(string); ok {
			return requestID
		}
	}
	return ""
}

func (e *encodingExtension) getCurrentRequestID() string {
	if !e.lambdaManagedInstances {
		return e.currentFaasInvocationID
	}
	return ""
}

func (e *encodingExtension) updateCurrentRequestID(requestID string) {
	if !e.lambdaManagedInstances {
		e.currentFaasInvocationID = requestID
	}
}

func (e *encodingExtension) createLogs(slice []event) (plog.Logs, error) {
	log := plog.NewLogs()
	resourceLog := log.ResourceLogs().AppendEmpty()
	scopeLog := resourceLog.ScopeLogs().AppendEmpty()
	scopeLog.Scope().SetName(scopeName)
	for _, el := range slice {
		if !e.logReport && el.Type == string(telemetryapi.PlatformReport) {
			continue
		}
		e.logger.Debug(fmt.Sprintf("Event: %s", el.Type), zap.Any("event", el))
		logRecord := scopeLog.LogRecords().AppendEmpty()
		logRecord.SetEventName("faas.invocation.update")
		logRecord.Attributes().PutStr("type", el.Type)
		if t, err := time.Parse(time.RFC3339, el.Time); err == nil {
			logRecord.SetTimestamp(pcommon.NewTimestampFromTime(t))
			logRecord.SetObservedTimestamp(pcommon.NewTimestampFromTime(time.Now()))
		} else {
			return plog.Logs{}, fmt.Errorf("error parsing time: %w", err)
		}
		if record, ok := el.Record.(map[string]any); ok {
			requestID := e.getRecordRequestID(record)

			// If this is the first event in the invocation with a request id (i.e. the "platform.start" event),
			// set the current invocation id to this request id.
			if requestID != "" && el.Type == string(telemetryapi.PlatformStart) {
				e.updateCurrentRequestID(requestID)
			}

			if requestID == "" {
				requestID = e.getCurrentRequestID()
			}

			if requestID != "" {
				logRecord.Attributes().PutStr(string(semconv.FaaSInvocationIDKey), requestID)

				// If this is the first event in the invocation with a request id (i.e. the "platform.start" event),
				// set the current invocation id to this request id.
				if el.Type == string(telemetryapi.PlatformStart) {
					e.currentFaasInvocationID = requestID
				}
			}

			// in JSON format https://docs.aws.amazon.com/lambda/latest/dg/telemetry-schema-reference.html#telemetry-api-function
			if timestamp, ok := record["timestamp"].(string); ok {
				t, err := time.Parse(time.RFC3339, timestamp)
				if err != nil {
					return plog.Logs{}, fmt.Errorf("error parsing time: %w", err)
				}
				logRecord.SetTimestamp(pcommon.NewTimestampFromTime(t))
			}
			if level, ok := record["level"].(string); ok {
				logRecord.SetSeverityNumber(severityTextToNumber(strings.ToUpper(level)))
				logRecord.SetSeverityText(logRecord.SeverityNumber().String())
			}

			if strings.HasPrefix(el.Type, string(telemetryapi.Platform)) {
				if el.Type == string(telemetryapi.PlatformInitStart) {
					functionVersion, _ := record["functionVersion"].(string)
					if functionVersion != "" {
						e.faasFunctionVersion = functionVersion
					}
				} else if el.Type == string(telemetryapi.PlatformStart) {
					if version, _ := record["version"].(string); version != "" {
						e.faasFunctionVersion = version
					}
				}

				message := createPlatformMessage(requestID, e.faasFunctionVersion, el.Type, record)
				if message != "" {
					logRecord.Body().SetStr(message)
				}
			} else if line, ok := record["message"].(string); ok {
				logRecord.Body().SetStr(line)

				for key, value := range record {
					switch key {
					case "level", "message", "requestId", "timestamp", "type":
						continue
					default:
						attr, _ := logRecord.Attributes().GetOrPutEmpty(key)
						if err := attr.FromRaw(value); err != nil {
							logRecord.Attributes().Remove(key)
							e.logger.Warn("Failed while converting field to attribute", zap.String("key", key), zap.Error(err))
							continue
						}
					}
				}
			}
		} else {
			if requestID := e.getCurrentRequestID(); requestID != "" {
				logRecord.Attributes().PutStr(string(semconv.FaaSInvocationIDKey), requestID)
			}

			// in plain text https://docs.aws.amazon.com/lambda/latest/dg/telemetry-schema-reference.html#telemetry-api-function
			if line, ok := el.Record.(string); ok {
				logRecord.Body().SetStr(line)
			}
		}
		if el.Type == string(telemetryapi.PlatformRuntimeDone) {
			e.updateCurrentRequestID("")
		}
	}
	return log, nil
}

func createPlatformMessage(requestID, functionVersion, eventType string, record map[string]any) string {
	switch eventType {
	case string(telemetryapi.PlatformStart):
		if requestID != "" && functionVersion != "" {
			return fmt.Sprintf(platformStartLogFmt, requestID, functionVersion)
		}
	case string(telemetryapi.PlatformRuntimeDone):
		if requestID != "" && functionVersion != "" {
			return fmt.Sprintf(platformRuntimeDoneLogFmt, requestID, functionVersion)
		}
	case string(telemetryapi.PlatformReport):
		return createPlatformReportMessage(requestID, record)
	case string(telemetryapi.PlatformInitStart):
		runtimeVersion, _ := record["runtimeVersion"].(string)
		runtimeVersionArn, _ := record["runtimeVersionArn"].(string)
		if runtimeVersion != "" || runtimeVersionArn != "" {
			return fmt.Sprintf(platformInitStartLogFmt, runtimeVersion, runtimeVersionArn)
		}
	case string(telemetryapi.PlatformInitRuntimeDone):
		status, _ := record["status"].(string)
		if status != "" {
			return fmt.Sprintf(platformInitRuntimeDoneLogFmt, status)
		}
	case string(telemetryapi.PlatformInitReport):
		initType, _ := record["initializationType"].(string)
		phase, _ := record["phase"].(string)
		status, _ := record["status"].(string)
		var durationMs float64
		durationOk := false
		if metrics, ok := record["metrics"].(map[string]any); ok {
			durationMs, durationOk = metrics["durationMs"].(float64)
		}
		if initType != "" || phase != "" || status != "" || durationOk {
			return fmt.Sprintf(platformInitReportLogFmt, initType, phase, status, durationMs)
		}
	case string(telemetryapi.PlatformRestoreStart):
		runtimeVersion, _ := record["runtimeVersion"].(string)
		runtimeVersionArn, _ := record["runtimeVersionArn"].(string)
		if runtimeVersion != "" || runtimeVersionArn != "" {
			return fmt.Sprintf(platformRestoreStartLogFmt, runtimeVersion, runtimeVersionArn)
		}
	case string(telemetryapi.PlatformRestoreRuntimeDone):
		status, _ := record["status"].(string)
		if status != "" {
			return fmt.Sprintf(platformRestoreRuntimeDoneLogFmt, status)
		}
	case string(telemetryapi.PlatformRestoreReport):
		status, _ := record["status"].(string)
		var durationMs float64
		durationOk := false
		if metrics, ok := record["metrics"].(map[string]any); ok {
			durationMs, durationOk = metrics["durationMs"].(float64)
		}
		if status != "" && durationOk {
			return fmt.Sprintf(platformRestoreReportLogFmt, status, durationMs)
		}
	case string(telemetryapi.PlatformTelemetrySubscription):
		name, _ := record["name"].(string)
		types, _ := record["types"].([]any)
		if name != "" {
			return fmt.Sprintf(platformTelemetrySubscriptionLogFmt, name, types)
		}
	case string(telemetryapi.PlatformExtension):
		name, _ := record["name"].(string)
		state, _ := record["state"].(string)
		events, _ := record["events"].([]any)
		if name != "" {
			return fmt.Sprintf(platformExtensionLogFmt, name, state, events)
		}
	case string(telemetryapi.PlatformLogsDropped):
		droppedRecords, ok := record["droppedRecords"].(float64)
		if !ok {
			return ""
		}
		droppedBytes, ok := record["droppedBytes"].(float64)
		if !ok {
			return ""
		}
		reason, _ := record["reason"].(string)
		if reason != "" {
			return fmt.Sprintf(platformLogsDroppedLogFmt, droppedRecords, droppedBytes, reason)
		}
	}
	return ""
}

func createPlatformReportMessage(requestID string, record map[string]any) string {
	if requestID == "" {
		return ""
	}

	message := fmt.Sprintf(platformReportLogFmt, requestID)
	metrics, ok := record["metrics"].(map[string]any)
	if !ok {
		return message
	}

	if durationMs, ok := metrics["durationMs"].(float64); ok {
		message += fmt.Sprintf(" Duration: %.2f ms", durationMs)
	}

	if billedDurationMs, ok := metrics["billedDurationMs"].(float64); ok {
		message += fmt.Sprintf(" Billed Duration: %.0f ms", billedDurationMs)
	}

	if memorySizeMB, ok := metrics["memorySizeMB"].(float64); ok {
		message += fmt.Sprintf(" Memory Size: %.0f MB", memorySizeMB)
	}

	if maxMemoryUsedMB, ok := metrics["maxMemoryUsedMB"].(float64); ok {
		message += fmt.Sprintf(" Max Memory Used: %.0f MB", maxMemoryUsedMB)
	}

	if initDurationMs, ok := metrics["initDurationMs"].(float64); ok {
		message += fmt.Sprintf(" Init Duration: %.2f ms", initDurationMs)
	}

	// checking status
	reportStatus := telemetrySuccessStatus
	if status, ok := record["status"].(string); ok {
		reportStatus = status
	}

	// AWS does not log success status, let's conform to that
	if reportStatus != telemetrySuccessStatus {
		message += fmt.Sprintf(" Status: %s", reportStatus)
	}

	return message
}

func severityTextToNumber(severityText string) plog.SeverityNumber {
	mapping := map[string]plog.SeverityNumber{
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
	if ans, ok := mapping[strings.ToUpper(severityText)]; ok {
		return ans
	}
	return plog.SeverityNumberUnspecified
}

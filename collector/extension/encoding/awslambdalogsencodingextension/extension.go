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
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/open-telemetry/opentelemetry-collector-contrib/extension/encoding"
	"go.opentelemetry.io/collector/component"
	"go.opentelemetry.io/collector/extension"
	"go.opentelemetry.io/collector/extension/extensioncapabilities"
	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.opentelemetry.io/collector/pdata/plog"
	semconv "go.opentelemetry.io/otel/semconv/v1.40.0"
	"go.uber.org/multierr"
	"go.uber.org/zap"
)

const (
	telemetrySuccessStatus = "success"

	platformReportLogFmt                = "REPORT RequestId: %s"
	platformStartLogFmt                 = "START RequestId: %s"
	platformRuntimeDoneLogFmt           = "END RequestId: %s"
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

var (
	_ encoding.LogsUnmarshalerExtension = (*encodingExtension)(nil)
	_ extensioncapabilities.Dependent   = (*encodingExtension)(nil)
)

type encodingExtension struct {
	cfg                     *Config
	logger                  *zap.Logger
	fallbackJSONEncoder     plog.Unmarshaler
	currentFaasInvocationID string
	mu                      sync.Mutex
}

func newExtension(cfg *Config, settings extension.Settings) *encodingExtension {
	return &encodingExtension{
		cfg:    cfg,
		logger: settings.Logger,
	}
}

func (e *encodingExtension) Dependencies() []component.ID {
	if e.cfg.FallbackJSONEncoder == (component.ID{}) {
		return nil
	}
	return []component.ID{e.cfg.FallbackJSONEncoder}
}

func (e *encodingExtension) Start(_ context.Context, host component.Host) error {
	if e.cfg.FallbackJSONEncoder == (component.ID{}) {
		return nil
	}
	ext, ok := host.GetExtensions()[e.cfg.FallbackJSONEncoder]
	if !ok {
		return fmt.Errorf("unknown encoding extension %q", e.cfg.FallbackJSONEncoder)
	}
	e.fallbackJSONEncoder, ok = ext.(plog.Unmarshaler)
	if !ok {
		return fmt.Errorf("extension %q is not a logs unmarshaler", e.cfg.FallbackJSONEncoder)
	}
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
	if e.fallbackJSONEncoder != nil {
		var records []struct {
			Record json.RawMessage `json:"record"`
		}
		if err := json.Unmarshal(buf, &records); err != nil {
			return plog.Logs{}, fmt.Errorf("failed to unmarshal Telemetry API records: %w", err)
		}
		for i := range slice {
			slice[i].rawRecord = records[i].Record
		}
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
	if e.cfg.TrackInvocationID {
		return e.currentFaasInvocationID
	}
	return ""
}

func (e *encodingExtension) updateCurrentRequestID(requestID string) {
	if e.cfg.TrackInvocationID {
		e.currentFaasInvocationID = requestID
	}
}

func (e *encodingExtension) createLogs(slice []event) (plog.Logs, error) {
	log := plog.NewLogs()
	resourceLog := log.ResourceLogs().AppendEmpty()
	scopeLog := resourceLog.ScopeLogs().AppendEmpty()
	var errs error
	for _, el := range slice {
		e.logger.Debug(fmt.Sprintf("Event: %s", el.Type), zap.Any("event", el))
		logRecord := plog.NewLogRecord()
		logRecord.SetEventName("faas.invocation.update")
		logRecord.Attributes().PutStr("type", el.Type)
		if t, err := time.Parse(time.RFC3339, el.Time); err == nil {
			logRecord.SetTimestamp(pcommon.NewTimestampFromTime(t))
			logRecord.SetObservedTimestamp(pcommon.NewTimestampFromTime(time.Now()))
		} else {
			errs = multierr.Append(errs, fmt.Errorf("error parsing time: %w", err))
			continue
		}
		if record, ok := el.Record.(map[string]any); ok {
			useFallback := e.fallbackJSONEncoder != nil && !strings.HasPrefix(el.Type, platformPrefix) && !isAWSRecord(record)
			requestID := e.getRecordRequestID(record)

			// If this is the first event in the invocation with a request id (i.e. the "platform.start" event),
			// set the current invocation id to this request id.
			if requestID != "" && el.Type == platformStart {
				e.updateCurrentRequestID(requestID)
			}

			if requestID == "" {
				requestID = e.getCurrentRequestID()
			}

			if requestID != "" {
				logRecord.Attributes().PutStr(string(semconv.FaaSInvocationIDKey), requestID)
			}

			// in JSON format https://docs.aws.amazon.com/lambda/latest/dg/telemetry-schema-reference.html#telemetry-api-function
			if timestamp, ok := record["timestamp"].(string); ok {
				t, err := time.Parse(time.RFC3339, timestamp)
				if err == nil {
					logRecord.SetTimestamp(pcommon.NewTimestampFromTime(t))
				} else if !useFallback {
					errs = multierr.Append(errs, fmt.Errorf("error parsing time: %w", err))
					continue
				}
			}
			if level, ok := record["level"].(string); ok {
				logRecord.SetSeverityNumber(severityTextToNumber(strings.ToUpper(level)))
				logRecord.SetSeverityText(logRecord.SeverityNumber().String())
			}

			if useFallback {
				errs = multierr.Append(errs, e.decodeJSON(el.rawRecord, logRecord, scopeLog.LogRecords()))
				continue
			}

			if strings.HasPrefix(el.Type, platformPrefix) {
				message := createPlatformMessage(requestID, el.Type, record)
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
		logRecord.MoveTo(scopeLog.LogRecords().AppendEmpty())
		if el.Type == platformRuntimeDone {
			e.updateCurrentRequestID("")
		}
	}
	return log, errs
}

func isAWSRecord(record map[string]any) bool {
	if _, ok := record["message"].(string); !ok {
		return false
	}
	timestamp, ok := record["timestamp"].(string)
	if !ok {
		return true
	}
	_, err := time.Parse(time.RFC3339, timestamp)
	return err == nil
}

func (e *encodingExtension) decodeJSON(rawRecord []byte, eventRecord plog.LogRecord, dest plog.LogRecordSlice) error {
	logs, err := e.fallbackJSONEncoder.UnmarshalLogs(rawRecord)
	if err != nil {
		return fmt.Errorf("failed to decode JSON log with %q: %w", e.cfg.FallbackJSONEncoder, err)
	}
	for _, resourceLogs := range logs.ResourceLogs().All() {
		for _, scopeLogs := range resourceLogs.ScopeLogs().All() {
			for _, logRecord := range scopeLogs.LogRecords().All() {
				logRecord.SetEventName(eventRecord.EventName())
				if logRecord.Timestamp() == 0 {
					logRecord.SetTimestamp(eventRecord.Timestamp())
				}
				if logRecord.ObservedTimestamp() == 0 {
					logRecord.SetObservedTimestamp(eventRecord.ObservedTimestamp())
				}
				if logRecord.SeverityNumber() == plog.SeverityNumberUnspecified {
					logRecord.SetSeverityNumber(eventRecord.SeverityNumber())
					logRecord.SetSeverityText(eventRecord.SeverityText())
				}
				for key, value := range eventRecord.Attributes().All() {
					value.CopyTo(logRecord.Attributes().PutEmpty(key))
				}
				logRecord.MoveTo(dest.AppendEmpty())
			}
		}
	}
	return nil
}

func createPlatformMessage(requestID, eventType string, record map[string]any) string {
	switch eventType {
	case platformStart:
		if requestID != "" {
			message := fmt.Sprintf(platformStartLogFmt, requestID)
			if version, _ := record["version"].(string); version != "" {
				message += fmt.Sprintf(" Version: %s", version)
			}
			return message
		}
	case platformRuntimeDone:
		if requestID != "" {
			return fmt.Sprintf(platformRuntimeDoneLogFmt, requestID)
		}
	case platformReport:
		return createPlatformReportMessage(requestID, record)
	case platformInitStart:
		runtimeVersion, _ := record["runtimeVersion"].(string)
		runtimeVersionArn, _ := record["runtimeVersionArn"].(string)
		if runtimeVersion != "" || runtimeVersionArn != "" {
			return fmt.Sprintf(platformInitStartLogFmt, runtimeVersion, runtimeVersionArn)
		}
	case platformInitRuntimeDone:
		status, _ := record["status"].(string)
		if status != "" {
			return fmt.Sprintf(platformInitRuntimeDoneLogFmt, status)
		}
	case platformInitReport:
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
	case platformRestoreStart:
		runtimeVersion, _ := record["runtimeVersion"].(string)
		runtimeVersionArn, _ := record["runtimeVersionArn"].(string)
		if runtimeVersion != "" || runtimeVersionArn != "" {
			return fmt.Sprintf(platformRestoreStartLogFmt, runtimeVersion, runtimeVersionArn)
		}
	case platformRestoreRuntimeDone:
		status, _ := record["status"].(string)
		if status != "" {
			return fmt.Sprintf(platformRestoreRuntimeDoneLogFmt, status)
		}
	case platformRestoreReport:
		status, _ := record["status"].(string)
		var durationMs float64
		durationOk := false
		if metrics, ok := record["metrics"].(map[string]any); ok {
			durationMs, durationOk = metrics["durationMs"].(float64)
		}
		if status != "" && durationOk {
			return fmt.Sprintf(platformRestoreReportLogFmt, status, durationMs)
		}
	case platformTelemetrySubscription:
		name, _ := record["name"].(string)
		types, _ := record["types"].([]any)
		if name != "" {
			return fmt.Sprintf(platformTelemetrySubscriptionLogFmt, name, types)
		}
	case platformExtension:
		name, _ := record["name"].(string)
		state, _ := record["state"].(string)
		events, _ := record["events"].([]any)
		if name != "" {
			return fmt.Sprintf(platformExtensionLogFmt, name, state, events)
		}
	case platformLogsDropped:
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

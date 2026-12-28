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
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/open-telemetry/opentelemetry-collector-contrib/extension/encoding"
	"github.com/open-telemetry/opentelemetry-collector-contrib/extension/encoding/jsonlogencodingextension"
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

// textLogPattern matches "TIMESTAMP\tREQUEST_ID\tLEVEL\tMESSAGE", the text format of the Node.js and .NET runtimes.
// Outside an invocation, the runtimes write a placeholder or nothing as the request ID.
var textLogPattern = regexp.MustCompile(
	`(?s)^(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?Z)\t(?:([0-9a-fA-F]{8}(?:-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12})|-|undefined|)\t([A-Za-z]+)\t(.*)$`,
)

type encodingExtension struct {
	cfg                     *Config
	logger                  *zap.Logger
	fallbackJSONEncoder     plog.Unmarshaler
	fallbackTextEncoder     plog.Unmarshaler
	currentFaasInvocationID string
	mu                      sync.Mutex
}

func newExtension(ctx context.Context, cfg *Config, settings extension.Settings) (*encodingExtension, error) {
	e := &encodingExtension{
		cfg:    cfg,
		logger: settings.Logger,
	}
	if cfg.FallbackJSONEncoder != (component.ID{}) {
		return e, nil
	}

	factory := jsonlogencodingextension.NewFactory()
	ext, err := factory.Create(ctx, extension.Settings{
		ID:                component.NewID(factory.Type()),
		TelemetrySettings: settings.TelemetrySettings,
		BuildInfo:         settings.BuildInfo,
	}, &jsonlogencodingextension.Config{
		Mode: jsonlogencodingextension.JSONEncodingModeBody,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create the default JSON encoding extension: %w", err)
	}
	unmarshaler, ok := ext.(plog.Unmarshaler)
	if !ok {
		return nil, fmt.Errorf("extension %q is not a logs unmarshaler", factory.Type())
	}
	e.fallbackJSONEncoder = unmarshaler
	return e, nil
}

func (e *encodingExtension) Dependencies() []component.ID {
	var deps []component.ID
	if e.cfg.FallbackJSONEncoder != (component.ID{}) {
		deps = append(deps, e.cfg.FallbackJSONEncoder)
	}
	if e.cfg.FallbackTextEncoder != (component.ID{}) {
		deps = append(deps, e.cfg.FallbackTextEncoder)
	}
	return deps
}

func (e *encodingExtension) Start(_ context.Context, host component.Host) error {
	if e.cfg.FallbackJSONEncoder != (component.ID{}) {
		unmarshaler, err := lookupLogsUnmarshaler(host, e.cfg.FallbackJSONEncoder)
		if err != nil {
			return err
		}
		e.fallbackJSONEncoder = unmarshaler
	}
	if e.cfg.FallbackTextEncoder != (component.ID{}) {
		unmarshaler, err := lookupLogsUnmarshaler(host, e.cfg.FallbackTextEncoder)
		if err != nil {
			return err
		}
		e.fallbackTextEncoder = unmarshaler
	}
	return nil
}

func lookupLogsUnmarshaler(host component.Host, id component.ID) (plog.Unmarshaler, error) {
	ext, ok := host.GetExtensions()[id]
	if !ok {
		return nil, fmt.Errorf("unknown encoding extension %q", id)
	}
	unmarshaler, ok := ext.(plog.Unmarshaler)
	if !ok {
		return nil, fmt.Errorf("extension %q is not a logs unmarshaler", id)
	}
	return unmarshaler, nil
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
		var level, timestamp string
		var levelSet, timestampSet bool
		var extraTextLogs []plog.LogRecord
		logRecord := plog.NewLogRecord()
		logRecord.SetObservedTimestamp(pcommon.NewTimestampFromTime(time.Now()))
		if el.Type != "" {
			logRecord.Attributes().PutStr("type", el.Type)
		}
		if t, err := time.Parse(time.RFC3339, el.Time); err == nil {
			logRecord.SetTimestamp(pcommon.NewTimestampFromTime(t))
		} else if el.Type != "" {
			errs = multierr.Append(errs, fmt.Errorf("error parsing time: %w", err))
			continue
		}

		// in JSON record format https://docs.aws.amazon.com/lambda/latest/dg/telemetry-schema-reference.html#telemetry-api-function
		record, isRecord := el.Record.(map[string]any)
		if line, ok := el.Record.(string); ok && !strings.HasPrefix(el.Type, platformPrefix) {
			if textRecord, ok := parseTextLog(line); ok {
				// The body no longer has the original line, so keep it as an attribute.
				logRecord.Attributes().PutStr(string(semconv.LogRecordOriginalKey), line)
				el.Record, record, isRecord = textRecord, textRecord, true
			}
		}
		requestID := cmp.Or(e.getRecordRequestID(record), e.getCurrentRequestID())
		if isRecord && strings.HasPrefix(el.Type, platformPrefix) {
			eventName := "faas.invocation.update"
			switch el.Type {
			case platformInitReport, platformReport, platformRestoreReport:
				eventName = "faas.invocation.summary"
			}
			logRecord.SetEventName(eventName)

			// If this is the first event in the invocation with a request id (i.e. the "platform.start" event),
			// set the current invocation id to this request id.
			if requestID != "" && el.Type == platformStart {
				e.updateCurrentRequestID(requestID)
			}

			message := createPlatformMessage(requestID, el.Type, record)
			if message != "" {
				logRecord.Body().SetStr(message)
			}
		} else if jsonLog, ok := getJSONLog(el); ok {
			if isRecord {
				timestamp, timestampSet = record["timestamp"].(string)
				level, levelSet = record["level"].(string)
			}

			if err := e.decodeJSONLog(jsonLog, logRecord.Body()); err != nil {
				errs = multierr.Append(errs, err)
				continue
			}
		} else if line, ok := el.Record.(string); ok {
			// in plain text https://docs.aws.amazon.com/lambda/latest/dg/telemetry-schema-reference.html#telemetry-api-function
			if e.shouldFallbackTextLog(line) {
				extras, err := e.decodeFallbackTextLog(line, logRecord)
				if err != nil {
					errs = multierr.Append(errs, err)
					continue
				}
				extraTextLogs = extras
			} else {
				logRecord.Body().SetStr(line)
			}
		}

		if timestampSet {
			if t, err := time.Parse(time.RFC3339, timestamp); err == nil {
				logRecord.SetTimestamp(pcommon.NewTimestampFromTime(t))
			}
		}
		if levelSet {
			logRecord.SetSeverityNumber(severityTextToNumber(strings.ToUpper(level)))
			logRecord.SetSeverityText(logRecord.SeverityNumber().String())
		}

		if requestID != "" {
			logRecord.Attributes().PutStr(string(semconv.FaaSInvocationIDKey), requestID)
		}

		logRecord.MoveTo(scopeLog.LogRecords().AppendEmpty())
		for _, extra := range extraTextLogs {
			extra.SetTimestamp(scopeLog.LogRecords().At(scopeLog.LogRecords().Len() - 1).Timestamp())
			extra.SetObservedTimestamp(scopeLog.LogRecords().At(scopeLog.LogRecords().Len() - 1).ObservedTimestamp())
			if el.Type != "" {
				extra.Attributes().PutStr("type", el.Type)
			}
			if requestID != "" {
				extra.Attributes().PutStr(string(semconv.FaaSInvocationIDKey), requestID)
			}
			extra.MoveTo(scopeLog.LogRecords().AppendEmpty())
		}
		if el.Type == platformRuntimeDone {
			e.updateCurrentRequestID("")
		}
	}
	return log, errs
}

func (e *encodingExtension) shouldFallbackTextLog(line string) bool {
	return e.fallbackTextEncoder != nil && !isAWSTextLog(line)
}

// isAWSTextLog reports whether line matches the Lambda plain-text log format:
// TIMESTAMP\tREQUEST_ID\tLEVEL\tMESSAGE
func isAWSTextLog(line string) bool {
	line = strings.TrimRight(line, "\r\n")
	parts := strings.SplitN(line, "\t", 4)
	if len(parts) != 4 {
		return false
	}
	if _, err := time.Parse(time.RFC3339Nano, parts[0]); err != nil {
		return false
	}
	switch strings.ToUpper(parts[2]) {
	case "TRACE", "DEBUG", "INFO", "WARN", "WARNING", "ERROR", "FATAL", "CRITICAL":
		return true
	default:
		return false
	}
}

func (e *encodingExtension) decodeFallbackTextLog(line string, logRecord plog.LogRecord) ([]plog.LogRecord, error) {
	if e.fallbackTextEncoder == nil {
		return nil, fmt.Errorf("fallback text encoder %q is not available", e.cfg.FallbackTextEncoder)
	}

	logs, err := e.fallbackTextEncoder.UnmarshalLogs([]byte(line))
	if err != nil {
		return nil, fmt.Errorf("failed to decode text log: %w", err)
	}

	template := plog.NewLogRecord()
	logRecord.CopyTo(template)

	var extras []plog.LogRecord
	copied := 0
	for _, resourceLogs := range logs.ResourceLogs().All() {
		for _, scopeLogs := range resourceLogs.ScopeLogs().All() {
			for _, decoded := range scopeLogs.LogRecords().All() {
				if copied == 0 {
					applyDecodedTextRecord(decoded, logRecord)
				} else {
					extra := plog.NewLogRecord()
					template.CopyTo(extra)
					applyDecodedTextRecord(decoded, extra)
					extras = append(extras, extra)
				}
				copied++
			}
		}
	}
	if copied == 0 {
		logRecord.Body().SetStr(line)
	}
	return extras, nil
}

func applyDecodedTextRecord(decoded, target plog.LogRecord) {
	decoded.Body().CopyTo(target.Body())
	if decoded.SeverityNumber() != plog.SeverityNumberUnspecified {
		target.SetSeverityNumber(decoded.SeverityNumber())
		target.SetSeverityText(decoded.SeverityText())
	}
	decoded.Attributes().Range(func(k string, v pcommon.Value) bool {
		if k == "type" || k == string(semconv.FaaSInvocationIDKey) {
			return true
		}
		v.CopyTo(target.Attributes().PutEmpty(k))
		return true
	})
	if !decoded.TraceID().IsEmpty() {
		target.SetTraceID(decoded.TraceID())
	}
	if !decoded.SpanID().IsEmpty() {
		target.SetSpanID(decoded.SpanID())
	}
	if decoded.Flags() != 0 {
		target.SetFlags(decoded.Flags())
	}
}

// parseTextLog builds the record that Lambda sends in the JSON log format from a text log.
func parseTextLog(line string) (map[string]any, bool) {
	match := textLogPattern.FindStringSubmatch(strings.TrimSuffix(line, "\n"))
	if match == nil {
		return nil, false
	}

	record := map[string]any{"timestamp": match[1], "level": match[3], "message": match[4]}
	if match[2] != "" {
		record["requestId"] = match[2]
	}
	return record, true
}

func getJSONLog(el event) ([]byte, bool) {
	if strings.HasPrefix(el.Type, platformPrefix) {
		return nil, false
	}
	switch record := el.Record.(type) {
	case map[string]any:
		jsonLog, err := json.Marshal(record)
		return jsonLog, err == nil
	case string:
		var object map[string]any
		err := json.Unmarshal([]byte(record), &object)
		return []byte(record), err == nil && object != nil
	default:
		return nil, false
	}
}

func (e *encodingExtension) decodeJSONLog(jsonLog []byte, body pcommon.Value) error {
	logs, err := e.fallbackJSONEncoder.UnmarshalLogs(jsonLog)
	if err != nil {
		return fmt.Errorf("failed to decode JSON log: %w", err)
	}
	bodies := pcommon.NewSlice()
	for _, resourceLogs := range logs.ResourceLogs().All() {
		for _, scopeLogs := range resourceLogs.ScopeLogs().All() {
			for _, logRecord := range scopeLogs.LogRecords().All() {
				logRecord.Body().MoveTo(bodies.AppendEmpty())
			}
		}
	}
	if bodies.Len() == 1 {
		bodies.At(0).MoveTo(body)
	} else if bodies.Len() > 1 {
		bodies.MoveAndAppendTo(body.SetEmptySlice())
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
		// Level names in the text format of the .NET runtime.
		"TRCE": plog.SeverityNumberTrace,
		"DBUG": plog.SeverityNumberDebug,
		"FAIL": plog.SeverityNumberError,
		"CRIT": plog.SeverityNumberFatal,
	}
	if ans, ok := mapping[strings.ToUpper(severityText)]; ok {
		return ans
	}
	return plog.SeverityNumberUnspecified
}

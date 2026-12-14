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
	crand "crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"os"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/golang-collections/go-datastructures/queue"
	"github.com/open-telemetry/opentelemetry-lambda/collector/internal/telemetryapi"
	"github.com/open-telemetry/opentelemetry-lambda/collector/lambdalifecycle"
	"github.com/open-telemetry/opentelemetry-lambda/collector/receiver/telemetryapireceiver/internal/metadata"
	"go.opentelemetry.io/collector/component"
	"go.opentelemetry.io/collector/consumer"
	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.opentelemetry.io/collector/pdata/plog"
	"go.opentelemetry.io/collector/pdata/pmetric"
	"go.opentelemetry.io/collector/pdata/ptrace"
	"go.opentelemetry.io/collector/receiver"
	"go.opentelemetry.io/collector/strmatch"
	semconv "go.opentelemetry.io/otel/semconv/v1.40.0"
	"go.uber.org/zap"
)

const (
	initialQueueSize                    = 5
	scopeName                           = "github.com/open-telemetry/opentelemetry-lambda/collector/receiver/telemetryapi"
	telemetrySuccessStatus              = "success"
	telemetryFailureStatus              = "failure"
	telemetryErrorStatus                = "error"
	telemetryTimeoutStatus              = "timeout"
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

type telemetryAPIReceiver struct {
	httpServer                     *http.Server
	logger                         *zap.Logger
	queue                          *queue.Queue // queue is a synchronous queue and is used to put the received log events to be dispatched later
	mu                             sync.Mutex
	nextTraces                     consumer.Traces
	nextMetrics                    consumer.Metrics
	nextLogs                       consumer.Logs
	lastPlatformStartTime          string
	lastPlatformEndTime            string
	extensionID                    string
	port                           int
	types                          []telemetryapi.EventType
	resource                       pcommon.Resource
	faasFunctionVersion            string
	faasName                       string
	faaSMetricBuilders             *FaaSMetricBuilders
	currentFaasInvocationID        string
	lambdaInitType                 lambdalifecycle.InitType
	logReport                      bool
	metricsConfig                  metadata.MetricsConfig
	resourceAttributeIncludeFilter map[string]strmatch.Matcher
	resourceAttributeExcludeFilter map[string]strmatch.Matcher
	exportInterval                 time.Duration
	stopCh                         chan struct{}
	wg                             sync.WaitGroup
	lastEventTime                  pcommon.Timestamp
}

func (r *telemetryAPIReceiver) bindListener() (net.Listener, string, error) {
	listenerAddr := listenOnAddress()
	l, err := net.Listen("tcp", listenerAddr+":"+strconv.Itoa(r.port))
	if err != nil {
		return nil, "", err
	}
	addr := fmt.Sprintf("%s:%d", listenerAddr, l.Addr().(*net.TCPAddr).Port)
	return l, addr, nil
}

func (r *telemetryAPIReceiver) Start(ctx context.Context, host component.Host) error {
	if len(r.types) == 0 {
		return fmt.Errorf("no telemetry event types provided")
	}

	listener, address, err := r.bindListener()
	if err != nil {
		return fmt.Errorf("failed to find available port: %w", err)
	}
	r.logger.Info("Starting telemetry API listener", zap.String("address", address))

	mux := http.NewServeMux()
	mux.HandleFunc("/", r.httpHandler)
	r.httpServer = &http.Server{Addr: address, Handler: mux}
	go func() {
		err := r.httpServer.Serve(listener)
		if !errors.Is(err, http.ErrServerClosed) {
			r.logger.Error("Unexpected stop on HTTP Server", zap.Error(err))
		} else {
			r.logger.Info("HTTP server closed", zap.Error(err))
		}
	}()

	if r.exportInterval > 0 {
		r.wg.Add(1)
		go r.startMetricsExporter()
	}

	telemetryClient := telemetryapi.NewClient(r.logger)
	if _, err := telemetryClient.Subscribe(ctx, r.types, r.extensionID, fmt.Sprintf("http://%s/", address)); err != nil {
		r.logger.Error("Failed to subscribe to telemetry", zap.Error(err))
		_ = r.Shutdown(ctx)
		return err
	}
	r.logger.Info("Successfully subscribed to telemetry", zap.String("address", address))
	return nil
}

func (r *telemetryAPIReceiver) Shutdown(ctx context.Context) error {
	close(r.stopCh)
	r.wg.Wait()

	var errs []error

	if r.httpServer != nil {
		if err := r.httpServer.Shutdown(ctx); err != nil {
			r.logger.Error("error shutting down http server", zap.Error(err))
			errs = append(errs, err)
		}
	}

	if r.exportInterval > 0 {
		if err := r.flushMetrics(ctx); err != nil {
			r.logger.Error("error while flushing metrics", zap.Error(err))
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}

func (r *telemetryAPIReceiver) startMetricsExporter() {
	defer r.wg.Done()
	ticker := time.NewTicker(r.exportInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			if err := r.flushMetrics(context.Background()); err != nil {
				r.logger.Error("error while flushing metrics", zap.Error(err))
			}
		case <-r.stopCh:
			return
		}
	}
}

func (r *telemetryAPIReceiver) flushMetrics(ctx context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.flushMetricsLocked(ctx)
}

func (r *telemetryAPIReceiver) flushMetricsLocked(ctx context.Context) error {
	metric := pmetric.NewMetrics()
	resourceMetric := metric.ResourceMetrics().AppendEmpty()
	r.resource.CopyTo(resourceMetric.Resource())
	scopeMetric := resourceMetric.ScopeMetrics().AppendEmpty()
	scopeMetric.Scope().SetName(scopeName)
	scopeMetric.SetSchemaUrl(semconv.SchemaURL)

	ts := r.lastEventTime
	if ts == 0 {
		ts = pcommon.NewTimestampFromTime(time.Now())
	}
	if r.metricsConfig.FaasColdstarts.Enabled {
		r.faaSMetricBuilders.coldstartsMetric.AppendDataPoints(scopeMetric, ts)
	}
	if r.metricsConfig.FaasErrors.Enabled {
		r.faaSMetricBuilders.errorsMetric.AppendDataPoints(scopeMetric, ts)
	}
	if r.metricsConfig.FaasTimeouts.Enabled {
		r.faaSMetricBuilders.timeoutsMetric.AppendDataPoints(scopeMetric, ts)
	}
	if r.metricsConfig.FaasInitDuration.Enabled {
		r.faaSMetricBuilders.initDurationMetric.AppendDataPoints(scopeMetric, ts)
	}
	if r.metricsConfig.FaasMemUsage.Enabled {
		r.faaSMetricBuilders.memUsageMetric.AppendDataPoints(scopeMetric, ts)
	}
	if r.metricsConfig.FaasInvocations.Enabled {
		r.faaSMetricBuilders.invocationsMetric.AppendDataPoints(scopeMetric, ts)
	}
	if r.metricsConfig.FaasInvokeDuration.Enabled {
		r.faaSMetricBuilders.invokeDurationMetric.AppendDataPoints(scopeMetric, ts)
	}

	if metric.MetricCount() > 0 && r.nextMetrics != nil {
		if !r.matchesResourceAttributeFilters(resourceMetric.Resource().Attributes()) {
			return nil
		}
		return r.nextMetrics.ConsumeMetrics(ctx, metric)
	}
	return nil
}

func (r *telemetryAPIReceiver) matchesResourceAttributeFilters(attrs pcommon.Map) bool {
	for name, filter := range r.resourceAttributeIncludeFilter {
		if value, ok := attrs.Get(name); ok && !filter.Matches(value.AsString()) {
			return false
		}
	}
	for name, filter := range r.resourceAttributeExcludeFilter {
		if value, ok := attrs.Get(name); ok && filter.Matches(value.AsString()) {
			return false
		}
	}
	return true
}

func newSpanID() pcommon.SpanID {
	sid := pcommon.SpanID{}
	_, _ = crand.Read(sid[:])
	return sid
}

func newTraceID() pcommon.TraceID {
	tid := pcommon.TraceID{}
	_, _ = crand.Read(tid[:])
	return tid
}

// httpHandler handles the requests coming from the Telemetry API.
// Everytime Telemetry API sends events, this function will read them from the response body
// and put into a synchronous queue to be dispatched later.
// Logging or printing besides the error cases below is not recommended if you have subscribed to
// receive extension logs. Otherwise, logging here will cause Telemetry API to send new logs for
// the printed lines which may create an infinite loop.
func (r *telemetryAPIReceiver) httpHandler(w http.ResponseWriter, req *http.Request) {
	body, err := io.ReadAll(req.Body)
	if err != nil {
		r.logger.Error("error reading body", zap.Error(err))
		return
	}

	var slice []event
	if err := json.Unmarshal(body, &slice); err != nil {
		r.logger.Error("error unmarshalling body", zap.Error(err))
		return
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	for _, el := range slice {
		r.logger.Debug(fmt.Sprintf("Event: %s", el.Type), zap.Any("event", el))
		switch el.Type {
		// Function initialization started.
		case string(telemetryapi.PlatformInitStart):
			if el.Time != "" {
				r.lastPlatformStartTime = el.Time
				r.logger.Info(fmt.Sprintf("Init start: %s", r.lastPlatformStartTime), zap.Any("event", el))
			}

			if record, ok := el.Record.(map[string]any); ok {
				functionName, _ := record["functionName"].(string)
				if functionName != "" {
					r.faasName = functionName
				}
			}
		// Function initialization completed.
		case string(telemetryapi.PlatformInitRuntimeDone):
			if r.lastPlatformStartTime != "" && el.Time != "" {
				r.lastPlatformEndTime = el.Time
				r.logger.Info(fmt.Sprintf("Init end: %s", r.lastPlatformEndTime), zap.Any("event", el))
			}

			if len(r.lastPlatformStartTime) > 0 && len(r.lastPlatformEndTime) > 0 {
				if record, ok := el.Record.(map[string]any); ok {
					if td, err := r.createPlatformInitSpan(record, r.lastPlatformStartTime, r.lastPlatformEndTime); err == nil {
						if r.nextTraces != nil {
							err := r.nextTraces.ConsumeTraces(context.Background(), td)
							if err == nil {
								r.lastPlatformEndTime = ""
								r.lastPlatformStartTime = ""
							} else {
								r.logger.Error("error receiving traces", zap.Error(err))
							}
						}
					}
				}
			}
		case string(telemetryapi.PlatformInitReport):
			if r.lastPlatformStartTime != "" && el.Time != "" {
				r.lastPlatformEndTime = el.Time
				r.logger.Info(fmt.Sprintf("Init end: %s", r.lastPlatformEndTime), zap.Any("event", el))
			}
		}
		// TODO: add support for additional events, see https://docs.aws.amazon.com/lambda/latest/dg/telemetry-api.html
		// A report of function initialization.
		// case "platform.initReport":
		// Function invocation started.
		// case "platform.start":
		// The runtime finished processing an event with either success or failure.
		// case "platform.runtimeDone":
		// A report of function invocation.
		// case "platform.report":
		// Runtime restore started (reserved for future use)
		// case "platform.restoreStart":
		// Runtime restore completed (reserved for future use)
		// case "platform.restoreRuntimeDone":
		// Report of runtime restore (reserved for future use)
		// case "platform.restoreReport":
		// The extension subscribed to the Telemetry API.
		// case "platform.telemetrySubscription":
		// Lambda dropped log entries.
		// case "platform.logsDropped":
	}
	// Metrics
	if r.nextMetrics != nil {
		r.recordMetrics(slice)
		if r.exportInterval == 0 {
			if err := r.flushMetricsLocked(context.Background()); err != nil {
				r.logger.Error("error flushing metrics", zap.Error(err))
			}
		}
	}

	// Logs
	if r.nextLogs != nil {
		if logs, err := r.createLogs(slice); err == nil {
			if logs.LogRecordCount() > 0 {
				err := r.nextLogs.ConsumeLogs(context.Background(), logs)
				if err != nil {
					r.logger.Error("error receiving logs", zap.Error(err))
				}
			}
		}
	}

	r.logger.Debug("logEvents received", zap.Int("count", len(slice)), zap.Int64("queue_length", r.queue.Len()))
	slice = nil
}

func (r *telemetryAPIReceiver) getRecordRequestId(record map[string]interface{}) string {
	if record != nil {
		if requestId, ok := record["requestId"].(string); ok {
			return requestId
		}
	}
	return ""
}

func (r *telemetryAPIReceiver) getCurrentRequestId() string {
	if r.lambdaInitType != lambdalifecycle.LambdaManagedInstances {
		return r.currentFaasInvocationID
	}
	return ""
}

func (r *telemetryAPIReceiver) updateCurrentRequestId(requestId string) {
	if r.lambdaInitType != lambdalifecycle.LambdaManagedInstances {
		r.currentFaasInvocationID = requestId
	}
}

func (r *telemetryAPIReceiver) recordMetrics(slice []event) {
	for _, el := range slice {
		record, ok := el.Record.(map[string]any)
		if !ok {
			continue
		}

		if t, err := time.Parse(time.RFC3339, el.Time); err == nil {
			if ets := pcommon.NewTimestampFromTime(t); ets > r.lastEventTime {
				r.lastEventTime = ets
			}
		}

		switch el.Type {
		case string(telemetryapi.PlatformInitStart):
			if r.metricsConfig.FaasColdstarts.Enabled {
				r.faaSMetricBuilders.coldstartsMetric.Add(1)
			}
		case string(telemetryapi.PlatformInitReport):
			status, _ := record["status"].(string)
			if (status == telemetryFailureStatus || status == telemetryErrorStatus) && r.metricsConfig.FaasErrors.Enabled {
				r.faaSMetricBuilders.errorsMetric.Add(1)
			} else if status == telemetryTimeoutStatus && r.metricsConfig.FaasTimeouts.Enabled {
				r.faaSMetricBuilders.timeoutsMetric.Add(1)
			}

			metrics, ok := record["metrics"].(map[string]any)
			if !ok {
				continue
			}

			durationMs, ok := metrics["durationMs"].(float64)
			if !ok {
				continue
			}

			if r.metricsConfig.FaasInitDuration.Enabled {
				r.faaSMetricBuilders.initDurationMetric.Record(durationMs / 1000.0)
			}
		case string(telemetryapi.PlatformReport):
			metrics, ok := record["metrics"].(map[string]any)
			if !ok {
				continue
			}

			maxMemoryUsedMb, ok := metrics["maxMemoryUsedMB"].(float64)
			if ok && r.metricsConfig.FaasMemUsage.Enabled {
				r.faaSMetricBuilders.memUsageMetric.Record(maxMemoryUsedMb * 1000000.0)
			}
		case string(telemetryapi.PlatformRuntimeDone):
			status, _ := record["status"].(string)

			if status == telemetrySuccessStatus && r.metricsConfig.FaasInvocations.Enabled {
				r.faaSMetricBuilders.invocationsMetric.Add(1)
			} else if (status == telemetryFailureStatus || status == telemetryErrorStatus) && r.metricsConfig.FaasErrors.Enabled {
				r.faaSMetricBuilders.errorsMetric.Add(1)
			} else if status == telemetryTimeoutStatus && r.metricsConfig.FaasTimeouts.Enabled {
				r.faaSMetricBuilders.timeoutsMetric.Add(1)
			}

			metrics, ok := record["metrics"].(map[string]any)
			if !ok {
				continue
			}

			durationMs, ok := metrics["durationMs"].(float64)
			if ok && r.metricsConfig.FaasInvokeDuration.Enabled {
				r.faaSMetricBuilders.invokeDurationMetric.Record(durationMs / 1000.0)
			}
		}
	}
}

func (r *telemetryAPIReceiver) createLogs(slice []event) (plog.Logs, error) {
	log := plog.NewLogs()
	resourceLog := log.ResourceLogs().AppendEmpty()
	r.resource.CopyTo(resourceLog.Resource())
	scopeLog := resourceLog.ScopeLogs().AppendEmpty()
	scopeLog.Scope().SetName(scopeName)
	for _, el := range slice {
		if !r.logReport && el.Type == string(telemetryapi.PlatformReport) {
			continue
		}
		r.logger.Debug(fmt.Sprintf("Event: %s", el.Type), zap.Any("event", el))
		logRecord := scopeLog.LogRecords().AppendEmpty()
		logRecord.Attributes().PutStr("type", el.Type)
		if t, err := time.Parse(time.RFC3339, el.Time); err == nil {
			logRecord.SetTimestamp(pcommon.NewTimestampFromTime(t))
			logRecord.SetObservedTimestamp(pcommon.NewTimestampFromTime(time.Now()))
		} else {
			r.logger.Error("error parsing time", zap.Error(err))
			return plog.Logs{}, err
		}
		if record, ok := el.Record.(map[string]interface{}); ok {
			requestId := r.getRecordRequestId(record)

			// If this is the first event in the invocation with a request id (i.e. the "platform.start" event),
			// set the current invocation id to this request id.
			if requestId != "" && el.Type == string(telemetryapi.PlatformStart) {
				r.updateCurrentRequestId(requestId)
			}

			if requestId == "" {
				requestId = r.getCurrentRequestId()
			}

			if requestId != "" {
				logRecord.Attributes().PutStr(string(semconv.FaaSInvocationIDKey), requestId)

				// If this is the first event in the invocation with a request id (i.e. the "platform.start" event),
				// set the current invocation id to this request id.
				if el.Type == string(telemetryapi.PlatformStart) {
					r.currentFaasInvocationID = requestId
				}
			}

			// in JSON format https://docs.aws.amazon.com/lambda/latest/dg/telemetry-schema-reference.html#telemetry-api-function
			if timestamp, ok := record["timestamp"].(string); ok {
				if t, err := time.Parse(time.RFC3339, timestamp); err == nil {
					logRecord.SetTimestamp(pcommon.NewTimestampFromTime(t))
				} else {
					r.logger.Error("error parsing time", zap.Error(err))
					return plog.Logs{}, err
				}
			}
			if level, ok := record["level"].(string); ok {
				logRecord.SetSeverityNumber(severityTextToNumber(strings.ToUpper(level)))
				logRecord.SetSeverityText(logRecord.SeverityNumber().String())
			}

			if strings.HasPrefix(el.Type, platform) {
				if el.Type == string(telemetryapi.PlatformInitStart) {
					functionVersion, _ := record["functionVersion"].(string)
					if functionVersion != "" {
						r.faasFunctionVersion = functionVersion
					}
				} else if el.Type == string(telemetryapi.PlatformStart) {
					if version, _ := record["version"].(string); version != "" {
						r.faasFunctionVersion = version
					}
				}

				message := createPlatformMessage(requestId, r.faasFunctionVersion, el.Type, record)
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
							r.logger.Warn("Failed while converting field to attribute", zap.String("key", key), zap.Error(err))
							continue
						}
					}
				}
			}
		} else {
			if requestId := r.getCurrentRequestId(); requestId != "" {
				logRecord.Attributes().PutStr(string(semconv.FaaSInvocationIDKey), requestId)
			}

			// in plain text https://docs.aws.amazon.com/lambda/latest/dg/telemetry-schema-reference.html#telemetry-api-function
			if line, ok := el.Record.(string); ok {
				logRecord.Body().SetStr(line)
			}
		}
		if el.Type == string(telemetryapi.PlatformRuntimeDone) {
			r.updateCurrentRequestId("")
		}
	}
	return log, nil
}

func createPlatformMessage(requestId string, functionVersion string, eventType string, record map[string]interface{}) string {
	switch eventType {
	case string(telemetryapi.PlatformStart):
		if requestId != "" && functionVersion != "" {
			return fmt.Sprintf(platformStartLogFmt, requestId, functionVersion)
		}
	case string(telemetryapi.PlatformRuntimeDone):
		if requestId != "" && functionVersion != "" {
			return fmt.Sprintf(platformRuntimeDoneLogFmt, requestId, functionVersion)
		}
	case string(telemetryapi.PlatformReport):
		return createPlatformReportMessage(requestId, record)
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
		if metrics, ok := record["metrics"].(map[string]interface{}); ok {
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
		if metrics, ok := record["metrics"].(map[string]interface{}); ok {
			durationMs, durationOk = metrics["durationMs"].(float64)
		}
		if status != "" && durationOk {
			return fmt.Sprintf(platformRestoreReportLogFmt, status, durationMs)
		}
	case string(telemetryapi.PlatformTelemetrySubscription):
		name, _ := record["name"].(string)
		types, _ := record["types"].([]interface{})
		if name != "" {
			return fmt.Sprintf(platformTelemetrySubscriptionLogFmt, name, types)
		}
	case string(telemetryapi.PlatformExtension):
		name, _ := record["name"].(string)
		state, _ := record["state"].(string)
		events, _ := record["events"].([]interface{})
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

func createPlatformReportMessage(requestId string, record map[string]interface{}) string {
	if requestId == "" {
		return ""
	}

	message := fmt.Sprintf(platformReportLogFmt, requestId)
	metrics, ok := record["metrics"].(map[string]interface{})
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
	} else {
		return plog.SeverityNumberUnspecified
	}
}

func (r *telemetryAPIReceiver) registerTracesConsumer(next consumer.Traces) {
	r.nextTraces = next
}

func (r *telemetryAPIReceiver) registerMetricsConsumer(next consumer.Metrics) {
	r.nextMetrics = next
}

func (r *telemetryAPIReceiver) registerLogsConsumer(next consumer.Logs) {
	r.nextLogs = next
}

func (r *telemetryAPIReceiver) createPlatformInitSpan(record map[string]any, start, end string) (ptrace.Traces, error) {
	traceData := ptrace.NewTraces()
	rs := traceData.ResourceSpans().AppendEmpty()
	r.resource.CopyTo(rs.Resource())

	ss := rs.ScopeSpans().AppendEmpty()
	ss.Scope().SetName(scopeName)
	span := ss.Spans().AppendEmpty()
	span.SetTraceID(newTraceID())
	span.SetSpanID(newSpanID())
	span.SetName(fmt.Sprintf("init %s", r.faasName))
	span.SetKind(ptrace.SpanKindInternal)
	span.Attributes().PutBool(string(semconv.FaaSColdstartKey), true)
	startTime, err := time.Parse(time.RFC3339, start)
	if err != nil {
		return ptrace.Traces{}, err
	}
	span.SetStartTimestamp(pcommon.NewTimestampFromTime(startTime))
	endTime, err := time.Parse(time.RFC3339, end)
	if err != nil {
		return ptrace.Traces{}, err
	}
	span.SetEndTimestamp(pcommon.NewTimestampFromTime(endTime))

	status, _ := record["status"].(string)
	if status != "" && status != "success" {
		span.Status().SetCode(ptrace.StatusCodeError)
		errorType, _ := record["errorType"].(string)
		if errorType != "" {
			span.Attributes().PutStr(string(semconv.ErrorTypeKey), errorType)
		} else {
			span.Attributes().PutStr(string(semconv.ErrorTypeKey), status)
		}
	}
	return traceData, nil
}

func getMetricsTemporality(cfg *Config) pmetric.AggregationTemporality {
	temporality := strings.ToLower(cfg.MetricsTemporality)
	if temporality == "" {
		temporality = os.Getenv("OTEL_EXPORTER_OTLP_METRICS_TEMPORALITY_PREFERENCE")
	}

	switch temporality {
	case "delta":
		return pmetric.AggregationTemporalityDelta
	case "cumulative":
		return pmetric.AggregationTemporalityCumulative
	default:
		return pmetric.AggregationTemporalityCumulative
	}
}

func newTelemetryAPIReceiver(
	cfg *Config,
	set receiver.Settings,
) (*telemetryAPIReceiver, error) {
	metricsConfig := cfg.Metrics
	if metricsConfig == (metadata.MetricsConfig{}) {
		metricsConfig = metadata.DefaultMetricsConfig()
	}
	resourceAttributesConfig := cfg.ResourceAttributes
	if reflect.ValueOf(resourceAttributesConfig).IsZero() {
		resourceAttributesConfig = metadata.DefaultResourceAttributesConfig()
	}
	rb := metadata.NewResourceBuilder(resourceAttributesConfig)
	rb.SetFaasInvokedProviderAws()
	if val, ok := os.LookupEnv("AWS_LAMBDA_FUNCTION_NAME"); ok {
		rb.SetServiceName(val)
		rb.SetFaasName(val)
	} else {
		rb.SetServiceName("unknown_service")
	}

	serviceInstanceID, ok := set.Resource.Attributes().Get(string(semconv.ServiceInstanceIDKey))
	if ok {
		rb.SetServiceInstanceID(serviceInstanceID.Str())
	}

	if val, ok := os.LookupEnv("OTEL_SERVICE_NAME"); ok {
		rb.SetServiceName(val)
	}

	if val, ok := os.LookupEnv("AWS_LAMBDA_FUNCTION_VERSION"); ok {
		rb.SetFaasVersion(val)
	}
	if val, ok := os.LookupEnv("AWS_REGION"); ok {
		rb.SetFaasInvokedRegion(val)
	}
	if val, ok := os.LookupEnv("AWS_LAMBDA_FUNCTION_MEMORY_SIZE"); ok {
		memoryMB, err := strconv.ParseInt(val, 10, 64)
		if err != nil || memoryMB < 0 || memoryMB > math.MaxInt64/(1<<20) {
			set.Logger.Warn("Ignoring invalid AWS_LAMBDA_FUNCTION_MEMORY_SIZE", zap.String("value", val))
		} else {
			rb.SetFaasMaxMemory(memoryMB * (1 << 20))
		}
	}
	r := rb.Emit()
	resourceAttributeIncludeFilter, resourceAttributeExcludeFilter := buildResourceAttributeFilters(resourceAttributesConfig)

	var subscribedTypes []telemetryapi.EventType
	for _, val := range cfg.Types {
		switch val {
		case "platform":
			subscribedTypes = append(subscribedTypes, telemetryapi.Platform)
		case "function":
			subscribedTypes = append(subscribedTypes, telemetryapi.Function)
		case "extension":
			subscribedTypes = append(subscribedTypes, telemetryapi.Extension)
		}
	}

	lambdaInitType := lambdalifecycle.InitTypeFromEnv(lambdalifecycle.InitTypeEnvVar)

	return &telemetryAPIReceiver{
		logger:                         set.Logger,
		queue:                          queue.New(initialQueueSize),
		port:                           cfg.Port,
		types:                          subscribedTypes,
		resource:                       r,
		faaSMetricBuilders:             NewFaaSMetricBuilders(pcommon.NewTimestampFromTime(time.Now()), getMetricsTemporality(cfg)),
		metricsConfig:                  metricsConfig,
		resourceAttributeIncludeFilter: resourceAttributeIncludeFilter,
		resourceAttributeExcludeFilter: resourceAttributeExcludeFilter,
		lambdaInitType:                 lambdaInitType,
		logReport:                      cfg.LogReport,
		exportInterval:                 time.Duration(cfg.ExportIntervalMs) * time.Millisecond,
		stopCh:                         make(chan struct{}),
	}, nil
}

func buildResourceAttributeFilters(config metadata.ResourceAttributesConfig) (map[string]strmatch.Matcher, map[string]strmatch.Matcher) {
	includeFilters := make(map[string]strmatch.Matcher)
	excludeFilters := make(map[string]strmatch.Matcher)
	attributes := map[string]metadata.ResourceAttributeConfig{
		"faas.invoked_provider": config.FaasInvokedProvider,
		"faas.invoked_region":   config.FaasInvokedRegion,
		"faas.max_memory":       config.FaasMaxMemory,
		"faas.name":             config.FaasName,
		"faas.version":          config.FaasVersion,
		"service.instance.id":   config.ServiceInstanceID,
		"service.name":          config.ServiceName,
	}
	for name, attribute := range attributes {
		if attribute.MetricsInclude != nil {
			includeFilters[name] = strmatch.New(attribute.MetricsInclude)
		}
		if attribute.MetricsExclude != nil {
			excludeFilters[name] = strmatch.New(attribute.MetricsExclude)
		}
	}
	return includeFilters, excludeFilters
}

func listenOnAddress() string {
	envAwsLocal, ok := os.LookupEnv("AWS_SAM_LOCAL")
	if ok && envAwsLocal == "true" {
		return ""
	}
	return "sandbox.localdomain"
}

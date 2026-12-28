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
	"net"
	"net/http"
	"os"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/golang-collections/go-datastructures/queue"
	"go.opentelemetry.io/collector/component"
	"go.opentelemetry.io/collector/consumer"
	collectorextension "go.opentelemetry.io/collector/extension"
	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.opentelemetry.io/collector/pdata/plog"
	"go.opentelemetry.io/collector/pdata/pmetric"
	"go.opentelemetry.io/collector/pdata/ptrace"
	"go.opentelemetry.io/collector/receiver"
	semconv "go.opentelemetry.io/otel/semconv/v1.40.0"
	"go.uber.org/zap"

	"github.com/open-telemetry/opentelemetry-lambda/collector/extension/awslambdaextension/telemetryapi"
	"github.com/open-telemetry/opentelemetry-lambda/collector/extension/encoding/awslambdalogsencodingextension"
	"github.com/open-telemetry/opentelemetry-lambda/collector/receiver/telemetryapireceiver/internal/metadata"
)

const (
	initialQueueSize               = 5
	initTypeEnvVar                 = "AWS_LAMBDA_INITIALIZATION_TYPE"
	lambdaManagedInstancesInitType = "lambda-managed-instances"
	scopeName                      = "github.com/open-telemetry/opentelemetry-lambda/collector/receiver/telemetryapi"
	telemetrySuccessStatus         = "success"
	telemetryFailureStatus         = "failure"
	telemetryErrorStatus           = "error"
	telemetryTimeoutStatus         = "timeout"
)

type telemetryAPIReceiver struct {
	nextLogs                consumer.Logs
	logsUnmarshaler         plog.Unmarshaler
	nextTraces              consumer.Traces
	nextMetrics             consumer.Metrics
	logger                  *zap.Logger
	encoding                component.ID
	queue                   *queue.Queue // queue is a synchronous queue and is used to put the received log events to be dispatched later
	stopCh                  chan struct{}
	faaSMetricBuilders      *FaaSMetricBuilders
	httpServer              *http.Server
	faasName                string
	lastPlatformEndTime     string
	extensionID             string
	lastPlatformStartTime   string
	types                   []telemetryapi.EventType
	settings                receiver.Settings
	logsConfig              metadata.LogsBuilderConfig
	wg                      sync.WaitGroup
	exportInterval          time.Duration
	port                    int
	maxReadRetries          int
	consecutiveReadFailures int
	lastEventTime           pcommon.Timestamp
	mu                      sync.Mutex
	readFailureMu           sync.Mutex
	metricsConfig           metadata.MetricsConfig
	logRequestBody          bool
	logReport               bool
}

func (r *telemetryAPIReceiver) bindListener() (net.Listener, string, error) {
	listenerAddr := listenOnAddress()
	l, err := net.Listen("tcp", listenerAddr+":"+strconv.Itoa(r.port))
	if err != nil {
		return nil, "", err
	}
	tcpAddr, ok := l.Addr().(*net.TCPAddr)
	if !ok {
		return nil, "", fmt.Errorf("unexpected listener address type %T", l.Addr())
	}
	addr := fmt.Sprintf("%s:%d", listenerAddr, tcpAddr.Port)
	return l, addr, nil
}

func (r *telemetryAPIReceiver) Start(ctx context.Context, host component.Host) error {
	if len(r.types) == 0 {
		return fmt.Errorf("no telemetry event types provided")
	}

	if r.nextLogs != nil {
		unmarshaler, err := r.loadLogsUnmarshaler(ctx, host)
		if err != nil {
			return err
		}
		r.logsUnmarshaler = unmarshaler
	}

	listener, address, err := r.bindListener()
	if err != nil {
		return fmt.Errorf("failed to find available port: %w", err)
	}
	r.logger.Info("Starting telemetry API listener", zap.String("address", address))

	mux := http.NewServeMux()
	mux.HandleFunc("/", r.httpHandler)
	r.httpServer = &http.Server{Addr: address, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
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
		go r.startMetricsExporter() //nolint:gosec // G118: the exporter outlives Start
	}

	telemetryClient := telemetryapi.NewClient(r.logger)
	if _, err := telemetryClient.Subscribe(ctx, r.types, r.extensionID, fmt.Sprintf("http://%s/", address)); err != nil {
		r.logger.Error("Failed to subscribe to telemetry", zap.Error(err))
		if shutdownErr := r.Shutdown(ctx); shutdownErr != nil {
			r.logger.Error("Failed to shut down receiver", zap.Error(shutdownErr))
		}
		return err
	}
	r.logger.Info("Successfully subscribed to telemetry", zap.String("address", address))
	return nil
}

func (r *telemetryAPIReceiver) loadLogsUnmarshaler(ctx context.Context, host component.Host) (plog.Unmarshaler, error) {
	if r.encoding != (component.ID{}) {
		ext, ok := host.GetExtensions()[r.encoding]
		if !ok {
			return nil, fmt.Errorf("unknown encoding extension %q", r.encoding)
		}
		unmarshaler, ok := ext.(plog.Unmarshaler)
		if !ok {
			return nil, fmt.Errorf("extension %q is not a logs unmarshaler", r.encoding)
		}
		return unmarshaler, nil
	}

	factory := awslambdalogsencodingextension.NewFactory()
	ext, err := factory.Create(ctx, collectorextension.Settings{
		ID:                component.NewID(factory.Type()),
		TelemetrySettings: r.settings.TelemetrySettings,
		BuildInfo:         r.settings.BuildInfo,
	}, &awslambdalogsencodingextension.Config{
		TrackInvocationID: os.Getenv(initTypeEnvVar) != lambdaManagedInstancesInitType,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create the default encoding extension: %w", err)
	}
	unmarshaler, ok := ext.(plog.Unmarshaler)
	if !ok {
		return nil, fmt.Errorf("extension %q is not a logs unmarshaler", factory.Type())
	}
	return unmarshaler, nil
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
		return r.nextMetrics.ConsumeMetrics(ctx, metric)
	}
	return nil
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
		r.readFailureMu.Lock()
		r.consecutiveReadFailures++
		consecutiveFailures := r.consecutiveReadFailures
		acknowledge := consecutiveFailures > r.maxReadRetries
		r.readFailureMu.Unlock()
		r.logger.Error("error reading body", zap.Error(err), zap.Int("consecutive_failures", consecutiveFailures))
		if acknowledge {
			return
		}
		http.Error(w, "error reading body", http.StatusBadRequest)
		return
	}
	r.readFailureMu.Lock()
	r.consecutiveReadFailures = 0
	r.readFailureMu.Unlock()

	var slice []event
	if err := json.Unmarshal(body, &slice); err != nil {
		fields := []zap.Field{
			zap.String(string(semconv.ExceptionTypeKey), semanticErrorType(err)),
			zap.Int(string(semconv.HTTPRequestBodySizeKey), len(body)),
		}
		if syntaxErr, ok := errors.AsType[*json.SyntaxError](err); ok {
			fields = append(fields, zap.Int64("json.decode.offset", syntaxErr.Offset))
		} else {
			if typeErr, ok := errors.AsType[*json.UnmarshalTypeError](err); ok {
				fields = append(fields, zap.Int64("json.decode.offset", typeErr.Offset))
			}
		}
		if r.logRequestBody {
			fields = append(fields, zap.ByteString("http.request.body.content", body))
		}
		r.logger.Error("error unmarshalling body", fields...)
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

			if r.lastPlatformStartTime != "" && r.lastPlatformEndTime != "" {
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
	if r.nextLogs != nil && len(r.types) > 0 {
		logs, err := r.logsUnmarshaler.UnmarshalLogs(body)
		if err != nil {
			r.logger.Error("error unmarshalling logs", zap.Error(err))
		}
		if logs != (plog.Logs{}) {
			r.prepareLogs(logs)
			if logs.LogRecordCount() > 0 {
				if err := r.nextLogs.ConsumeLogs(context.Background(), logs); err != nil {
					r.logger.Error("error receiving logs", zap.Error(err))
				}
			}
		}
	}

	r.logger.Debug("logEvents received", zap.Int("count", len(slice)), zap.Int64("queue_length", r.queue.Len()))
	slice = nil
}

func (r *telemetryAPIReceiver) prepareLogs(logs plog.Logs) {
	for _, resourceLogs := range logs.ResourceLogs().All() {
		if !r.logsConfig.ResourceAttributes.AwsLambdaInitializationType.Enabled {
			resourceLogs.Resource().Attributes().Remove("aws.lambda.initialization.type")
		}
		if !r.logsConfig.ResourceAttributes.AwsLambdaRuntimeVersion.Enabled {
			resourceLogs.Resource().Attributes().Remove("aws.lambda.runtime.version")
		}
		for _, scopeLogs := range resourceLogs.ScopeLogs().All() {
			scopeLogs.Scope().SetName(scopeName)

			scopeLogs.LogRecords().RemoveIf(func(logRecord plog.LogRecord) bool {
				switch logRecord.EventName() {
				case "aws.lambda.extension.update":
					return !r.logsConfig.Events.AwsLambdaExtensionUpdate.Enabled
				case "aws.lambda.logs.dropped":
					return !r.logsConfig.Events.AwsLambdaLogsDropped.Enabled
				case "faas.invocation.summary":
					return !r.logsConfig.Events.FaasInvocationSummary.Enabled && !r.logReport
				case "faas.invocation.update":
					return !r.logsConfig.Events.FaasInvocationUpdate.Enabled
				default:
					return false
				}
			})
		}
	}
}

func semanticErrorType(err error) string {
	t := reflect.TypeOf(err)
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if pkgPath := t.PkgPath(); pkgPath != "" {
		return pkgPath + "." + t.Name()
	}
	return t.String()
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

			switch {
			case status == telemetrySuccessStatus && r.metricsConfig.FaasInvocations.Enabled:
				r.faaSMetricBuilders.invocationsMetric.Add(1)
			case (status == telemetryFailureStatus || status == telemetryErrorStatus) && r.metricsConfig.FaasErrors.Enabled:
				r.faaSMetricBuilders.errorsMetric.Add(1)
			case status == telemetryTimeoutStatus && r.metricsConfig.FaasTimeouts.Enabled:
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
) *telemetryAPIReceiver {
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

	return &telemetryAPIReceiver{
		logger:             set.Logger,
		settings:           set,
		encoding:           cfg.Encoding,
		queue:              queue.New(initialQueueSize),
		port:               cfg.Port,
		types:              subscribedTypes,
		faaSMetricBuilders: NewFaaSMetricBuilders(pcommon.NewTimestampFromTime(time.Now()), getMetricsTemporality(cfg)),
		metricsConfig:      cfg.Metrics,
		logsConfig:         cfg.LogsBuilderConfig,
		logRequestBody:     cfg.LogRequestBody,
		logReport:          cfg.LogReport,
		maxReadRetries:     cfg.MaxReadRetries,
		exportInterval:     time.Duration(cfg.ExportIntervalMs) * time.Millisecond,
		stopCh:             make(chan struct{}),
	}
}

func listenOnAddress() string {
	envAwsLocal, ok := os.LookupEnv("AWS_SAM_LOCAL")
	if ok && envAwsLocal == "true" {
		return ""
	}
	return "sandbox.localdomain"
}

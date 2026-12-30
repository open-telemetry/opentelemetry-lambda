// Copyright The OpenTelemetry Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-lambda-go/lambdacontext"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	s3types "github.com/aws/aws-sdk-go-v2/service/s3/types"

	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/contrib/instrumentation/github.com/aws/aws-lambda-go/otellambda"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	otellog "go.opentelemetry.io/otel/log"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

type fakeS3Client struct {
	buckets []s3types.Bucket
	err     error
}

func (f *fakeS3Client) ListBuckets(_ context.Context, _ *s3.ListBucketsInput, _ ...func(*s3.Options)) (*s3.ListBucketsOutput, error) {
	if f.err != nil {
		return nil, f.err
	}
	return &s3.ListBucketsOutput{Buckets: f.buckets}, nil
}

type capturingMetricExporter struct {
	mu      sync.Mutex
	exports []metricdata.ResourceMetrics
}

func (e *capturingMetricExporter) Temporality(k sdkmetric.InstrumentKind) metricdata.Temporality {
	return sdkmetric.DefaultTemporalitySelector(k)
}

func (e *capturingMetricExporter) Aggregation(k sdkmetric.InstrumentKind) sdkmetric.Aggregation {
	return sdkmetric.DefaultAggregationSelector(k)
}

func (e *capturingMetricExporter) Export(_ context.Context, rm *metricdata.ResourceMetrics) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	copied := *rm
	copied.ScopeMetrics = append([]metricdata.ScopeMetrics(nil), rm.ScopeMetrics...)
	for i := range copied.ScopeMetrics {
		copied.ScopeMetrics[i].Metrics = append([]metricdata.Metrics(nil), copied.ScopeMetrics[i].Metrics...)
	}
	e.exports = append(e.exports, copied)
	return nil
}

func (e *capturingMetricExporter) ForceFlush(context.Context) error { return nil }
func (e *capturingMetricExporter) Shutdown(context.Context) error   { return nil }

func (e *capturingMetricExporter) snapshot() []metricdata.ResourceMetrics {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]metricdata.ResourceMetrics, len(e.exports))
	copy(out, e.exports)
	return out
}

type capturingLogExporter struct {
	mu      sync.Mutex
	records []sdklog.Record
}

func (e *capturingLogExporter) Export(_ context.Context, records []sdklog.Record) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, r := range records {
		e.records = append(e.records, r.Clone())
	}
	return nil
}

func (e *capturingLogExporter) ForceFlush(context.Context) error { return nil }
func (e *capturingLogExporter) Shutdown(context.Context) error   { return nil }

func (e *capturingLogExporter) snapshot() []sdklog.Record {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]sdklog.Record, len(e.records))
	copy(out, e.records)
	return out
}

type stubFlusher struct {
	called  atomic.Bool
	err     error
	onFlush func(context.Context)
}

func (s *stubFlusher) ForceFlush(ctx context.Context) error {
	s.called.Store(true)
	if s.onFlush != nil {
		s.onFlush(ctx)
	}
	return s.err
}

func hasMetric(exports []metricdata.ResourceMetrics, name string) bool {
	for _, rm := range exports {
		for _, sm := range rm.ScopeMetrics {
			for _, m := range sm.Metrics {
				if m.Name == name {
					return true
				}
			}
		}
	}
	return false
}

func latestCounterValue(exports []metricdata.ResourceMetrics, name string) (int64, bool) {
	var (
		val   int64
		found bool
	)
	for _, rm := range exports {
		for _, sm := range rm.ScopeMetrics {
			for _, m := range sm.Metrics {
				if m.Name != name {
					continue
				}
				sum, ok := m.Data.(metricdata.Sum[int64])
				if !ok || len(sum.DataPoints) == 0 {
					continue
				}
				val = sum.DataPoints[len(sum.DataPoints)-1].Value
				found = true
			}
		}
	}
	return val, found
}

func TestLambdaHandlerExportsTracesMetricsAndLogs(t *testing.T) {
	const traceHeader = "Root=1-5759e988-bd862e3fe1be46a994272793;Parent=53995c3f42cd8ad8;Sampled=1"
	t.Setenv("AWS_LAMBDA_FUNCTION_NAME", "go-sample-function")
	t.Setenv("_X_AMZN_TRACE_ID", traceHeader)

	traceExp := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithBatcher(traceExp))
	defer func() {
		if err := tp.Shutdown(context.Background()); err != nil {
			t.Errorf("shutdown tracer provider: %v", err)
		}
	}()

	metricExp := &capturingMetricExporter{}
	mp := sdkmetric.NewMeterProvider(
		sdkmetric.WithReader(sdkmetric.NewPeriodicReader(metricExp, sdkmetric.WithInterval(time.Hour))),
	)
	defer func() {
		if err := mp.Shutdown(context.Background()); err != nil {
			t.Errorf("shutdown meter provider: %v", err)
		}
	}()

	logExp := &capturingLogExporter{}
	lp := sdklog.NewLoggerProvider(
		sdklog.WithProcessor(sdklog.NewBatchProcessor(logExp, sdklog.WithExportInterval(time.Hour))),
	)
	defer func() {
		if err := lp.Shutdown(context.Background()); err != nil {
			t.Errorf("shutdown logger provider: %v", err)
		}
	}()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"name":"v1.48.0"}`))
	}))
	defer srv.Close()

	bucket1 := "bucket-alpha"
	bucket2 := "bucket-beta"
	created := time.Date(2026, time.January, 2, 15, 4, 5, 0, time.UTC)
	s3Client := &fakeS3Client{
		buckets: []s3types.Bucket{
			{Name: &bucket1, CreationDate: &created},
			{Name: &bucket2, CreationDate: &created},
		},
	}

	httpClient := &http.Client{
		Transport: otelhttp.NewTransport(
			http.DefaultTransport,
			otelhttp.WithTracerProvider(tp),
			otelhttp.WithMeterProvider(mp),
		),
	}

	handler := newLambdaHandler(
		s3Client,
		httpClient,
		srv.URL,
		mp.Meter(instrumentationName),
		otelslog.NewLogger(instrumentationName, otelslog.WithLoggerProvider(lp)),
	)

	wrapped := lambda.NewHandler(
		otellambda.InstrumentHandler(
			handler,
			otellambda.WithTracerProvider(tp),
			otellambda.WithFlusher(multiFlusher{tp, mp, lp}),
		),
	)

	invoke := func(reqID string) events.LambdaFunctionURLResponse {
		t.Helper()
		ctx := lambdacontext.NewContext(context.Background(), &lambdacontext.LambdaContext{
			AwsRequestID:       reqID,
			InvokedFunctionArn: "arn:aws:lambda:us-east-1:123456789012:function:go-sample-function",
		})
		raw, err := wrapped.Invoke(ctx, []byte("{}"))
		if err != nil {
			t.Fatalf("invoke %s failed: %v", reqID, err)
		}
		var resp events.LambdaFunctionURLResponse
		if err := json.Unmarshal(raw, &resp); err != nil {
			t.Fatalf("unmarshal response for %s: %v", reqID, err)
		}
		return resp
	}

	resp1 := invoke("req-1")
	if resp1.StatusCode != http.StatusOK || resp1.Body != traceHeader {
		t.Fatalf("unexpected first response: %+v", resp1)
	}

	if got, ok := latestCounterValue(metricExp.snapshot(), "sample.lambda.invocations"); !ok || got != 1 {
		t.Fatalf("expected flushed invocation count 1 after first call, got (%d, %v)", got, ok)
	}
	logsAfterFirst := logExp.snapshot()
	if len(logsAfterFirst) == 0 {
		t.Fatal("expected flushed log records after first invocation")
	}

	resp2 := invoke("req-2")
	if resp2.StatusCode != http.StatusOK || resp2.Body != traceHeader {
		t.Fatalf("unexpected second response: %+v", resp2)
	}

	spans := traceExp.GetSpans()
	lambdaTraceIDs := make(map[trace.TraceID]bool)
	httpSpanCount := 0
	for _, sp := range spans {
		if sp.Name == "go-sample-function" {
			lambdaTraceIDs[sp.SpanContext.TraceID()] = true
		}
		if sp.SpanKind == trace.SpanKindClient {
			httpSpanCount++
		}
	}
	if len(lambdaTraceIDs) != 2 {
		t.Fatalf("expected 2 distinct Lambda trace IDs across 2 invocations, got %d (total spans=%d)", len(lambdaTraceIDs), len(spans))
	}
	if httpSpanCount < 2 {
		t.Fatalf("expected at least 2 client HTTP spans across 2 invocations, got %d", httpSpanCount)
	}

	metricExports := metricExp.snapshot()
	if len(metricExports) < 2 {
		t.Fatalf("expected at least 2 metric flushes across 2 invocations, got %d", len(metricExports))
	}
	if got, ok := latestCounterValue(metricExports, "sample.lambda.invocations"); !ok || got != 2 {
		t.Fatalf("expected cumulative invocation count 2 after second call, got (%d, %v)", got, ok)
	}
	if !hasMetric(metricExports, "http.client.request.duration") {
		t.Fatal("expected otelhttp client duration metric to be exported")
	}

	allLogs := logExp.snapshot()
	if len(allLogs) <= len(logsAfterFirst) {
		t.Fatalf("expected additional log records on second invocation, had %d then %d", len(logsAfterFirst), len(allLogs))
	}
	seenMessages := make(map[string]int)
	correlatedTraceIDs := make(map[trace.TraceID]bool)
	for _, rec := range allLogs {
		seenMessages[rec.Body().AsString()]++
		if !rec.TraceID().IsValid() || !rec.SpanID().IsValid() {
			t.Fatalf("log record %q missing trace correlation: traceID=%v spanID=%v", rec.Body().AsString(), rec.TraceID(), rec.SpanID())
		}
		if !lambdaTraceIDs[rec.TraceID()] {
			t.Fatalf("log record %q has unexpected traceID %s", rec.Body().AsString(), rec.TraceID())
		}
		correlatedTraceIDs[rec.TraceID()] = true
	}
	for _, want := range []string{
		"Handling Lambda invocation",
		"Retrieved S3 buckets",
		"Retrieved latest OpenTelemetry Go release",
	} {
		if seenMessages[want] != 2 {
			t.Fatalf("expected log message %q twice, got %d", want, seenMessages[want])
		}
	}
	if len(correlatedTraceIDs) != 2 {
		t.Fatalf("expected logs correlated with both invocation traces, got %d", len(correlatedTraceIDs))
	}
}

func TestLambdaHandlerHandlesDownstreamErrors(t *testing.T) {
	t.Setenv("AWS_LAMBDA_FUNCTION_NAME", "go-sample-function")
	t.Setenv("_X_AMZN_TRACE_ID", "")

	traceExp := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithBatcher(traceExp))
	defer func() { _ = tp.Shutdown(context.Background()) }()

	metricExp := &capturingMetricExporter{}
	mp := sdkmetric.NewMeterProvider(
		sdkmetric.WithReader(sdkmetric.NewPeriodicReader(metricExp, sdkmetric.WithInterval(time.Hour))),
	)
	defer func() { _ = mp.Shutdown(context.Background()) }()

	logExp := &capturingLogExporter{}
	lp := sdklog.NewLoggerProvider(
		sdklog.WithProcessor(sdklog.NewBatchProcessor(logExp, sdklog.WithExportInterval(time.Hour))),
	)
	defer func() { _ = lp.Shutdown(context.Background()) }()

	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	closedURL := srv.URL
	srv.Close()

	handler := newLambdaHandler(
		&fakeS3Client{err: errors.New("s3 unavailable")},
		&http.Client{},
		closedURL,
		mp.Meter(instrumentationName),
		otelslog.NewLogger(instrumentationName, otelslog.WithLoggerProvider(lp)),
	)

	wrapped := lambda.NewHandler(
		otellambda.InstrumentHandler(
			handler,
			otellambda.WithTracerProvider(tp),
			otellambda.WithFlusher(multiFlusher{tp, mp, lp}),
		),
	)

	errCtx := lambdacontext.NewContext(context.Background(), &lambdacontext.LambdaContext{
		AwsRequestID:       "req-err",
		InvokedFunctionArn: "arn:aws:lambda:us-east-1:123456789012:function:go-sample-function",
	})
	raw, err := wrapped.Invoke(errCtx, []byte("{}"))
	if err != nil {
		t.Fatalf("handler returned unexpected error: %v", err)
	}
	var resp events.LambdaFunctionURLResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected status 200, got %d", resp.StatusCode)
	}

	if got, ok := latestCounterValue(metricExp.snapshot(), "sample.lambda.invocations"); !ok || got != 1 {
		t.Fatalf("expected invocation count 1, got (%d, %v)", got, ok)
	}

	errorLogs := 0
	for _, rec := range logExp.snapshot() {
		if rec.Severity() >= otellog.SeverityError {
			errorLogs++
		}
	}
	if errorLogs < 2 {
		t.Fatalf("expected at least 2 error log records (S3 and HTTP failures), got %d", errorLogs)
	}
}

func TestMultiFlusherFlushesAllConcurrentlyAndJoinsErrors(t *testing.T) {
	errFirst := errors.New("first flush failed")
	errThird := errors.New("third flush failed")

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	// Both f1 and f3 must enter ForceFlush before either can exit, proving concurrent execution.
	f1Started := make(chan struct{})
	f3Started := make(chan struct{})

	f1 := &stubFlusher{
		err: errFirst,
		onFlush: func(ctx context.Context) {
			close(f1Started)
			select {
			case <-f3Started:
			case <-ctx.Done():
			}
		},
	}
	f2 := &stubFlusher{}
	f3 := &stubFlusher{
		err: errThird,
		onFlush: func(ctx context.Context) {
			close(f3Started)
			select {
			case <-f1Started:
			case <-ctx.Done():
			}
		},
	}

	err := (multiFlusher{f1, f2, nil, f3}).ForceFlush(ctx)
	if ctx.Err() != nil {
		t.Fatalf("flushers did not run concurrently: %v", ctx.Err())
	}
	if !f1.called.Load() || !f2.called.Load() || !f3.called.Load() {
		t.Fatalf("expected all non-nil flushers to be called: f1=%v f2=%v f3=%v", f1.called.Load(), f2.called.Load(), f3.called.Load())
	}
	if !errors.Is(err, errFirst) || !errors.Is(err, errThird) {
		t.Fatalf("expected joined error containing both failures, got: %v", err)
	}
}

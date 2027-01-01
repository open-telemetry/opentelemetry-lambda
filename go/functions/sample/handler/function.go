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
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"sync"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"go.opentelemetry.io/contrib/bridges/otelslog"
	lambdadetector "go.opentelemetry.io/contrib/detectors/aws/lambda"
	"go.opentelemetry.io/contrib/instrumentation/github.com/aws/aws-lambda-go/otellambda"
	"go.opentelemetry.io/contrib/instrumentation/github.com/aws/aws-lambda-go/otellambda/xrayconfig"
	"go.opentelemetry.io/contrib/instrumentation/github.com/aws/aws-sdk-go-v2/otelaws"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/contrib/propagators/aws/xray"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc"
	"go.opentelemetry.io/otel/metric"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	sdkresource "go.opentelemetry.io/otel/sdk/resource"
)

const (
	instrumentationName = "github.com/open-telemetry/opentelemetry-lambda/go/functions/sample"
	releaseAPIURL       = "https://api.github.com/repos/open-telemetry/opentelemetry-go/releases/latest"
)

type s3ListBucketsAPI interface {
	ListBuckets(ctx context.Context, params *s3.ListBucketsInput, optFns ...func(*s3.Options)) (*s3.ListBucketsOutput, error)
}

type multiFlusher []otellambda.Flusher

func (f multiFlusher) ForceFlush(ctx context.Context) error {
	errs := make([]error, len(f))
	var wg sync.WaitGroup
	for i, flusher := range f {
		if flusher == nil {
			continue
		}
		wg.Add(1)
		go func(idx int, fl otellambda.Flusher) {
			defer wg.Done()
			errs[idx] = fl.ForceFlush(ctx)
		}(i, flusher)
	}
	wg.Wait()
	return errors.Join(errs...)
}

func newLambdaResource(ctx context.Context) (*sdkresource.Resource, error) {
	detector := lambdadetector.NewResourceDetector()
	return detector.Detect(ctx)
}

func newMeterProvider(ctx context.Context, res *sdkresource.Resource) (*sdkmetric.MeterProvider, error) {
	exp, err := otlpmetricgrpc.New(ctx, otlpmetricgrpc.WithInsecure())
	if err != nil {
		return nil, err
	}

	opts := []sdkmetric.Option{
		sdkmetric.WithReader(sdkmetric.NewPeriodicReader(exp)),
	}
	if res != nil {
		opts = append(opts, sdkmetric.WithResource(res))
	}
	return sdkmetric.NewMeterProvider(opts...), nil
}

func newLoggerProvider(ctx context.Context, res *sdkresource.Resource) (*sdklog.LoggerProvider, error) {
	exp, err := otlploggrpc.New(ctx, otlploggrpc.WithInsecure())
	if err != nil {
		return nil, err
	}

	opts := []sdklog.LoggerProviderOption{
		sdklog.WithProcessor(sdklog.NewBatchProcessor(exp)),
	}
	if res != nil {
		opts = append(opts, sdklog.WithResource(res))
	}
	return sdklog.NewLoggerProvider(opts...), nil
}

func newLambdaHandler(
	s3Client s3ListBucketsAPI,
	httpClient *http.Client,
	releaseURL string,
	meter metric.Meter,
	logger *slog.Logger,
) func(ctx context.Context) (interface{}, error) {
	invocations, err := meter.Int64Counter(
		"sample.lambda.invocations",
		metric.WithDescription("Number of sample Lambda invocations"),
		metric.WithUnit("{invocation}"),
	)
	if err != nil {
		logger.Error("Failed to create invocation counter", "error", err)
	}

	return func(ctx context.Context) (interface{}, error) {
		if invocations != nil {
			invocations.Add(ctx, 1)
		}
		logger.InfoContext(ctx, "Handling Lambda invocation")

		input := &s3.ListBucketsInput{}
		result, err := s3Client.ListBuckets(ctx, input)
		if err != nil {
			logger.ErrorContext(ctx, "Failed to retrieve S3 buckets", "error", err)
		} else if result != nil {
			logger.InfoContext(ctx, "Retrieved S3 buckets", "bucket.count", len(result.Buckets))
			for _, bucket := range result.Buckets {
				if bucket.Name != nil && bucket.CreationDate != nil {
					logger.InfoContext(
						ctx,
						"Found S3 bucket",
						"bucket.name", *bucket.Name,
						"bucket.creation_date", bucket.CreationDate.Format("2006-01-02 15:04:05 Monday"),
					)
				}
			}
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, releaseURL, nil)
		if err != nil {
			logger.ErrorContext(ctx, "Failed to create HTTP request", "error", err)
		} else {
			res, err := httpClient.Do(req)
			if err != nil {
				logger.ErrorContext(ctx, "Failed to make HTTP request", "error", err)
			} else if res != nil {
				defer func(body io.ReadCloser) {
					if closeErr := body.Close(); closeErr != nil {
						logger.ErrorContext(ctx, "Failed to close HTTP response body", "error", closeErr)
					}
				}(res.Body)

				var data map[string]interface{}
				if err := json.NewDecoder(res.Body).Decode(&data); err != nil {
					logger.ErrorContext(ctx, "Failed to read HTTP response body", "error", err)
				} else {
					logger.InfoContext(ctx, "Retrieved latest OpenTelemetry Go release", "release.name", data["name"])
				}
			}
		}

		return events.LambdaFunctionURLResponse{
			StatusCode: http.StatusOK,
			Body:       os.Getenv("_X_AMZN_TRACE_ID"),
		}, nil
	}
}

func lambdaHandler(ctx context.Context) func(ctx context.Context) (interface{}, error) {
	// Initialize AWS config.
	cfg, err := awsconfig.LoadDefaultConfig(ctx)
	if err != nil {
		panic("configuration error, " + err.Error())
	}

	// Instrument all AWS clients.
	otelaws.AppendMiddlewares(&cfg.APIOptions)
	// Create an instrumented S3 client from the config.
	s3Client := s3.NewFromConfig(cfg)

	// Create an instrumented HTTP client.
	httpClient := &http.Client{
		Transport: otelhttp.NewTransport(
			http.DefaultTransport,
		),
   }

	meter := otel.Meter(instrumentationName)
	logger := otelslog.NewLogger(instrumentationName)

	return newLambdaHandler(s3Client, httpClient, releaseAPIURL, meter, logger)
}

func main() {
	ctx := context.Background()

	tp, err := xrayconfig.NewTracerProvider(ctx)
	if err != nil {
		fmt.Printf("error creating tracer provider: %v\n", err)
	}
	if tp != nil {
		defer func(ctx context.Context) {
			if err := tp.Shutdown(ctx); err != nil {
				fmt.Printf("error shutting down tracer provider: %v\n", err)
			}
		}(ctx)
		otel.SetTracerProvider(tp)
	}

	res, err := newLambdaResource(ctx)
	if err != nil {
		fmt.Printf("error detecting lambda resource: %v\n", err)
	}

	mp, err := newMeterProvider(ctx, res)
	if err != nil {
		fmt.Printf("error creating meter provider: %v\n", err)
	}
	if mp != nil {
		defer func(ctx context.Context) {
			if err := mp.Shutdown(ctx); err != nil {
				fmt.Printf("error shutting down meter provider: %v\n", err)
			}
		}(ctx)
		otel.SetMeterProvider(mp)
	}

	lp, err := newLoggerProvider(ctx, res)
	if err != nil {
		fmt.Printf("error creating logger provider: %v\n", err)
	}
	if lp != nil {
		defer func(ctx context.Context) {
			if err := lp.Shutdown(ctx); err != nil {
				fmt.Printf("error shutting down logger provider: %v\n", err)
			}
		}(ctx)
		otel.SetLoggerProvider(lp)
	}

	otel.SetTextMapPropagator(xray.Propagator{})

	flushers := make(multiFlusher, 0, 3)
	if tp != nil {
		flushers = append(flushers, tp)
	}
	if mp != nil {
		flushers = append(flushers, mp)
	}
	if lp != nil {
		flushers = append(flushers, lp)
	}

	var opts []otellambda.Option
	if tp != nil {
		opts = xrayconfig.WithRecommendedOptions(tp)
	} else {
		opts = []otellambda.Option{
			xrayconfig.WithEventToCarrier(),
			xrayconfig.WithPropagator(),
		}
	}
	opts = append(opts, otellambda.WithFlusher(flushers))

	lambda.Start(otellambda.InstrumentHandler(lambdaHandler(ctx), opts...))
}

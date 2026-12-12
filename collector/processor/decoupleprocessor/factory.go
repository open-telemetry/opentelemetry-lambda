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

package decoupleprocessor // import "github.com/open-telemetry/opentelemetry-lambda/collector/processor/decoupleprocessor"

import (
	"context"
	"errors"

	"go.opentelemetry.io/collector/component"
	"go.opentelemetry.io/collector/consumer"
	"go.opentelemetry.io/collector/processor"
	"go.opentelemetry.io/collector/processor/processorhelper"

	"github.com/open-telemetry/opentelemetry-lambda/collector/processor/decoupleprocessor/internal/metadata"
)

var (
	Type                  = metadata.Type
	errConfigNotDecouple  = errors.New("config was not a decouple processor config")
	processorCapabilities = consumer.Capabilities{MutatesData: false}
)

func NewFactory() processor.Factory {
	return processor.NewFactory(
		Type,
		createDefaultConfig,
		processor.WithTraces(createTracesProcessor, metadata.TracesStability),
		processor.WithMetrics(createMetricsProcessor, metadata.MetricsStability),
		processor.WithLogs(createLogsProcessor, metadata.LogsStability),
	)
}

func createDefaultConfig() component.Config {
	return &Config{
		MaxQueueSize: 200,
	}
}

func createTracesProcessor(ctx context.Context, params processor.Settings, rConf component.Config, next consumer.Traces) (processor.Traces, error) {
	cfg, ok := rConf.(*Config)
	if !ok {
		return nil, errConfigNotDecouple
	}

	dp, err := newDecoupleTracesProcessor(cfg, next, params)
	if err != nil {
		return nil, err
	}
	return processorhelper.NewTraces(
		ctx,
		params,
		cfg,
		next,
		dp.processTraces,
		processorhelper.WithCapabilities(processorCapabilities),
		processorhelper.WithShutdown(dp.shutdown),
	)
}

func createMetricsProcessor(ctx context.Context, params processor.Settings, rConf component.Config, next consumer.Metrics) (processor.Metrics, error) {
	cfg, ok := rConf.(*Config)
	if !ok {
		return nil, errConfigNotDecouple
	}
	dp, err := newDecoupleMetricsProcessor(cfg, next, params)
	if err != nil {
		return nil, err
	}

	return processorhelper.NewMetrics(
		ctx,
		params,
		cfg,
		next,
		dp.processMetrics,
		processorhelper.WithCapabilities(processorCapabilities),
		processorhelper.WithShutdown(dp.shutdown),
	)
}

func createLogsProcessor(ctx context.Context, params processor.Settings, rConf component.Config, next consumer.Logs) (processor.Logs, error) {
	cfg, ok := rConf.(*Config)
	if !ok {
		return nil, errConfigNotDecouple
	}
	dp, err := newDecoupleLogsProcessor(cfg, next, params)
	if err != nil {
		return nil, err
	}

	return processorhelper.NewLogs(
		ctx,
		params,
		cfg,
		next,
		dp.processLogs,
		processorhelper.WithCapabilities(processorCapabilities),
		processorhelper.WithShutdown(dp.shutdown),
	)
}

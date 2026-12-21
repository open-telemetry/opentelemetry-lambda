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
	"errors"

	"go.opentelemetry.io/collector/component"
	"go.opentelemetry.io/collector/consumer"
	"go.opentelemetry.io/collector/receiver"

	"github.com/open-telemetry/opentelemetry-lambda/collector/receiver/telemetryapireceiver/internal/metadata"
	"github.com/open-telemetry/opentelemetry-lambda/collector/receiver/telemetryapireceiver/internal/sharedcomponent"
)

const (
	platform  = "platform"
	function  = "function"
	extension = "extension"
)

var (
	Type                       = metadata.Type
	errConfigNotTelemetryAPI   = errors.New("config was not a Telemetry API receiver config")
	errNotTelemetryAPIReceiver = errors.New("shared component was not a Telemetry API receiver")
)

// NewFactory creates a new receiver factory
func NewFactory() receiver.Factory {
	return newFactory("")
}

// NewFactoryWithExtensionID creates the Lambda-specific Telemetry API receiver factory.
func NewFactoryWithExtensionID(extensionID string) receiver.Factory {
	return newFactory(extensionID)
}

func newFactory(extensionID string) receiver.Factory {
	return receiver.NewFactory(
		Type,
		createDefaultConfig,
		receiver.WithTraces(func(ctx context.Context, params receiver.Settings, cfg component.Config, next consumer.Traces) (receiver.Traces, error) {
			return createTracesReceiver(ctx, params, cfg, next, extensionID)
		}, metadata.TracesStability),
		receiver.WithMetrics(func(ctx context.Context, params receiver.Settings, cfg component.Config, next consumer.Metrics) (receiver.Metrics, error) {
			return createMetricsReceiver(ctx, params, cfg, next, extensionID)
		}, metadata.MetricsStability),
		receiver.WithLogs(func(ctx context.Context, params receiver.Settings, cfg component.Config, next consumer.Logs) (receiver.Logs, error) {
			return createLogsReceiver(ctx, params, cfg, next, extensionID)
		}, metadata.LogsStability),
	)
}

func createTracesReceiver(ctx context.Context, params receiver.Settings, rConf component.Config, next consumer.Traces, extensionID string) (receiver.Traces, error) {
	cfg, ok := rConf.(*Config)
	if !ok {
		return nil, errConfigNotTelemetryAPI
	}
	if err := validateReceiverConfig(cfg); err != nil {
		return nil, err
	}
	r := receivers.GetOrAdd(cfg, func() component.Component {
		t, _ := newTelemetryAPIReceiver(cfg, params)
		t.extensionID = extensionID
		return t
	})
	tr, err := unwrapTelemetryAPIReceiver(r)
	if err != nil {
		return nil, err
	}
	tr.registerTracesConsumer(next)
	return r, nil
}

func createMetricsReceiver(ctx context.Context, params receiver.Settings, rConf component.Config, next consumer.Metrics, extensionID string) (receiver.Metrics, error) {
	cfg, ok := rConf.(*Config)
	if !ok {
		return nil, errConfigNotTelemetryAPI
	}
	if err := validateReceiverConfig(cfg); err != nil {
		return nil, err
	}
	r := receivers.GetOrAdd(cfg, func() component.Component {
		t, _ := newTelemetryAPIReceiver(cfg, params)
		t.extensionID = extensionID
		return t
	})
	mr, err := unwrapTelemetryAPIReceiver(r)
	if err != nil {
		return nil, err
	}
	mr.registerMetricsConsumer(next)
	return r, nil
}

func createLogsReceiver(ctx context.Context, params receiver.Settings, rConf component.Config, next consumer.Logs, extensionID string) (receiver.Logs, error) {
	cfg, ok := rConf.(*Config)
	if !ok {
		return nil, errConfigNotTelemetryAPI
	}
	if err := validateReceiverConfig(cfg); err != nil {
		return nil, err
	}
	r := receivers.GetOrAdd(cfg, func() component.Component {
		t, _ := newTelemetryAPIReceiver(cfg, params)
		t.extensionID = extensionID
		return t
	})
	lr, err := unwrapTelemetryAPIReceiver(r)
	if err != nil {
		return nil, err
	}
	lr.registerLogsConsumer(next)
	return r, nil
}

func unwrapTelemetryAPIReceiver(r *sharedcomponent.SharedComponent) (*telemetryAPIReceiver, error) {
	t, ok := r.Unwrap().(*telemetryAPIReceiver)
	if !ok {
		return nil, errNotTelemetryAPIReceiver
	}
	return t, nil
}

var receivers = sharedcomponent.NewSharedComponents()

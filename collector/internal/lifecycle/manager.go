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

package lifecycle // import "github.com/open-telemetry/opentelemetry-lambda/collector/internal/lifecycle"

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"syscall"
	"time"

	"go.uber.org/multierr"
	"go.uber.org/zap"

	"github.com/open-telemetry/opentelemetry-lambda/collector/extension/awslambdaextension"
	"github.com/open-telemetry/opentelemetry-lambda/collector/extension/awslambdaextension/extensionapi"
	"github.com/open-telemetry/opentelemetry-lambda/collector/extension/awslambdaextension/telemetryapi"
)

const skipRuntimeDoneWaitEnvVar = "OPENTELEMETRY_EXTENSION_SKIP_RUNTIME_DONE_WAIT"

type collectorWrapper interface {
	Start(ctx context.Context) error
	Stop() error
}

// Manager handles the Lambda lifecycle events and forwards them to its listeners.
type Manager struct {
	startTime          time.Time
	collector          collectorWrapper
	logger             *zap.Logger
	extensionClient    *extensionapi.Client
	listener           *telemetryapi.Listener
	lifecycleListeners []awslambdaextension.Listener
	wg                 sync.WaitGroup
}

func NewManager(
	ctx context.Context,
	logger *zap.Logger,
	collector collectorWrapper,
	startTime time.Time,
	extensionID string,
	enableListener bool,
) (context.Context, *Manager) {
	ctx, cancel := context.WithCancel(ctx)

	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		s := <-sigs
		cancel()
		logger.Info("received signal", zap.String("signal", s.String()))
	}()

	var listener *telemetryapi.Listener
	if enableListener && !skipRuntimeDoneWait() {
		listener = telemetryapi.NewListener(logger)
		addr, err := listener.Start()
		if err != nil {
			logger.Fatal("Cannot start Telemetry API Listener", zap.Error(err))
		}

		telemetryClient := telemetryapi.NewClient(logger)
		_, err = telemetryClient.Subscribe(ctx, []telemetryapi.EventType{telemetryapi.Platform}, extensionID, addr)
		if err != nil {
			logger.Fatal("Cannot register Telemetry API client", zap.Error(err))
		}
	}

	lm := &Manager{
		logger:          logger.Named("lifecycle.manager"),
		extensionClient: extensionapi.NewClient(logger, extensionID),
		listener:        listener,
		startTime:       startTime,
		collector:       collector,
	}

	return ctx, lm
}

func (lm *Manager) Run(ctx context.Context) error {
	if err := lm.collector.Start(ctx); err != nil {
		lm.logger.Warn("Failed to start the extension", zap.Error(err))
		if _, initErr := lm.extensionClient.InitError(ctx, fmt.Sprintf("failed to start the collector: %v", err)); initErr != nil {
			return multierr.Combine(err, initErr)
		}
		return err
	}

	lm.logger.Info("OpenTelemetry Lambda extension startup complete", zap.Duration("startup_duration", time.Since(lm.startTime)))

	lm.wg.Add(1)
	go func() {
		if err := lm.processEvents(ctx); err != nil {
			lm.logger.Warn("Failed to process events", zap.Error(err))
		}
	}()
	lm.wg.Wait()
	return nil
}

func (lm *Manager) processEvents(ctx context.Context) error {
	defer lm.wg.Done()

	for {
		select {
		case <-ctx.Done():
			return nil
		default:
			lm.logger.Debug("Waiting for event...")
			res, err := lm.extensionClient.NextEvent(ctx)
			if err != nil {
				lm.logger.Warn("error waiting for extension event", zap.Error(err))
				if _, exitErr := lm.extensionClient.ExitError(ctx, fmt.Sprintf("error waiting for extension event: %v", err)); exitErr != nil {
					return multierr.Combine(err, exitErr)
				}
				return err
			}

			lm.logger.Debug("Received ", zap.Any("event :", res))
			switch res.EventType {
			case extensionapi.Shutdown:
				// Exit if we receive a SHUTDOWN event
				lm.logger.Info("Received SHUTDOWN event")
				lm.notifyEnvironmentShutdown()
				if lm.listener != nil {
					lm.listener.Shutdown()
				}
				err = lm.collector.Stop()
				if err != nil {
					if _, exitErr := lm.extensionClient.ExitError(ctx, fmt.Sprintf("error stopping collector: %v", err)); exitErr != nil {
						return multierr.Combine(err, exitErr)
					}
				}
				return err
			case extensionapi.Invoke:
				lm.notifyFunctionInvoked()

				if lm.listener != nil {
					err = lm.listener.Wait(ctx, res.RequestID)
					if err != nil {
						lm.logger.Error("problem waiting for platform.runtimeDone event", zap.Error(err), zap.String("requestID", res.RequestID))
					}
				}

				// Check other components are ready before allowing the freezing of the environment.
				lm.notifyFunctionFinished()
			}
		}
	}
}

func (lm *Manager) notifyFunctionInvoked() {
	for _, listener := range lm.lifecycleListeners {
		listener.FunctionInvoked()
	}
}

func (lm *Manager) notifyFunctionFinished() {
	for _, listener := range lm.lifecycleListeners {
		listener.FunctionFinished()
	}
}

func (lm *Manager) notifyEnvironmentShutdown() {
	for _, listener := range lm.lifecycleListeners {
		listener.EnvironmentShutdown()
	}
}

func (lm *Manager) AddListener(listener awslambdaextension.Listener) {
	lm.lifecycleListeners = append(lm.lifecycleListeners, listener)
}

// skipRuntimeDoneWait reports whether the extension should skip waiting for
// the platform.runtimeDone event on each invocation.
func skipRuntimeDoneWait() bool {
	skip, err := strconv.ParseBool(os.Getenv(skipRuntimeDoneWaitEnvVar))
	return err == nil && skip
}

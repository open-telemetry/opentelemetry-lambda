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

package collector // import "github.com/open-telemetry/opentelemetry-lambda/collector/internal/collector"

import (
	"context"
	"fmt"
	"os"

	"github.com/open-telemetry/opentelemetry-collector-contrib/confmap/provider/s3provider"
	"github.com/open-telemetry/opentelemetry-collector-contrib/confmap/provider/secretsmanagerprovider"
	"go.opentelemetry.io/collector/component"
	"go.opentelemetry.io/collector/confmap"
	"go.opentelemetry.io/collector/confmap/provider/envprovider"
	"go.opentelemetry.io/collector/confmap/provider/fileprovider"
	"go.opentelemetry.io/collector/confmap/provider/httpprovider"
	"go.opentelemetry.io/collector/confmap/provider/httpsprovider"
	"go.opentelemetry.io/collector/confmap/provider/yamlprovider"
	"go.opentelemetry.io/collector/otelcol"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"github.com/open-telemetry/opentelemetry-lambda/collector/confmap/converter/disablequeuedretryconverter"
	"github.com/open-telemetry/opentelemetry-lambda/collector/confmap/provider/awslambdaprovider"
	"github.com/open-telemetry/opentelemetry-lambda/collector/internal/logging"
)

// Collector runs a single otelcol as a go routine within the
// same process as the executor.
type Collector struct {
	factories otelcol.Factories
	svc       *otelcol.Collector
	appDone   chan struct{}
	logger    *zap.Logger
	coreFunc  func(zapcore.LevelEnabler) zapcore.Core
	version   string
	cfgProSet otelcol.ConfigProviderSettings
	stopped   bool
}

func getConfig(logger *zap.Logger) string {
	val, ex := os.LookupEnv("OPENTELEMETRY_COLLECTOR_CONFIG_URI")
	if ex {
		logger.Info("Using config URI from environment variable", zap.String("uri", val))
		return val
	}

	// The name of the environment variable was changed
	// This is the old name, kept for backwards compatibility
	oldVal, oldEx := os.LookupEnv("OPENTELEMETRY_COLLECTOR_CONFIG_FILE")
	if oldEx {
		logger.Info("Using config URI from deprecated environment variable", zap.String("uri", oldVal))
		logger.Warn("The OPENTELEMETRY_COLLECTOR_CONFIG_FILE environment variable is deprecated. Please use OPENTELEMETRY_COLLECTOR_CONFIG_URI instead.")
		return oldVal
	}

	// If neither environment variable is set, use the default
	defaultVal := "/opt/collector-config/config.yaml"
	logger.Info("Using default config URI", zap.String("uri", defaultVal))
	return defaultVal
}

// Config holds the Collector settings and the Lambda registration they use.
type Config struct {
	ExtensionID    string
	Settings       otelcol.ConfigProviderSettings
	EnableListener bool
}

// NewConfig registers the Lambda extension before component factories are built.
func NewConfig(ctx context.Context, logger *zap.Logger) (Config, error) {
	lambda := awslambdaprovider.NewFactory()
	// Resolve only registration at startup. Loading the user configuration here
	// would fetch remote configuration twice and install duplicate watchers.
	startup, err := confmap.NewResolver(confmap.ResolverSettings{
		URIs:              []string{"awslambda:registration"},
		ProviderFactories: []confmap.ProviderFactory{lambda},
		ProviderSettings:  confmap.ProviderSettings{Logger: logger},
	})
	if err != nil {
		return Config{}, err
	}
	_, err = startup.Resolve(ctx)
	shutdownErr := startup.Shutdown(ctx)
	if err != nil {
		return Config{}, err
	}
	if shutdownErr != nil {
		return Config{}, shutdownErr
	}
	extensionID, enableListener := lambda.Registration()
	l := logger.Named("NewCollector")
	cfgSet := otelcol.ConfigProviderSettings{
		ResolverSettings: confmap.ResolverSettings{
			URIs: []string{getConfig(l)},
			ProviderFactories: []confmap.ProviderFactory{
				fileprovider.NewFactory(),
				envprovider.NewFactory(),
				yamlprovider.NewFactory(),
				httpsprovider.NewFactory(),
				httpprovider.NewFactory(),
				s3provider.NewFactory(),
				secretsmanagerprovider.NewFactory(),
				lambda,
			},
			ConverterFactories: []confmap.ConverterFactory{
				disablequeuedretryconverter.NewFactory(),
			},
		},
	}

	return Config{ExtensionID: extensionID, EnableListener: enableListener, Settings: cfgSet}, nil
}

func NewCollector(logger *zap.Logger, factories otelcol.Factories, version string, cfgSet otelcol.ConfigProviderSettings) *Collector {
	col := &Collector{
		factories: factories,
		cfgProSet: cfgSet,
		logger:    logger,
		version:   version,
		coreFunc:  logging.NewCore,
	}
	return col
}

func (c *Collector) Start(ctx context.Context) error {
	params := otelcol.CollectorSettings{
		BuildInfo: component.BuildInfo{
			Command:     "otelcol-lambda",
			Description: "Lambda Collector",
			Version:     c.version,
		},
		ConfigProviderSettings: c.cfgProSet,
		Factories: func() (otelcol.Factories, error) {
			return c.factories, nil
		},
		LoggingOptions: []zap.Option{zap.WrapCore(func(collectorCore zapcore.Core) zapcore.Core {
			return c.coreFunc(collectorCore)
		})},
	}
	var err error
	c.svc, err = otelcol.NewCollector(params)
	if err != nil {
		return err
	}

	c.appDone = make(chan struct{})

	var appErr error
	go func() {
		defer close(c.appDone)
		appErr = c.svc.Run(ctx)
	}()

	for {
		state := c.svc.GetState()
		switch state {
		case otelcol.StateStarting:
			// NoOp
		case otelcol.StateRunning:
			return nil
		default:
			// The collector sets this state before Run returns. Wait for Run so its
			// error, most likely an invalid collector configuration, is not lost.
			<-c.appDone
			if appErr != nil {
				return appErr
			}
			return fmt.Errorf("unable to start, otelcol state is %s", state.String())
		}
	}
}

func (c *Collector) Stop() error {
	if !c.stopped {
		c.stopped = true
		c.svc.Shutdown()
	}
	<-c.appDone
	return nil
}

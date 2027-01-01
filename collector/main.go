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
	"flag"
	"fmt"
	"time"

	"go.uber.org/zap"

	"github.com/open-telemetry/opentelemetry-lambda/collector/confmap/provider/awslambdaprovider"
	"github.com/open-telemetry/opentelemetry-lambda/collector/extension/awslambdaextension"
	"github.com/open-telemetry/opentelemetry-lambda/collector/internal/collector"
	"github.com/open-telemetry/opentelemetry-lambda/collector/internal/logging"
	"github.com/open-telemetry/opentelemetry-lambda/collector/lambdacomponents"
)

var (
	// Version variable will be replaced at link time after `make` has been run.
	Version = "latest"

	// GitHash variable will be replaced at link time after `make` has been run.
	GitHash = "<NOT PROPERLY GENERATED>"
)

func main() {
	versionFlag := flag.Bool("v", false, "prints version information")
	flag.Parse()
	if *versionFlag {
		fmt.Println(Version)
		return
	}

	logger := logging.NewLogger()
	if err := configureFeatureGates(); err != nil {
		logger.Fatal("Invalid OTEL_LAMBDA_FEATUREGATES", zap.Error(err))
	}

	startTime := time.Now()
	logger.Info("Launching OpenTelemetry Lambda extension", zap.String("version", Version))

	ctx := context.Background()
	_, extensionID, enableListener := awslambdaprovider.Register(ctx, logger)

	factories, err := lambdacomponents.Components(extensionID)
	if err != nil {
		logger.Fatal("Cannot create components", zap.Error(err))
	}
	lambdaCollector := collector.NewCollector(logger, factories, Version)

	ctx, lm := awslambdaextension.NewManager(ctx, logger, lambdaCollector, startTime, extensionID, enableListener)

	// Set the new lifecycle manager as the lifecycle notifier for all other components.
	awslambdaextension.SetNotifier(lm)

	// Will block until shutdown event is received or cancelled via the context.
	logger.Info("done", zap.Error(lm.Run(ctx)))
}

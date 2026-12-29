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

// Package internal holds the Lambda setup that the awslambdaprovider confmap
// provider will use to supply config options.
package internal // import "github.com/open-telemetry/opentelemetry-lambda/collector/confmap/provider/awslambdaprovider/internal"

import (
	"context"
	"os"
	"path/filepath"

	"go.uber.org/zap"

	"github.com/open-telemetry/opentelemetry-lambda/collector/extension/awslambdaextension/extensionapi"
)

const accountIDSymlinkPath = "/tmp/.otel-aws-account-id"

var extensionName = filepath.Base(os.Args[0]) // extension name has to match the filename

// Register registers the extension with the Lambda Extensions API for the
// events the init type needs and writes the account ID symlink. It returns the
// account ID, the extension ID and whether the Telemetry API listener should
// run, which is not the case for Lambda Managed Instances.
func Register(ctx context.Context, logger *zap.Logger) (accountID, extensionID string, enableListener bool) {
	enableListener = InitTypeFromEnv(InitTypeEnvVar) != LambdaManagedInstances

	extensionEvents := []extensionapi.EventType{extensionapi.Shutdown}
	if enableListener {
		extensionEvents = []extensionapi.EventType{extensionapi.Invoke, extensionapi.Shutdown}
	}

	res, err := extensionapi.NewClient(logger, "").Register(ctx, extensionName, extensionEvents)
	if err != nil {
		logger.Fatal("Cannot register extension", zap.Error(err))
	}

	writeAccountIDSymlink(logger, res.AccountID)

	return res.AccountID, res.ExtensionID, enableListener
}

func writeAccountIDSymlink(logger *zap.Logger, accountID string) {
	if accountID == "" {
		return
	}
	// Remove any stale symlink from a previous execution environment reuse.
	_ = os.Remove(accountIDSymlinkPath)
	if err := os.Symlink(accountID, accountIDSymlinkPath); err != nil {
		logger.Warn("Failed to create account ID symlink", zap.Error(err))
	}
}

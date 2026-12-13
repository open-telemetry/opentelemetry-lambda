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

package telemetryapi

import (
	"context"
	"os"
	"path/filepath"

	"go.uber.org/zap"

	"github.com/open-telemetry/opentelemetry-lambda/collector/internal/extensionapi"
	"github.com/open-telemetry/opentelemetry-lambda/collector/lambdalifecycle"
)

const accountIDSymlinkPath = "/tmp/.otel-aws-account-id"

var (
	extensionName = filepath.Base(os.Args[0]) // extension name has to match the filename
)

// Register registers the extension with the Lambda Extensions API for the
// events that initType needs, and writes the account ID symlink. It returns
// the registered client and the registration response.
func Register(ctx context.Context, logger *zap.Logger, initType lambdalifecycle.InitType) (*extensionapi.Client, *extensionapi.RegisterResponse, error) {
	var extensionEvents []extensionapi.EventType
	if initType == lambdalifecycle.LambdaManagedInstances {
		extensionEvents = []extensionapi.EventType{extensionapi.Shutdown}
	} else {
		extensionEvents = []extensionapi.EventType{extensionapi.Invoke, extensionapi.Shutdown}
	}

	extensionClient := extensionapi.NewClient(logger, os.Getenv("AWS_LAMBDA_RUNTIME_API"), extensionEvents)
	res, err := extensionClient.Register(ctx, extensionName)
	if err != nil {
		return nil, nil, err
	}

	writeAccountIDSymlink(logger, res.AccountID)

	return extensionClient, res, nil
}

func writeAccountIDSymlink(logger *zap.Logger, accountID string) {
	if accountID == "" {
		return
	}
	// Remove any stale symlink from a previous execution environment reuse.
	os.Remove(accountIDSymlinkPath)
	if err := os.Symlink(accountID, accountIDSymlinkPath); err != nil {
		logger.Warn("Failed to create account ID symlink", zap.Error(err))
	}
}

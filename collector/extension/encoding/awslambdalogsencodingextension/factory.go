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

package awslambdalogsencodingextension // import "github.com/open-telemetry/opentelemetry-lambda/collector/extension/encoding/awslambdalogsencodingextension"

import (
	"context"
	"errors"
	"fmt"

	"go.opentelemetry.io/collector/component"
	"go.opentelemetry.io/collector/extension"

	"github.com/open-telemetry/opentelemetry-lambda/collector/extension/encoding/awslambdalogsencodingextension/internal/metadata"
)

var errConfigNotAWSLambdaLogsEncoding = errors.New("config was not an AWS Lambda logs encoding extension config")

// NewFactory creates a factory for the AWS Lambda logs encoding extension.
func NewFactory() extension.Factory {
	return extension.NewFactory(
		metadata.Type,
		createDefaultConfig,
		createExtension,
		metadata.ExtensionStability,
	)
}

func createExtension(ctx context.Context, settings extension.Settings, cfg component.Config) (extension.Extension, error) {
	c, ok := cfg.(*Config)
	if !ok {
		return nil, errConfigNotAWSLambdaLogsEncoding
	}
	if c.FallbackObjectEncoder == settings.ID {
		return nil, fmt.Errorf("fallback_object_encoder cannot be the extension itself: %q", settings.ID)
	}
	if c.FallbackStringEncoder != (component.ID{}) && c.FallbackStringEncoder == settings.ID {
		return nil, fmt.Errorf("fallback_string_encoder cannot be the extension itself: %q", settings.ID)
	}
	return newExtension(ctx, c, settings)
}

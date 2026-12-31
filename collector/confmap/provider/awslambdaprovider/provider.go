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

package awslambdaprovider // import "github.com/open-telemetry/opentelemetry-lambda/collector/confmap/provider/awslambdaprovider"

import (
	"context"
	"fmt"

	"go.opentelemetry.io/collector/confmap"
	"go.uber.org/zap"
)

// Factory shares the startup registration with providers created on reload.
type Factory struct{ accountID string }

// NewFactory creates the Lambda configuration provider factory.
func NewFactory() *Factory {
	return &Factory{}
}

// Register registers the extension at startup, before the first call to Create.
func (f *Factory) Register(ctx context.Context, logger *zap.Logger) (extensionID string, enableListener bool) {
	f.accountID, extensionID, enableListener = Register(ctx, logger)
	return extensionID, enableListener
}

// Create reuses the account ID without registering another extension.
func (f *Factory) Create(confmap.ProviderSettings) confmap.Provider {
	return &provider{accountID: f.accountID}
}

type provider struct{ accountID string }

func (*provider) Scheme() string { return "awslambda" }

func (p *provider) Retrieve(_ context.Context, uri string, _ confmap.WatcherFunc) (*confmap.Retrieved, error) {
	if uri != "awslambda:extensionAPI" {
		return nil, fmt.Errorf("unsupported awslambda URI %q", uri)
	}
	if p.accountID == "" {
		return nil, fmt.Errorf("extension registration did not return an account ID")
	}
	return confmap.NewRetrieved(p.accountID)
}

func (*provider) Shutdown(context.Context) error { return nil }

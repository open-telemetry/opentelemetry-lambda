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
	"sync"

	"go.opentelemetry.io/collector/confmap"
	"go.uber.org/zap"
)

// Factory shares the startup registration with providers created on reload.
type Factory struct {
	accountID, extensionID string
	once                   sync.Once
	enableListener         bool
}

// NewFactory creates the Lambda configuration provider factory.
func NewFactory() *Factory {
	return &Factory{}
}

// Registration returns the lifecycle settings after the startup URI has resolved.
func (f *Factory) Registration() (string, bool) {
	return f.extensionID, f.enableListener
}

// Create shares registration across startup and subsequent configuration loads.
func (f *Factory) Create(settings confmap.ProviderSettings) confmap.Provider {
	return &provider{factory: f, logger: settings.Logger}
}

type provider struct {
	factory *Factory
	logger  *zap.Logger
}

func (*provider) Scheme() string { return "awslambda" }

func (p *provider) Retrieve(ctx context.Context, uri string, _ confmap.WatcherFunc) (*confmap.Retrieved, error) {
	if uri != "awslambda:extensionAPI" && uri != "awslambda:registration" {
		return nil, fmt.Errorf("unsupported awslambda URI %q", uri)
	}
	f := p.factory
	f.once.Do(func() {
		f.accountID, f.extensionID, f.enableListener = Register(ctx, p.logger)
	})
	if uri == "awslambda:registration" {
		// Keep the extension ID out of user configuration.
		return confmap.NewRetrieved(map[string]any{})
	}
	if f.accountID == "" {
		return nil, fmt.Errorf("extension registration did not return an account ID")
	}
	return confmap.NewRetrieved(f.accountID)
}

func (*provider) Shutdown(context.Context) error { return nil }

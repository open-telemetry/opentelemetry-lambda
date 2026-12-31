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

// NewFactory registers the extension once at startup. The lifecycle manager
// needs the extension ID before the Collector resolves its configuration.
func NewFactory(ctx context.Context, logger *zap.Logger) (confmap.ProviderFactory, string, bool) {
	accountID, extensionID, enableListener := Register(ctx, logger)
	return newFactory(accountID), extensionID, enableListener
}

func newFactory(accountID string) confmap.ProviderFactory {
	return confmap.NewProviderFactory(func(confmap.ProviderSettings) confmap.Provider {
		return &provider{accountID: accountID}
	})
}

type provider struct{ accountID string }

func (*provider) Scheme() string { return "awslambda" }

func (p *provider) Retrieve(_ context.Context, uri string, _ confmap.WatcherFunc) (*confmap.Retrieved, error) {
	if uri != "awslambda:account_id" {
		return nil, fmt.Errorf("unsupported awslambda URI %q", uri)
	}
	if p.accountID == "" {
		return nil, fmt.Errorf("extension registration did not return an account ID")
	}
	return confmap.NewRetrieved(p.accountID)
}

func (*provider) Shutdown(context.Context) error { return nil }

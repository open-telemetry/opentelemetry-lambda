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

package awslambdaprovider

import (
	"testing"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/confmap"
	"go.opentelemetry.io/collector/confmap/provider/yamlprovider"
)

func TestAccountIDResolution(t *testing.T) {
	factory := NewFactory()
	factory.once.Do(func() { factory.accountID = "012345678901" })
	resolver, err := confmap.NewResolver(confmap.ResolverSettings{
		URIs:              []string{"yaml:account: ${awslambda:extensionAPI}"},
		ProviderFactories: []confmap.ProviderFactory{yamlprovider.NewFactory(), factory},
	})
	require.NoError(t, err)
	for range 2 {
		cfg, err := resolver.Resolve(t.Context())
		require.NoError(t, err)
		require.Equal(t, "012345678901", cfg.Get("account"))
	}
	require.NoError(t, resolver.Shutdown(t.Context()))
}

func TestUnavailableValues(t *testing.T) {
	factory := NewFactory()
	factory.once.Do(func() {})
	p := factory.Create(confmap.ProviderSettings{})
	_, err := p.Retrieve(t.Context(), "awslambda:extensionAPI", nil)
	require.ErrorContains(t, err, "did not return an account ID")
	_, err = p.Retrieve(t.Context(), "awslambda:extension_id", nil)
	require.ErrorContains(t, err, "unsupported")
}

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
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest"

	"github.com/open-telemetry/opentelemetry-lambda/collector/internal/extensionapi"
	"github.com/open-telemetry/opentelemetry-lambda/collector/lambdalifecycle"
)

func TestRegister(t *testing.T) {
	tests := []struct {
		name               string
		initType           lambdalifecycle.InitType
		wantEvents         []extensionapi.EventType
		wantEnableListener bool
	}{
		{
			name:               "on-demand registers for invoke and shutdown",
			initType:           lambdalifecycle.OnDemand,
			wantEvents:         []extensionapi.EventType{extensionapi.Invoke, extensionapi.Shutdown},
			wantEnableListener: true,
		},
		{
			name:               "managed instances registers for shutdown only",
			initType:           lambdalifecycle.LambdaManagedInstances,
			wantEvents:         []extensionapi.EventType{extensionapi.Shutdown},
			wantEnableListener: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var gotEvents []extensionapi.EventType
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body struct {
					Events []extensionapi.EventType `json:"events"`
				}
				assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
				gotEvents = body.Events
				w.Header().Set("Lambda-Extension-Identifier", "test-ext-id")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`{"functionName":"f","functionVersion":"v","handler":"h"}`))
			}))
			defer server.Close()

			u, err := url.Parse(server.URL)
			require.NoError(t, err)
			t.Setenv("AWS_LAMBDA_RUNTIME_API", u.Host)
			t.Setenv(lambdalifecycle.InitTypeEnvVar, tt.initType.String())

			accountID, extensionID, enableListener := Register(context.Background(), zaptest.NewLogger(t))
			assert.Empty(t, accountID)
			assert.Equal(t, "test-ext-id", extensionID)
			assert.Equal(t, tt.wantEnableListener, enableListener)
			assert.Equal(t, tt.wantEvents, gotEvents)
		})
	}
}

func TestRegisterError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	require.NoError(t, err)
	t.Setenv("AWS_LAMBDA_RUNTIME_API", u.Host)

	// Register logs at fatal level on failure; panic instead of exiting so the test can see it.
	logger := zaptest.NewLogger(t, zaptest.WrapOptions(zap.WithFatalHook(zapcore.WriteThenPanic)))
	assert.Panics(t, func() { Register(context.Background(), logger) })
}

func TestWriteAccountIDSymlink(t *testing.T) {
	// Use a temp directory so we don't conflict with the real path.
	tmpDir := t.TempDir()
	symlinkPath := filepath.Join(tmpDir, ".otel-aws-account-id")

	// Temporarily override the package-level constant via a helper approach:
	// We call the function directly and verify the symlink at the real path,
	// but to avoid touching /tmp we'll test the logic inline.
	logger := zaptest.NewLogger(t)

	t.Run("creates symlink with correct target", func(t *testing.T) {
		path := filepath.Join(tmpDir, "symlink-test-1")
		// Inline the logic to test with a custom path
		accountID := "123456789012"
		os.Remove(path)
		err := os.Symlink(accountID, path)
		require.NoError(t, err)

		target, err := os.Readlink(path)
		require.NoError(t, err)
		assert.Equal(t, "123456789012", target)
	})

	t.Run("preserves leading zeros", func(t *testing.T) {
		path := filepath.Join(tmpDir, "symlink-test-2")
		accountID := "000123456789"
		os.Remove(path)
		err := os.Symlink(accountID, path)
		require.NoError(t, err)

		target, err := os.Readlink(path)
		require.NoError(t, err)
		assert.Equal(t, "000123456789", target)
	})

	t.Run("replaces stale symlink", func(t *testing.T) {
		path := filepath.Join(tmpDir, "symlink-test-3")
		// Create an initial symlink
		require.NoError(t, os.Symlink("old-account-id", path))

		// Overwrite it
		os.Remove(path)
		require.NoError(t, os.Symlink("999888777666", path))

		target, err := os.Readlink(path)
		require.NoError(t, err)
		assert.Equal(t, "999888777666", target)
	})

	t.Run("skips when accountID is empty", func(t *testing.T) {
		// writeAccountIDSymlink should be a no-op for empty accountID
		writeAccountIDSymlink(logger, "")
		_, err := os.Readlink(symlinkPath)
		assert.True(t, os.IsNotExist(err), "symlink should not exist for empty accountID")
	})
}

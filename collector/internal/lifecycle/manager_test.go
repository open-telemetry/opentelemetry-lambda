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

package lifecycle

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest"
	"go.uber.org/zap/zaptest/observer"

	"github.com/open-telemetry/opentelemetry-lambda/collector/internal/extensionapi"
	"github.com/open-telemetry/opentelemetry-lambda/collector/internal/telemetryapi"
)

const startupCompleteMsg = "OpenTelemetry Lambda extension startup complete"

func TestRunLogsStartupDuration(t *testing.T) {
	shutdownServer := func(t *testing.T) *httptest.Server {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(200)
			_, err := w.Write([]byte(`{"time":"2006-01-02T15:04:05.000Z", "eventType":"SHUTDOWN", "record":{}}`))
			assert.NoError(t, err)
			_, err = io.ReadAll(r.Body)
			assert.NoError(t, err, "failed to read request body: %v", err)
		}))
		t.Cleanup(server.Close)
		return server
	}
	extensionEventTypes := []extensionapi.EventType{extensionapi.Invoke, extensionapi.Shutdown}

	t.Run("emits a single startup-complete log with a startup_duration field", func(t *testing.T) {
		core, logs := observer.New(zap.InfoLevel)
		logger := zap.New(core)

		server := shutdownServer(t)
		u, err := url.Parse(server.URL)
		require.NoError(t, err)

		lm := manager{
			collector:       &MockCollector{},
			logger:          logger,
			listener:        telemetryapi.NewListener(logger),
			extensionClient: extensionapi.NewClient(logger, u.Host, extensionEventTypes),
			startTime:       time.Now(),
		}
		require.NoError(t, lm.Run(context.Background()))

		entries := logs.FilterMessage(startupCompleteMsg).All()
		require.Len(t, entries, 1, "expected exactly one startup-complete log")
		field, ok := entries[0].ContextMap()["startup_duration"]
		require.True(t, ok, "startup-complete log must carry a startup_duration field")
		d, ok := field.(time.Duration)
		require.True(t, ok, "startup_duration must be a duration field")
		// startTime is time.Now() just above, so a correct duration is small and
		// positive. Asserting only the type cannot fail: zap.Duration always
		// yields a Duration, and time.Since(time.Time{}) clamps to the max
		// duration rather than erroring, so the bound is what catches an unset
		// startTime.
		require.GreaterOrEqual(t, d, time.Duration(0), "startup_duration must not be negative")
		require.Less(t, d, time.Minute, "startup_duration must be real elapsed time, not time.Since(zero)")
	})

	t.Run("does not emit startup-complete log when collector start fails", func(t *testing.T) {
		core, logs := observer.New(zap.InfoLevel)
		logger := zap.New(core)

		lm := manager{
			collector:       &MockCollector{err: fmt.Errorf("test start error")},
			logger:          logger,
			extensionClient: extensionapi.NewClient(logger, "", extensionEventTypes),
			startTime:       time.Now(),
		}
		require.Error(t, lm.Run(context.Background()))
		assert.Equal(t, 0, logs.FilterMessage(startupCompleteMsg).Len(), "no startup-complete log on failure")
	})
}

type MockCollector struct {
	err error
}

func (c *MockCollector) Start(ctx context.Context) error {
	return c.err
}
func (c *MockCollector) Stop() error {
	return c.err
}

func TestRun(t *testing.T) {
	logger := zaptest.NewLogger(t)
	ctx := context.Background()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		_, err := w.Write([]byte(`{"time":"2006-01-02T15:04:05.000Z", "eventType":"SHUTDOWN", "record":{}}`))
		assert.NoError(t, err)
		_, err = io.ReadAll(r.Body)
		assert.NoError(t, err, "failed to read request body: %v", err)
	}))
	defer server.Close()
	u, err := url.Parse(server.URL)
	require.NoError(t, err)

	extensionEventTypes := []extensionapi.EventType{extensionapi.Invoke, extensionapi.Shutdown}
	// test with an error
	lm := manager{
		collector:       &MockCollector{err: fmt.Errorf("test start error")},
		logger:          logger,
		extensionClient: extensionapi.NewClient(logger, "", extensionEventTypes),
	}
	require.Error(t, lm.Run(ctx))
	// test with no waitgroup
	lm = manager{
		collector:       &MockCollector{},
		logger:          logger,
		listener:        telemetryapi.NewListener(logger),
		extensionClient: extensionapi.NewClient(logger, u.Host, extensionEventTypes),
	}
	require.NoError(t, lm.Run(ctx))
	// test with waitgroup counter incremented
	lm = manager{
		collector: &MockCollector{},
		logger:    logger,
		listener:  telemetryapi.NewListener(logger),
	}
	requestStarted := make(chan struct{})
	releaseResponse := make(chan struct{})
	synchronizedServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(requestStarted)
		<-releaseResponse
		w.WriteHeader(200)
		_, err := w.Write([]byte(`{"time":"2006-01-02T15:04:05.000Z", "eventType":"SHUTDOWN", "record":{}}`))
		assert.NoError(t, err)
		_, err = io.ReadAll(r.Body)
		assert.NoError(t, err, "failed to read request body: %v", err)
	}))
	defer synchronizedServer.Close()
	synchronizedURL, err := url.Parse(synchronizedServer.URL)
	require.NoError(t, err)
	lm.extensionClient = extensionapi.NewClient(logger, synchronizedURL.Host, extensionEventTypes)
	lm.wg.Add(1)
	runErr := make(chan error, 1)
	go func() {
		runErr <- lm.Run(ctx)
	}()
	<-requestStarted
	lm.wg.Done()
	close(releaseResponse)
	assert.NoError(t, <-runErr)
}

func TestProcessEvents(t *testing.T) {
	type test struct {
		name           string
		cancel         bool
		err            error
		serverResponse string
		collectorError error
	}
	testCases := []test{
		{
			name:   "processEvents with context cancelled",
			cancel: true,
		},
		{
			name: "processEvents with error from extension API",
			err:  fmt.Errorf("unexpected end of JSON input"),
		},
		{
			name:           "processEvents with shutdown event received",
			serverResponse: `{"time":"2006-01-02T15:04:05.000Z", "eventType":"SHUTDOWN", "record":{}}`,
		},
		{
			name:           "processEvents with shutdown event received and collector error",
			serverResponse: `{"time":"2006-01-02T15:04:05.000Z", "eventType":"SHUTDOWN", "record":{}}`,
			collectorError: fmt.Errorf("test shutdown error"),
			err:            fmt.Errorf("test shutdown error"),
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			logger := zaptest.NewLogger(t)
			var ctx context.Context

			if tc.cancel {
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(context.Background())
				cancel()
			} else {
				ctx = context.Background()
			}

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(200)
				_, err := w.Write([]byte(tc.serverResponse))
				assert.NoError(t, err)
				_, err = io.ReadAll(r.Body)
				assert.NoError(t, err, "failed to read request body: %v", err)
			}))
			defer server.Close()
			u, err := url.Parse(server.URL)
			require.NoError(t, err)

			lm := manager{
				collector:       &MockCollector{err: tc.collectorError},
				logger:          logger,
				listener:        telemetryapi.NewListener(logger),
				extensionClient: extensionapi.NewClient(logger, u.Host, []extensionapi.EventType{extensionapi.Invoke, extensionapi.Shutdown}),
			}
			lm.wg.Add(1)
			if tc.err != nil {
				err = lm.processEvents(ctx)
				require.Error(t, err)
				require.ErrorContains(t, err, tc.err.Error())
			} else {
				require.NoError(t, lm.processEvents(ctx))
			}
		})
	}

}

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
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest"
	"go.uber.org/zap/zaptest/observer"

	"github.com/open-telemetry/opentelemetry-lambda/collector/extension/awslambdaextension/extensionapi"
	"github.com/open-telemetry/opentelemetry-lambda/collector/extension/awslambdaextension/telemetryapi"
)

const startupCompleteMsg = "OpenTelemetry Lambda extension startup complete"

// newTestClient returns an extension API client for the runtime API at host.
func newTestClient(t *testing.T, logger *zap.Logger, host string) *extensionapi.Client {
	t.Setenv("AWS_LAMBDA_RUNTIME_API", host)
	return extensionapi.NewClient(logger, "")
}

func TestRunLogsStartupDuration(t *testing.T) {
	shutdownServer := func(t *testing.T) *httptest.Server {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, err := w.Write([]byte(`{"time":"2006-01-02T15:04:05.000Z", "eventType":"SHUTDOWN", "record":{}}`))
			assert.NoError(t, err)
			_, err = io.ReadAll(r.Body)
			assert.NoError(t, err, "failed to read request body: %v", err)
		}))
		t.Cleanup(server.Close)
		return server
	}

	t.Run("emits a single startup-complete log with a startup_duration field", func(t *testing.T) {
		core, logs := observer.New(zap.InfoLevel)
		logger := zap.New(core)

		server := shutdownServer(t)
		u, err := url.Parse(server.URL)
		require.NoError(t, err)

		lm := Manager{
			collector:       &MockCollector{},
			logger:          logger,
			listener:        telemetryapi.NewListener(logger),
			extensionClient: newTestClient(t, logger, u.Host),
			startTime:       time.Now(),
		}
		require.NoError(t, lm.Run(t.Context()))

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

		lm := Manager{
			collector:       &MockCollector{err: fmt.Errorf("test start error")},
			logger:          logger,
			extensionClient: newTestClient(t, logger, ""),
			startTime:       time.Now(),
		}
		require.Error(t, lm.Run(t.Context()))
		assert.Equal(t, 0, logs.FilterMessage(startupCompleteMsg).Len(), "no startup-complete log on failure")
	})
}

type MockCollector struct {
	err error
}

func (c *MockCollector) Start(_ context.Context) error {
	return c.err
}

func (c *MockCollector) Stop() error {
	return c.err
}

func TestRun(t *testing.T) {
	logger := zaptest.NewLogger(t)
	ctx := t.Context()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, err := w.Write([]byte(`{"time":"2006-01-02T15:04:05.000Z", "eventType":"SHUTDOWN", "record":{}}`))
		assert.NoError(t, err)
		_, err = io.ReadAll(r.Body)
		assert.NoError(t, err, "failed to read request body: %v", err)
	}))
	defer server.Close()
	u, err := url.Parse(server.URL)
	require.NoError(t, err)

	// test with an error
	lm := Manager{
		collector:       &MockCollector{err: fmt.Errorf("test start error")},
		logger:          logger,
		extensionClient: newTestClient(t, logger, ""),
	}
	require.Error(t, lm.Run(ctx))
	// test with no waitgroup
	lm = Manager{
		collector:       &MockCollector{},
		logger:          logger,
		listener:        telemetryapi.NewListener(logger),
		extensionClient: newTestClient(t, logger, u.Host),
	}
	require.NoError(t, lm.Run(ctx))
	// test with waitgroup counter incremented
	lm = Manager{
		collector: &MockCollector{},
		logger:    logger,
		listener:  telemetryapi.NewListener(logger),
	}
	requestStarted := make(chan struct{})
	releaseResponse := make(chan struct{})
	synchronizedServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(requestStarted)
		<-releaseResponse
		w.WriteHeader(http.StatusOK)
		_, writeErr := w.Write([]byte(`{"time":"2006-01-02T15:04:05.000Z", "eventType":"SHUTDOWN", "record":{}}`))
		assert.NoError(t, writeErr)
		_, writeErr = io.ReadAll(r.Body)
		assert.NoError(t, writeErr, "failed to read request body: %v", writeErr)
	}))
	defer synchronizedServer.Close()
	synchronizedURL, err := url.Parse(synchronizedServer.URL)
	require.NoError(t, err)
	lm.extensionClient = newTestClient(t, logger, synchronizedURL.Host)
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
		err            error
		collectorError error
		name           string
		serverResponse string
		cancel         bool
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
				ctx, cancel = context.WithCancel(t.Context())
				cancel()
			} else {
				ctx = t.Context()
			}

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
				_, err := w.Write([]byte(tc.serverResponse))
				assert.NoError(t, err)
				_, err = io.ReadAll(r.Body)
				assert.NoError(t, err, "failed to read request body: %v", err)
			}))
			defer server.Close()
			u, err := url.Parse(server.URL)
			require.NoError(t, err)

			lm := Manager{
				collector:       &MockCollector{err: tc.collectorError},
				logger:          logger,
				listener:        telemetryapi.NewListener(logger),
				extensionClient: newTestClient(t, logger, u.Host),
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

type recordingLifecycleListener struct {
	events []string
}

func (l *recordingLifecycleListener) FunctionInvoked() {
	l.events = append(l.events, "FunctionInvoked")
}

func (l *recordingLifecycleListener) FunctionFinished() {
	l.events = append(l.events, "FunctionFinished")
}

func (l *recordingLifecycleListener) EnvironmentShutdown() {
	l.events = append(l.events, "EnvironmentShutdown")
}

func TestSkipRuntimeDoneWait(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  bool
	}{
		{name: "unset", value: "", want: false},
		{name: "true", value: "true", want: true},
		{name: "false", value: "false", want: false},
		{name: "invalid", value: "invalid", want: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(skipRuntimeDoneWaitEnvVar, tc.value)
			assert.Equal(t, tc.want, skipRuntimeDoneWait())
		})
	}
}

func TestNewManagerSkipsListenerWhenRuntimeDoneWaitSkipped(t *testing.T) {
	t.Setenv(skipRuntimeDoneWaitEnvVar, "true")

	_, lm := NewManager(t.Context(), zaptest.NewLogger(t), &MockCollector{}, time.Now(), "extension-id", true)

	require.NotNil(t, lm)
	assert.Nil(t, lm.listener)
}

func TestProcessEventsWithSkippedRuntimeDoneWait(t *testing.T) {
	t.Setenv(skipRuntimeDoneWaitEnvVar, "true")
	logger := zaptest.NewLogger(t)

	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, err := io.ReadAll(r.Body)
		assert.NoError(t, err)
		if calls.Add(1) == 1 {
			_, err = w.Write([]byte(`{"time":"2006-01-02T15:04:05.000Z", "eventType":"INVOKE", "requestId":"req-1", "record":{}}`))
			assert.NoError(t, err)
			return
		}
		_, err = w.Write([]byte(`{"time":"2006-01-02T15:04:05.000Z", "eventType":"SHUTDOWN", "record":{}}`))
		assert.NoError(t, err)
	}))
	defer server.Close()
	u, err := url.Parse(server.URL)
	require.NoError(t, err)

	lm := Manager{
		collector:       &MockCollector{},
		logger:          logger,
		extensionClient: newTestClient(t, logger, u.Host),
	}
	listener := &recordingLifecycleListener{}
	lm.AddListener(listener)
	lm.wg.Add(1)

	require.NoError(t, lm.processEvents(t.Context()))
	assert.Equal(t, []string{"FunctionInvoked", "FunctionFinished", "EnvironmentShutdown"}, listener.events)
}

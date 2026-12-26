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

package telemetryapi // import "github.com/open-telemetry/opentelemetry-lambda/collector/extension/awslambdaextension/telemetryapi"

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"sync"
	"time"

	"go.uber.org/zap"
)

// Listener is used to listen to the Telemetry API
type Listener struct {
	httpServer *http.Server
	logger     *zap.Logger
	queue      *eventQueue
}

// Keep Listener comparable and share pending events across copies.
type eventQueue struct {
	ready  chan struct{}
	events []Event
	mu     sync.Mutex
}

func NewListener(logger *zap.Logger) *Listener {
	return &Listener{
		logger: logger.Named("telemetryAPI.Listener"),
		queue:  &eventQueue{ready: make(chan struct{}, 1)},
	}
}

func (*Listener) bindListener() (net.Listener, string, error) {
	listenerAddr := listenOnAddress()
	l, err := net.Listen("tcp", listenerAddr+":0")
	if err != nil {
		return nil, "", err
	}
	tcpAddr, ok := l.Addr().(*net.TCPAddr)
	if !ok {
		return nil, "", fmt.Errorf("unexpected listener address type %T", l.Addr())
	}
	addr := fmt.Sprintf("%s:%d", listenerAddr, tcpAddr.Port)
	return l, addr, nil
}

func listenOnAddress() string {
	envAwsLocal, ok := os.LookupEnv("AWS_SAM_LOCAL")
	if ok && envAwsLocal == "true" {
		return ""
	}
	return "sandbox.localdomain"
}

// Start the server in a goroutine where the log events will be sent
func (s *Listener) Start() (string, error) {
	listener, address, err := s.bindListener()
	if err != nil {
		return "", fmt.Errorf("failed to find available port: %w", err)
	}
	s.logger.Info("Listening for requests", zap.String("address", address))
	mux := http.NewServeMux()
	s.httpServer = &http.Server{
		Addr:              address,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	mux.HandleFunc("/", s.httpHandler)

	go func() {
		err := s.httpServer.Serve(listener)
		if err != http.ErrServerClosed {
			s.logger.Error("Unexpected stop on HTTP Server", zap.Error(err))
			s.Shutdown()
		} else {
			s.logger.Info("HTTP Server closed:", zap.Error(err))
		}
	}()
	return fmt.Sprintf("http://%s/", address), nil
}

// httpHandler handles the requests coming from the Telemetry API.
// Queue events for Wait without blocking HTTP delivery on the consumer.
// Logging or printing besides the error cases below is not recommended if you have subscribed to
// receive extension logs. Otherwise, logging here will cause Telemetry API to send new logs for
// the printed lines which may create an infinite loop.
func (s *Listener) httpHandler(_ http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		s.logger.Error("error reading body", zap.Error(err))
		return
	}

	var events []Event
	if err := json.Unmarshal(body, &events); err != nil {
		s.logger.Error("error unmarshaling body", zap.Error(err))
		return
	}
	if len(events) == 0 {
		return
	}

	q := s.queue
	q.mu.Lock()
	q.events = append(q.events, events...)
	n := len(q.events)
	q.mu.Unlock()

	// One pending notification is enough since Wait checks the queue first.
	select {
	case q.ready <- struct{}{}:
	default:
	}
	s.logger.Debug("logEvents received", zap.Int("count", len(events)), zap.Int("queue_length", n))
}

// Shutdown the HTTP server listening for logs
func (s *Listener) Shutdown() {
	if s.httpServer != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
		defer cancel()
		err := s.httpServer.Shutdown(ctx)
		if err != nil {
			s.logger.Error("Failed to shutdown HTTP server gracefully", zap.Error(err))
		} else {
			s.httpServer = nil
		}
	}
}

func (s *Listener) Wait(ctx context.Context, reqID string) error {
	q := s.queue
	for ctx.Err() == nil {
		q.mu.Lock()
		if len(q.events) == 0 {
			q.mu.Unlock()
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-q.ready:
				continue
			}
		}
		event := q.events[0]
		q.events[0] = Event{}
		q.events = q.events[1:]
		q.mu.Unlock()

		s.logger.Debug("Event processed", zap.Any("event", event))
		if event.Type == string(PlatformRuntimeDone) && event.Record["requestId"] == reqID {
			return nil
		}
	}
	return ctx.Err()
}

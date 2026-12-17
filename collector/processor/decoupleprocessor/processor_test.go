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

package decoupleprocessor

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/client"
	"go.opentelemetry.io/collector/processor/processortest"

	"github.com/open-telemetry/opentelemetry-lambda/collector/extension/awslambdaextension"
)

type MockLifecycleNotifier struct {
	listener awslambdaextension.Listener
}

func (m *MockLifecycleNotifier) AddListener(l awslambdaextension.Listener) {
	m.listener = l
}

type MockConsumer struct {
	info         client.Info
	dataReceived chan any
	lock         sync.Mutex
	gotData      bool
	data         any
}

func (m *MockConsumer) consume(ctx context.Context, data any) error {
	m.info = client.FromContext(ctx)
	m.dataReceived <- data
	return nil
}

func (m *MockConsumer) receiveDataAfter(d time.Duration) {
	go func() {
		time.Sleep(d)
		m.gotData = false
		select {
		case data := <-m.dataReceived:
			m.lock.Lock()
			m.data = data
			m.gotData = true
			m.lock.Unlock()
		}
	}()
}

func (m *MockConsumer) getReceivedData() (any, error) {
	m.lock.Lock()
	gotData := m.gotData
	data := m.data
	m.lock.Unlock()
	if gotData {
		return data, nil
	}

	return nil, errors.New("no data received")
}

func newMockConsumer() *MockConsumer {
	m := MockConsumer{
		info:         client.Info{},
		dataReceived: make(chan any),
	}
	return &m
}

func Test_newDecoupleProcessor(t *testing.T) {
	notifier := &MockLifecycleNotifier{}
	config := &Config{MaxQueueSize: 1}
	type args struct {
		cfg      *Config
		consumer decoupleConsumer
	}
	tests := []struct {
		name     string
		notifier awslambdaextension.Notifier
		args     args
		wantErr  bool
	}{
		{
			name: "No Lifecycle notifier set",
			args: args{
				cfg:      config,
				consumer: newMockConsumer(),
			},
			notifier: nil,
			wantErr:  true,
		},
		{
			name:     "Successful creation",
			notifier: notifier,
			args: args{
				cfg:      config,
				consumer: &MockConsumer{},
			},
			wantErr: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			awslambdaextension.SetNotifier(tt.notifier)

			dp, err := newDecoupleProcessor(tt.args.cfg, tt.args.consumer, processortest.NewNopSettings(Type))
			if tt.wantErr {
				require.Error(t, err)
			} else {
				require.Equal(t, nil, err)
			}

			if tt.notifier == notifier {
				require.Equal(t, notifier.listener, dp, "newDecoupleProcessor() did not register a lifecycle listener!")
			}
		})
	}
}

func TestLifecycle(t *testing.T) {
	consumer := newMockConsumer()
	notifier := &MockLifecycleNotifier{}
	config := &Config{MaxQueueSize: 1}
	awslambdaextension.SetNotifier(notifier)

	t.Run("create and otelcol shutdown only", func(t *testing.T) {
		dp, err := newDecoupleProcessor(config, consumer, processortest.NewNopSettings(Type))
		require.NoError(t, err)
		require.NoError(t, dp.shutdown(context.Background()))
	})

	t.Run("full lifecycle", func(t *testing.T) {
		dp, err := newDecoupleProcessor(config, consumer, processortest.NewNopSettings(Type))
		require.NoError(t, err)

		dp.FunctionInvoked()
		dp.FunctionFinished()
		dp.EnvironmentShutdown()

		require.NoError(t, dp.shutdown(context.Background()))
	})

	t.Run("full lifecycle with data from function", func(t *testing.T) {
		dp, err := newDecoupleProcessor(config, consumer, processortest.NewNopSettings(Type))
		require.NoError(t, err)

		dp.FunctionInvoked()

		// Check that data waiting to be sent delays the completion of FunctionFinished()
		expectedData := "data"
		dp.queueData(client.NewContext(context.Background(), client.Info{}), expectedData)
		start := time.Now()
		consumer.receiveDataAfter(200 * time.Millisecond)
		dp.FunctionFinished()
		finish := time.Now()
		require.WithinRange(t, finish, start.Add(200*time.Millisecond), start.Add(300*time.Millisecond))
		data, err := consumer.getReceivedData()
		require.NoError(t, err)
		require.Equal(t, expectedData, data)

		dp.EnvironmentShutdown()
		require.NoError(t, dp.shutdown(context.Background()))
	})

	t.Run("full lifecycle with data before shutdown", func(t *testing.T) {
		dp, err := newDecoupleProcessor(config, consumer, processortest.NewNopSettings(Type))
		require.NoError(t, err)

		dp.FunctionInvoked()
		dp.FunctionFinished()
		dp.EnvironmentShutdown()

		// Check that data waiting to be sent delays the completion of shutdown()
		expectedData := "data"
		dp.queueData(client.NewContext(context.Background(), client.Info{}), expectedData)
		start := time.Now()
		consumer.receiveDataAfter(200 * time.Millisecond)
		require.NoError(t, dp.shutdown(context.Background()))
		finish := time.Now()
		require.WithinRange(t, finish, start.Add(200*time.Millisecond), start.Add(300*time.Millisecond))
		data, err := consumer.getReceivedData()
		require.NoError(t, err)
		require.Equal(t, expectedData, data)
	})
}

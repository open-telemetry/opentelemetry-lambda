//go:build !lambdacomponents.custom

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

package lambdacomponents

import (
	"testing"

	"go.opentelemetry.io/collector/component"
)

func TestComponentsIncludesQueueBatchAndBatchProcessors(t *testing.T) {
	factories, err := Components("test-extension")
	if err != nil {
		t.Fatalf("Components() returned error: %v", err)
	}

	// queue_batch is the replacement for the deprecated batch processor.
	// batch remains registered until upstream removes it so existing
	// configurations referencing it do not fail to start.
	for _, processorType := range []component.Type{
		component.MustNewType("batch"),
		component.MustNewType("queue_batch"),
		component.MustNewType("decouple"),
	} {
		if _, ok := factories.Processors[processorType]; !ok {
			t.Errorf("expected processor %q to be registered in default build", processorType)
		}
	}
}

// Copyright The OpenTelemetry Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package telemetryapireceiver // import "github.com/open-telemetry/opentelemetry-lambda/collector/receiver/telemetryapireceiver"

import (
	"go.opentelemetry.io/collector/pdata/pcommon"
	semconv "go.opentelemetry.io/otel/semconv/v1.40.0"
	semconv145 "go.opentelemetry.io/otel/semconv/v1.45.0"

	"github.com/open-telemetry/opentelemetry-lambda/collector/receiver/telemetryapireceiver/internal/metadata"
)

// putFaaSInvocationID records the invocation id on a log record.
//
// Semantic conventions v1.45.0 renamed faas.invocation_id to faas.invocation.id, so which names
// are written is controlled by two feature gates:
//   - by default only faas.invocation_id is written;
//   - receiver.telemetryapi.EmitSemConvV1450 also writes faas.invocation.id;
//   - receiver.telemetryapi.DontEmitSemConvV1400 stops writing faas.invocation_id.
func putFaaSInvocationID(attributes pcommon.Map, invocationID string) {
	if metadata.ReceiverTelemetryapiEmitSemConvV1450FeatureGate.IsEnabled() {
		attributes.PutStr(string(semconv145.FaaSInvocationIDKey), invocationID)
	}
	if !metadata.ReceiverTelemetryapiDontEmitSemConvV1400FeatureGate.IsEnabled() {
		attributes.PutStr(string(semconv.FaaSInvocationIDKey), invocationID)
	}
}

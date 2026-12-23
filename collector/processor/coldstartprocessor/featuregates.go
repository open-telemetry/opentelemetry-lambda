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

package coldstartprocessor // import "github.com/open-telemetry/opentelemetry-lambda/collector/processor/coldstartprocessor"

import "go.opentelemetry.io/collector/featuregate"

// The attribute carrying the invocation ID has had three names. The current one is
// faas.invocation.id; the two legacy names are still accepted by default and are
// controlled by the gates below.
//
// Planned lifecycle: Beta (enabled by default) -> Deprecated (disabled by default) -> removed.
var (
	supportLegacyInvocation = featuregate.GlobalRegistry().MustRegister(
		"processor.coldstart.supportLegacyInvocation",
		featuregate.StageBeta,
		featuregate.WithRegisterDescription("Also match the legacy faas.invocation_id attribute when identifying Lambda execution spans."),
		featuregate.WithRegisterReferenceURL("https://github.com/open-telemetry/opentelemetry-lambda/issues/2872"),
	)

	supportLegacyExecution = featuregate.GlobalRegistry().MustRegister(
		"processor.coldstart.supportLegacyExecution",
		featuregate.StageBeta,
		featuregate.WithRegisterDescription("Also match the legacy faas.execution attribute when identifying Lambda execution spans."),
		featuregate.WithRegisterReferenceURL("https://github.com/open-telemetry/opentelemetry-lambda/issues/2872"),
	)
)

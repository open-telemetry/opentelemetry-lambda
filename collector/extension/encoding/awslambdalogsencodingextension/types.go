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

package awslambdalogsencodingextension // import "github.com/open-telemetry/opentelemetry-lambda/collector/extension/encoding/awslambdalogsencodingextension"

import "encoding/json"

const (
	platformPrefix                = "platform"
	platformInitStart             = "platform.initStart"
	platformInitRuntimeDone       = "platform.initRuntimeDone"
	platformInitReport            = "platform.initReport"
	platformStart                 = "platform.start"
	platformRuntimeDone           = "platform.runtimeDone"
	platformReport                = "platform.report"
	platformRestoreStart          = "platform.restoreStart"
	platformRestoreRuntimeDone    = "platform.restoreRuntimeDone"
	platformRestoreReport         = "platform.restoreReport"
	platformExtension             = "platform.extension"
	platformTelemetrySubscription = "platform.telemetrySubscription"
	platformLogsDropped           = "platform.logsDropped"
)

type event struct {
	Record any    `json:"record"`
	Time   string `json:"time"`
	Type   string `json:"type"`
}

// UnmarshalJSON uses the whole object as the record when it has no type or no record.
func (e *event) UnmarshalJSON(data []byte) error {
	var envelope map[string]any
	if err := json.Unmarshal(data, &envelope); err != nil {
		return err
	}
	e.Time, _ = envelope["time"].(string)
	eventType, _ := envelope["type"].(string)
	record, hasRecord := envelope["record"]
	if eventType == "" || !hasRecord {
		e.Record = envelope
		return nil
	}
	e.Type, e.Record = eventType, record
	return nil
}

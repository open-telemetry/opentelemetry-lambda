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

// The decoupleafterbatchconverter implements the Converter for mutating Collector
// configurations to ensure the decouple processor is placed after the batch processor.
// This is logically implemented by appending the decouple processor to the end of
// processor chains where a batch processor is found unless another decouple processor
// was seen.
//
// The batch processor is deprecated upstream and replaced by the queue_batch
// processor, which queues and batches requests in the same position in the
// pipeline. queue_batch therefore triggers the same conversion as batch, so
// configurations migrated from batch to queue_batch keep the automatic
// decouple processor.
package decoupleafterbatchconverter

import (
	"context"
	"fmt"
	"strings"

	"github.com/open-telemetry/opentelemetry-lambda/collector/lambdalifecycle"
	"go.opentelemetry.io/collector/confmap"
)

const (
	serviceKey          = "service"
	pipelinesKey        = "pipelines"
	processorsKey       = "processors"
	batchProcessor      = "batch"
	queueBatchProcessor = "queue_batch"
	decoupleProcessor   = "decouple"
)

type converter struct{}

// New returns a confmap.Converter that ensures the decoupleprocessor is placed first in the pipeline.
func New() confmap.Converter {
	return &converter{}
}

func (c converter) Convert(_ context.Context, conf *confmap.Conf) error {
	initType := lambdalifecycle.InitTypeFromEnv(lambdalifecycle.InitTypeEnvVar)

	// Do not append decouple processors for Lambda Managed Instances
	// see: https://docs.aws.amazon.com/lambda/latest/dg/lambda-managed-instances-execution-environment.html
	if initType == lambdalifecycle.LambdaManagedInstances {
		return nil
	}

	serviceVal := conf.Get(serviceKey)
	service, ok := serviceVal.(map[string]interface{})
	if !ok {
		return nil
	}

	pipelinesVal, ok := service[pipelinesKey]
	if !ok {
		return nil
	}

	pipelines, ok := pipelinesVal.(map[string]interface{})
	if !ok {
		return nil
	}

	// accumulates updates over the pipelines and applies them
	// once all pipeline configs are processed
	updates := make(map[string]interface{})
	for telemetryType, pipelineVal := range pipelines {
		pipeline, ok := pipelineVal.(map[string]interface{})
		if !ok {
			continue
		}

		processorsVal, ok := pipeline[processorsKey]
		if !ok {
			continue
		}

		processors, ok := processorsVal.([]interface{})
		if !ok {
			continue
		}

		// accumulate config updates for every pipeline that needs decouple
		if shouldAppendDecouple(processors) {
			processors = append(processors, decoupleProcessor)
			updates[fmt.Sprintf("%s::%s::%s::%s", serviceKey, pipelinesKey, telemetryType, processorsKey)] = processors
		}

	}

	// A pipeline referencing decouple is only valid if the processor is
	// also configured, so make sure a default decouple processor
	// configuration exists whenever one was appended. An existing
	// default decouple configuration is left untouched.
	if len(updates) > 0 && !hasDecoupleConfig(conf) {
		updates[fmt.Sprintf("%s::%s", processorsKey, decoupleProcessor)] = map[string]interface{}{}
	}

	// apply all updates
	if len(updates) > 0 {
		if err := conf.Merge(confmap.NewFromStringMap(updates)); err != nil {
			return err
		}
	}

	return nil
}

// hasDecoupleConfig reports whether the configuration already defines the
// default decouple processor instance that Convert appends to pipelines.
func hasDecoupleConfig(conf *confmap.Conf) bool {
	processors, ok := conf.Get(processorsKey).(map[string]interface{})
	if !ok {
		return false
	}
	_, ok = processors[decoupleProcessor]
	return ok
}

// The shouldAppendDecouple is the filter predicate for the Convert function action. It tells whether
// (bool) there was a decouple processor after the last
// batch or queue_batch processor, which Convert uses to decide whether to append the decouple processor.
func shouldAppendDecouple(processors []interface{}) bool {
	var shouldAppendDecouple bool
	for _, processorVal := range processors {
		processor, ok := processorVal.(string)
		if !ok {
			continue
		}
		processorBaseName := strings.Split(processor, "/")[0]
		if processorBaseName == batchProcessor || processorBaseName == queueBatchProcessor {
			shouldAppendDecouple = true
		} else if processorBaseName == decoupleProcessor {
			shouldAppendDecouple = false
		}
	}
	return shouldAppendDecouple
}

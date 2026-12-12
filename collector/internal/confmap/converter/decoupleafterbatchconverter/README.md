# DecoupleAfterBatch Converter

The `DecoupleAfterBatch` converter automatically modifies the collector's configuration for the Lambda distribution. Its purpose is to ensure that a decouple processor is always present after a batch processor in a pipeline, in order to prevent potential data loss due to the Lambda environment being frozen. The `queue_batch` processor that replaces the deprecated `batch` processor queues and batches in the same position, so it triggers the same conversion.

## Behavior

The converter scans the collector's configuration and makes the following adjustments:

1. If a pipeline contains a batch or queue_batch processor with no decouple processor defined after it, the converter will automatically add a decouple processor to the end of the pipeline. This applies to every pipeline that matches. If the configuration does not already define a default `decouple` processor, the converter also adds an empty `processors.decouple` configuration so the appended reference is valid; an existing configuration is left unchanged.

2. If a pipeline contains a batch or queue_batch processor with a decouple processor already defined after it or there is no batch or queue_batch processor defined, the converter will not make any changes to the pipeline configuration.

Pipelines that use exporter-level batching (`sending_queue.batch`) instead of a batching processor are not modified by this converter.

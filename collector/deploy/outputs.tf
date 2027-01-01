# Copyright The OpenTelemetry Authors
# SPDX-License-Identifier: Apache-2.0

output "arn" {
  description = "Collector layer version ARN"
  value       = module.collector_layer.arn
}

output "layer_name" {
  description = "Name of the collector Lambda layer"
  value       = module.collector_layer.layer_name
}

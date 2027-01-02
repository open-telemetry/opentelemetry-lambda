# Copyright The OpenTelemetry Authors
# SPDX-License-Identifier: Apache-2.0

output "arn" {
  description = "Java wrapper layer version ARN"
  value       = module.java_layer.arn
}

output "layer_name" {
  description = "Name of the Java wrapper Lambda layer"
  value       = module.java_layer.layer_name
}

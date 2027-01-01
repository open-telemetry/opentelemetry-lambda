# Copyright The OpenTelemetry Authors
# SPDX-License-Identifier: Apache-2.0

output "arn" {
  description = "Ruby layer version ARN"
  value       = module.ruby_layer.arn
}

output "layer_name" {
  description = "Name of the Ruby Lambda layer"
  value       = module.ruby_layer.layer_name
}

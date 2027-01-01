# Copyright The OpenTelemetry Authors
# SPDX-License-Identifier: Apache-2.0

output "arn" {
  description = "Python layer version ARN"
  value       = module.python_layer.arn
}

output "layer_name" {
  description = "Name of the Python Lambda layer"
  value       = module.python_layer.layer_name
}

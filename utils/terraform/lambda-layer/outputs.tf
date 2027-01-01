# Copyright The OpenTelemetry Authors
# SPDX-License-Identifier: Apache-2.0

output "arn" {
  description = "Layer version ARN, whether newly published or passed through"
  value       = var.existing_arn != null ? var.existing_arn : aws_lambda_layer_version.this[0].arn
}

output "layer_name" {
  description = "Name of the Lambda layer"
  value       = var.name
}

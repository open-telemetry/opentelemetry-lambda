# Copyright The OpenTelemetry Authors
# SPDX-License-Identifier: Apache-2.0

output "function_name" {
  description = "Name of the Lambda function created by this stack"
  value       = module.function.lambda_function_name
}

output "log_group_name" {
  description = "CloudWatch log group for the function"
  value       = module.function.lambda_cloudwatch_log_group_name
}

output "collector_layer_arn" {
  description = "Collector layer version ARN attached to the function"
  value       = module.collector_layer.arn
}

output "python_layer_arn" {
  description = "Python layer version ARN attached to the function"
  value       = module.python_layer.arn
}

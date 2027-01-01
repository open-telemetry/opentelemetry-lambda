# Copyright The OpenTelemetry Authors
# SPDX-License-Identifier: Apache-2.0

output "function_name" {
  value = module.function.lambda_function_name
}

output "function_role_name" {
  value = module.function.lambda_role_name
}

output "log_group_name" {
  value = module.function.lambda_cloudwatch_log_group_name
}

output "api-gateway-url" {
  value = one(module.api_gateway[*].api_gateway_url)
}

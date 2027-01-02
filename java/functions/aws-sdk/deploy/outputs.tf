# Copyright The OpenTelemetry Authors
# SPDX-License-Identifier: Apache-2.0

output "function_name" {
  value = module.function.function_name
}

output "function_role_name" {
  value = module.function.function_role_name
}

output "log_group_name" {
  value = module.function.log_group_name
}

output "api-gateway-url" {
  value = module.function.api-gateway-url
}

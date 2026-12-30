output "function_name" {
  value = module.function_details.lambda_function_name
}

output "log_group_name" {
  value = module.function_details.lambda_cloudwatch_log_group_name
}

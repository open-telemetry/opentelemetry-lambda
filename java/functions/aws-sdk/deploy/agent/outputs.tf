output "function_url" {
  value = aws_lambda_function_url.this.function_url
}

output "function_role_name" {
  value = module.hello-lambda-function.lambda_role_name
}

module "function_details" {
  source  = "terraform-aws-modules/lambda/aws"
  version = "8.13.4"

  function_name = var.name
  architectures = [var.architecture]
  runtime       = var.runtime
  handler       = "lambda_function.lambda_handler"

  source_path   = "${path.module}/../handler"
  artifacts_dir = "${path.root}/build"
  hash_extra    = var.name

  memory_size                       = 512
  timeout                           = 30
  cloudwatch_logs_retention_in_days = 1

  layers                = var.layers
  environment_variables = var.environment_variables
}

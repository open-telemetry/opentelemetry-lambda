module "function_details" {
  source  = "terraform-aws-modules/lambda/aws"
  version = "8.13.4"

  function_name = var.name
  architectures = [var.architecture]
  runtime       = var.runtime
  handler       = "io.opentelemetry.lambda.integrationtests.StsRequestHandler::handleRequest"

  create_package         = false
  local_existing_package = "${path.module}/../handler/build/libs/handler-all.jar"

  memory_size                       = 512
  timeout                           = 30
  cloudwatch_logs_retention_in_days = 1

  layers                = var.layers
  environment_variables = var.environment_variables
}

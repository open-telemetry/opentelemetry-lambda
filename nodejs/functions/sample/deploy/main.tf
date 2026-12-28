locals {
  collector_layer_arn = "arn:aws:lambda:${data.aws_region.current.name}:${var.account_id}:layer:opentelemetry-collector-arm64-${var.collector_layer_version}:1"
  sdk_layer_arn       = "arn:aws:lambda:${data.aws_region.current.name}:${var.account_id}:layer:opentelemetry-nodejs-${var.nodejs_layer_version}:1"
}

data "aws_region" "current" {}

module "hello-lambda-function" {
  source  = "terraform-aws-modules/lambda/aws"
  version = "8.13.4"

  architectures = compact([var.architecture])
  function_name = var.name
  handler       = "index.handler"
  runtime       = var.runtime

  create_package         = false
  local_existing_package = "${path.module}/../build/function.zip"

  memory_size = 384
  timeout     = 20

  layers = compact([
    local.collector_layer_arn,
    local.sdk_layer_arn
  ])

  environment_variables = {
    AWS_LAMBDA_EXEC_WRAPPER     = "/opt/otel-handler"
    OTEL_TRACES_EXPORTER        = "console"
    OTEL_METRICS_EXPORTER       = "console"
    OTEL_LOG_LEVEL              = "DEBUG"
    OTEL_EXPORTER_OTLP_ENDPOINT = "http://localhost:4318/"
    OTEL_TRACES_SAMPLER         = "always_on"
  }

  tracing_mode = var.tracing_mode

  create_lambda_function_url = true
  authorization_type         = "NONE"
}

# A function URL with the NONE auth type needs both permissions to allow public access.
# See https://docs.aws.amazon.com/lambda/latest/dg/urls-auth.html
resource "aws_lambda_permission" "function_url" {
  function_name          = module.hello-lambda-function.lambda_function_name
  action                 = "lambda:InvokeFunctionUrl"
  principal              = "*"
  function_url_auth_type = "NONE"
}

resource "aws_lambda_permission" "function_url_invoke" {
  function_name            = module.hello-lambda-function.lambda_function_name
  action                   = "lambda:InvokeFunction"
  principal                = "*"
  invoked_via_function_url = true
}

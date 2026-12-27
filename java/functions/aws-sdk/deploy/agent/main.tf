module "hello-lambda-function" {
  source  = "terraform-aws-modules/lambda/aws"
  version = "8.13.4"

  architectures = compact([var.architecture])
  function_name = var.name
  handler       = "io.opentelemetry.lambda.sampleapps.awssdk.AwsSdkRequestHandler::handleRequest"
  runtime       = var.runtime

  create_package         = false
  local_existing_package = "${path.module}/../../handler/build/libs/aws-sdk-all.jar"

  memory_size = 512
  timeout     = 120
  publish     = true

  layers = compact([
    var.collector_layer_arn,
    var.sdk_layer_arn,
    var.collector_config_layer_arn,
  ])

  environment_variables = (var.collector_config_layer_arn == null ?
    {
      AWS_LAMBDA_EXEC_WRAPPER = "/opt/otel-handler",
      OTEL_METRICS_EXPORTER   = "otlp",
    } :
    {
      AWS_LAMBDA_EXEC_WRAPPER            = "/opt/otel-handler",
      OTEL_METRICS_EXPORTER              = "otlp",
      OPENTELEMETRY_COLLECTOR_CONFIG_URI = "/opt/config.yaml"
  })

  tracing_mode = var.tracing_mode

  attach_policy_statements = true
  policy_statements = {
    s3 = {
      effect = "Allow"
      actions = [
        "s3:ListAllMyBuckets"
      ]
      resources = [
        "*"
      ]
    }
  }
}

resource "aws_lambda_alias" "provisioned" {
  name             = "provisioned"
  function_name    = module.hello-lambda-function.lambda_function_name
  function_version = module.hello-lambda-function.lambda_function_version
}

resource "aws_lambda_provisioned_concurrency_config" "lambda_api" {
  function_name                     = aws_lambda_alias.provisioned.function_name
  provisioned_concurrent_executions = 2
  qualifier                         = aws_lambda_alias.provisioned.name
}

resource "aws_lambda_function_url" "this" {
  function_name      = aws_lambda_alias.provisioned.function_name
  qualifier          = aws_lambda_alias.provisioned.name
  authorization_type = "NONE"
}

resource "aws_lambda_permission" "allow_function_url" {
  statement_id           = "AllowFunctionUrlInvoke"
  action                 = "lambda:InvokeFunctionUrl"
  function_name          = aws_lambda_alias.provisioned.function_name
  qualifier              = aws_lambda_alias.provisioned.name
  principal              = "*"
  function_url_auth_type = "NONE"
}

resource "aws_lambda_permission" "allow_function_invocation_via_function_url" {
  statement_id             = "AllowFunctionInvocationViaFunctionUrl"
  action                   = "lambda:InvokeFunction"
  function_name            = aws_lambda_alias.provisioned.function_name
  qualifier                = aws_lambda_alias.provisioned.name
  principal                = "*"
  invoked_via_function_url = true
}

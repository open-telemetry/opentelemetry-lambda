# Copyright The OpenTelemetry Authors
# SPDX-License-Identifier: Apache-2.0

locals {
  handlers = {
    function-details = "io.opentelemetry.lambda.integrationtests.StsRequestHandler::handleRequest"
    aws-sdk          = "io.opentelemetry.lambda.sampleapps.awssdk.AwsSdkRequestHandler::handleRequest"
    okhttp           = "io.opentelemetry.lambda.sampleapps.okhttp.OkHttpRequestHandler::handleRequest"
    sqs              = "io.opentelemetry.lambda.sampleapps.sqs.SqsRequestHandler::handleRequest"
  }
  project     = var.function_project_dir
  details     = local.project == "function-details"
  jar         = local.details ? "handler" : local.project
  gateway     = contains(["aws-sdk", "okhttp"], local.project)
  provisioned = var.agent && local.project == "aws-sdk"
  wrapper     = local.project == "sqs" ? "/opt/otel-sqs-handler" : "/opt/otel-proxy-handler"
}

module "function" {
  source  = "terraform-aws-modules/lambda/aws"
  version = "8.13.4"

  function_name = var.name
  architectures = [var.architecture]
  runtime       = var.runtime
  handler       = coalesce(var.function_handler, local.handlers[local.project])

  create_package         = false
  local_existing_package = "${path.module}/../../functions/${local.project}/handler/build/libs/${local.jar}-all.jar"

  memory_size                       = local.details || var.agent ? 512 : 384
  timeout                           = local.details ? 30 : (var.agent ? 120 : 20)
  cloudwatch_logs_retention_in_days = local.details ? 1 : null
  publish                           = var.agent && !local.details
  tracing_mode                      = var.tracing_mode
  layers                            = var.layers

  environment_variables = merge(
    { AWS_LAMBDA_EXEC_WRAPPER = var.agent ? "/opt/otel-handler" : local.wrapper },
    var.agent ? { OTEL_METRICS_EXPORTER = "otlp" } : {},
    var.environment_variables,
  )

  # Only the AWS SDK sample lists buckets.
  attach_policy_statements = local.project == "aws-sdk"
  policy_statements = {
    s3 = {
      effect    = "Allow"
      actions   = ["s3:ListAllMyBuckets"]
      resources = ["*"]
    }
  }
}

resource "aws_lambda_alias" "provisioned" {
  count            = local.provisioned ? 1 : 0
  name             = "provisioned"
  function_name    = module.function.lambda_function_name
  function_version = module.function.lambda_function_version
}

resource "aws_lambda_provisioned_concurrency_config" "lambda_api" {
  count                             = local.provisioned ? 1 : 0
  function_name                     = aws_lambda_alias.provisioned[0].function_name
  provisioned_concurrent_executions = 2
  qualifier                         = aws_lambda_alias.provisioned[0].name
}

module "api_gateway" {
  count  = local.gateway ? 1 : 0
  source = "../../../utils/terraform/api-gateway-proxy"

  name                = var.name
  function_name       = module.function.lambda_function_name
  function_qualifier  = local.provisioned ? aws_lambda_alias.provisioned[0].name : null
  function_invoke_arn = local.provisioned ? aws_lambda_alias.provisioned[0].invoke_arn : module.function.lambda_function_invoke_arn
  enable_xray_tracing = var.tracing_mode == "Active"
}

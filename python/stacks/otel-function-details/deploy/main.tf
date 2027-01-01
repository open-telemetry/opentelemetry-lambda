# Copyright The OpenTelemetry Authors
# SPDX-License-Identifier: Apache-2.0

# Python stack: collector layer + Python distro layer + a configurable
# function (function-details by default). Each component's Terraform is
# imported from its own folder, so other language stacks can reuse the
# collector module and the shared lambda-layer module without duplication.
# The function-details module itself is unchanged, so layers can still be
# tested exactly as before by passing layer ARNs to it directly.

module "collector_layer" {
  source = "../../../../collector/deploy"

  architecture = var.architecture
  filename     = var.collector_layer_zip
  existing_arn = var.collector_layer_arn
}

module "python_layer" {
  source = "../../../distros/otel/deploy"

  architecture = var.architecture
  filename     = var.python_layer_zip
  existing_arn = var.python_layer_arn
}

# The function is dynamic: point function_source_path/function_handler at any
# Python handler (function-details by default). Terraform module sources
# cannot be variables, so the stack instantiates the Lambda module directly
# with the same settings as functions/function-details/deploy.
module "function" {
  source  = "terraform-aws-modules/lambda/aws"
  version = "8.13.4"

  function_name = var.name
  architectures = [var.architecture]
  runtime       = var.runtime
  handler       = var.function_handler

  source_path   = coalesce(var.function_source_path, "${path.module}/../../../functions/function-details/handler")
  artifacts_dir = "${path.root}/build"
  hash_extra    = var.name

  memory_size                       = 512
  timeout                           = 30
  cloudwatch_logs_retention_in_days = 1

  layers = [
    module.collector_layer.arn,
    module.python_layer.arn,
  ]

  environment_variables = merge(
    {
      AWS_LAMBDA_EXEC_WRAPPER = "/opt/otel-handler"
    },
    var.environment_variables,
  )
}

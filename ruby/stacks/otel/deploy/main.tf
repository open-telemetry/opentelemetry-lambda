# Copyright The OpenTelemetry Authors
# SPDX-License-Identifier: Apache-2.0

# Each layer can be built locally or supplied as a published version.
module "collector_layer" {
  source = "../../../../collector/deploy"

  architecture = var.architecture
  filename     = var.collector_layer_zip
  existing_arn = var.collector_layer_arn
}

module "ruby_layer" {
  source = "../../../distros/otel/deploy"

  architecture = var.architecture
  filename     = var.ruby_layer_zip
  existing_arn = var.ruby_layer_arn
}

# Package the selected handler directory without changing the standalone test function.
module "function" {
  source  = "terraform-aws-modules/lambda/aws"
  version = "8.13.4"

  function_name = var.name
  architectures = [var.architecture]
  runtime       = var.runtime
  handler       = var.function_handler

  source_path   = "${path.module}/../../../functions/${var.function_project_dir}/handler"
  artifacts_dir = "${path.root}/build"
  hash_extra    = var.name

  memory_size                       = 512
  timeout                           = 30
  cloudwatch_logs_retention_in_days = 1

  layers = [
    module.collector_layer.arn,
    module.ruby_layer.arn,
  ]

  environment_variables = merge(
    {
      AWS_LAMBDA_EXEC_WRAPPER = "/opt/otel-handler"
    },
    var.environment_variables,
  )
}

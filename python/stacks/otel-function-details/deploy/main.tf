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

module "function" {
  source = "../../../functions/function-details/deploy"

  name         = var.name
  architecture = var.architecture
  runtime      = var.runtime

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

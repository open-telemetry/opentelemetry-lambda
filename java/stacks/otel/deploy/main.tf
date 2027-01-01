# Copyright The OpenTelemetry Authors
# SPDX-License-Identifier: Apache-2.0

module "collector_layer" {
  source = "../../../../collector/deploy"

  architecture = var.architecture
  filename     = var.collector_layer_zip
  existing_arn = var.collector_layer_arn
}

module "java_layer" {
  source = "../../../layer-wrapper/deploy"

  architecture = var.architecture
  filename     = var.sdk_layer_zip
  existing_arn = var.sdk_layer_arn
}

module "function" {
  source = "../../../functions/deploy"

  name                  = var.name
  architecture          = var.architecture
  runtime               = var.runtime
  agent                 = false
  function_project_dir  = var.function_project_dir
  function_handler      = var.function_handler
  tracing_mode          = var.tracing_mode
  layers                = [module.collector_layer.arn, module.java_layer.arn]
  environment_variables = var.environment_variables
}

# Copyright The OpenTelemetry Authors
# SPDX-License-Identifier: Apache-2.0

module "collector_layer" {
  source = "../../../../collector/deploy"

  architecture = var.architecture
  filename     = var.collector_layer_zip
  existing_arn = var.collector_layer_arn
}

module "java_layer" {
  source = "../../../distros/otel_agent/deploy"

  architecture = var.architecture
  filename     = var.sdk_layer_zip
  existing_arn = var.sdk_layer_arn
}

module "function" {
  source = "../../../modules/function"

  name                 = var.name
  architecture         = var.architecture
  runtime              = var.runtime
  agent                = true
  function_project_dir = var.function_project_dir
  function_handler     = var.function_handler
  tracing_mode         = var.tracing_mode
  layers               = compact([module.collector_layer.arn, module.java_layer.arn, var.collector_config_layer_arn])
  environment_variables = merge(
    var.collector_config_layer_arn != null ? { OPENTELEMETRY_COLLECTOR_CONFIG_URI = "/opt/config.yaml" } : {},
    var.environment_variables,
  )
}

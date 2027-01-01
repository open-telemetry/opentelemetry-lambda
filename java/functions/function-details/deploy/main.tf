# Copyright The OpenTelemetry Authors
# SPDX-License-Identifier: Apache-2.0

module "function" {
  source = "../../../modules/function"

  function_project_dir  = "function-details"
  name                  = var.name
  architecture          = var.architecture
  runtime               = var.runtime
  agent                 = var.agent
  layers                = var.layers
  function_handler      = var.function_handler
  tracing_mode          = var.tracing_mode
  environment_variables = var.environment_variables
}

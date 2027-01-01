# Copyright The OpenTelemetry Authors
# SPDX-License-Identifier: Apache-2.0

module "python_layer" {
  source = "../../../../utils/terraform/lambda-layer"

  name                     = var.name
  description              = "OpenTelemetry Python Lambda layer"
  filename                 = coalesce(var.filename, "${path.module}/../build/opentelemetry-python-layer.zip")
  existing_arn             = var.existing_arn
  compatible_architectures = [var.architecture]
  compatible_runtimes      = ["python3.11", "python3.12", "python3.13", "python3.14", "python3.15"]
}

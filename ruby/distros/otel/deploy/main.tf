# Copyright The OpenTelemetry Authors
# SPDX-License-Identifier: Apache-2.0

module "ruby_layer" {
  source = "../../../../utils/terraform/lambda-layer"

  name                     = var.name
  description              = "OpenTelemetry Ruby Lambda layer"
  filename                 = coalesce(var.filename, "${path.module}/../build/opentelemetry-ruby-layer.zip")
  existing_arn             = var.existing_arn
  compatible_architectures = [var.architecture]
  compatible_runtimes      = ["ruby3.3", "ruby3.4", "ruby4.0"]
}

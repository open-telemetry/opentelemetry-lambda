# Copyright The OpenTelemetry Authors
# SPDX-License-Identifier: Apache-2.0

locals {
  # The collector Makefile names the packaged zip by GOARCH.
  goarch           = var.architecture == "arm64" ? "arm64" : "amd64"
  default_filename = "${path.module}/../build/opentelemetry-collector-layer-${local.goarch}.zip"
}

module "collector_layer" {
  source = "../../utils/terraform/lambda-layer"

  name                     = var.name
  description              = "OpenTelemetry Collector Lambda extension layer"
  filename                 = coalesce(var.filename, local.default_filename)
  existing_arn             = var.existing_arn
  compatible_architectures = [var.architecture]
  compatible_runtimes = [
    "nodejs22.x", "nodejs24.x", "nodejs26.x",
    "java11", "java17", "java21", "java25",
    "python3.11", "python3.12", "python3.13", "python3.14", "python3.15",
    "ruby3.3", "ruby3.4", "ruby4.0",
  ]
}

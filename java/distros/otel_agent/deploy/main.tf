# Copyright The OpenTelemetry Authors
# SPDX-License-Identifier: Apache-2.0

locals {
  distro = yamldecode(file("${path.module}/../manifest.yaml")).dist
}

module "java_layer" {
  source = "../../../../utils/terraform/lambda-layer"

  name                     = coalesce(var.name, local.distro.name)
  description              = "OpenTelemetry Java agent Lambda layer"
  filename                 = coalesce(var.filename, "${path.module}/../build/distributions/${local.distro.name}-layer.zip")
  existing_arn             = var.existing_arn
  compatible_architectures = [var.architecture]
  compatible_runtimes      = split(" ", local.distro.runtimes)
}

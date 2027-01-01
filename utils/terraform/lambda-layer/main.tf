# Copyright The OpenTelemetry Authors
# SPDX-License-Identifier: Apache-2.0

# Reusable Lambda layer module shared by the per-component deploy modules
# (collector, language distros). Either publish a new layer version from a
# local zip or pass through the ARN of an already published layer version,
# so stacks can test locally built layers or released layers unchanged.
resource "aws_lambda_layer_version" "this" {
  count = var.existing_arn == null ? 1 : 0

  layer_name               = var.name
  description              = var.description
  filename                 = var.filename
  source_code_hash         = var.filename == null ? null : filebase64sha256(var.filename)
  compatible_runtimes      = var.compatible_runtimes
  compatible_architectures = var.compatible_architectures

  lifecycle {
    precondition {
      condition     = var.filename != null
      error_message = "Set filename to publish a layer version, or existing_arn to reuse a published layer version."
    }
  }
}

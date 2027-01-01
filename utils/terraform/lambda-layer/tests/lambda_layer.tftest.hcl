# Copyright The OpenTelemetry Authors
# SPDX-License-Identifier: Apache-2.0

mock_provider "aws" {}

run "existing_arn_is_passed_through_without_publishing" {
  command = plan

  variables {
    name         = "opentelemetry-python"
    existing_arn = "arn:aws:lambda:us-east-1:123456789012:layer:opentelemetry-python:1"
  }

  assert {
    condition     = length(aws_lambda_layer_version.this) == 0
    error_message = "No layer version should be published when existing_arn is set."
  }

  assert {
    condition     = output.arn == "arn:aws:lambda:us-east-1:123456789012:layer:opentelemetry-python:1"
    error_message = "The existing layer ARN should be passed through unchanged."
  }
}

run "zip_is_published_as_a_layer_version" {
  command = plan

  variables {
    name                     = "opentelemetry-python"
    filename                 = "tests/fixtures/layer.txt"
    compatible_runtimes      = ["python3.14"]
    compatible_architectures = ["arm64"]
  }

  assert {
    condition     = length(aws_lambda_layer_version.this) == 1
    error_message = "A layer version should be published from the zip when no existing_arn is set."
  }

  assert {
    condition     = aws_lambda_layer_version.this[0].layer_name == "opentelemetry-python"
    error_message = "The published layer should use the configured name."
  }
}

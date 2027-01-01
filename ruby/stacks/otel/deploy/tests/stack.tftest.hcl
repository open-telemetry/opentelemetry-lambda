# Copyright The OpenTelemetry Authors
# SPDX-License-Identifier: Apache-2.0

mock_provider "aws" {
  mock_resource "aws_lambda_layer_version" {
    defaults = { arn = "arn:aws:lambda:us-east-1:123456789012:layer:opentelemetry-ruby:1" }
  }
  mock_resource "aws_iam_role" {
    defaults = { arn = "arn:aws:iam::123456789012:role/test" }
  }
  mock_data "aws_iam_policy_document" {
    defaults = { json = "{}" }
  }
}

run "reuse_published_layers" {
  command   = plan
  providers = { aws = aws }

  variables {
    collector_layer_arn = "arn:aws:lambda:us-east-1:123456789012:layer:otel-collector:3"
    ruby_layer_arn      = "arn:aws:lambda:us-east-1:123456789012:layer:opentelemetry-ruby:2"
  }

  assert {
    condition     = output.collector_layer_arn == var.collector_layer_arn && output.ruby_layer_arn == var.ruby_layer_arn
    error_message = "The stack must reuse both supplied layer versions without local artifacts."
  }

  assert {
    condition     = var.function_project_dir == "function-details" && var.function_handler == "lambda_function.handler" && fileexists("${path.module}/../../../functions/${var.function_project_dir}/handler/lambda_function.rb")
    error_message = "The default handler must point to the Ruby function-details project."
  }
}

run "existing_collector_with_local_ruby_layer" {
  command   = plan
  providers = { aws = aws }

  variables {
    architecture        = "x86_64"
    collector_layer_arn = "arn:aws:lambda:us-east-1:123456789012:layer:otel-collector:3"
    ruby_layer_zip      = "../../../../utils/terraform/lambda-layer/tests/fixtures/layer.txt"
  }

  assert {
    condition     = output.collector_layer_arn == var.collector_layer_arn && module.ruby_layer.layer_name == "opentelemetry-ruby"
    error_message = "A local Ruby layer must be usable alongside the existing collector."
  }
}

run "local_collector_with_published_ruby_and_sample_handler" {
  command   = plan
  providers = { aws = aws }

  variables {
    collector_layer_zip  = "../../../../utils/terraform/lambda-layer/tests/fixtures/layer.txt"
    ruby_layer_arn       = "arn:aws:lambda:us-east-1:123456789012:layer:opentelemetry-ruby:2"
    function_project_dir = "sample"
    function_handler     = "lambda_function.lambda_handler"
  }

  assert {
    condition     = module.collector_layer.layer_name == "otel-collector" && output.ruby_layer_arn == var.ruby_layer_arn
    error_message = "The collector must be independently publishable when reusing a Ruby layer."
  }

  assert {
    condition     = endswith(module.function.local_filename, ".zip")
    error_message = "The alternate handler must produce a package plan."
  }
}

run "publish_both_layers" {
  command   = plan
  providers = { aws = aws }

  variables {
    collector_layer_zip = "../../../../utils/terraform/lambda-layer/tests/fixtures/layer.txt"
    ruby_layer_zip      = "../../../../utils/terraform/lambda-layer/tests/fixtures/layer.txt"
  }

  assert {
    condition     = module.collector_layer.layer_name == "otel-collector" && module.ruby_layer.layer_name == "opentelemetry-ruby"
    error_message = "Both local layer artifacts must be usable without published ARNs."
  }
}

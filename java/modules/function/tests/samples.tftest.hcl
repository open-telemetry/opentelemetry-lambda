# Copyright The OpenTelemetry Authors
# SPDX-License-Identifier: Apache-2.0

mock_provider "aws" {
  mock_resource "aws_api_gateway_rest_api" {
    defaults = { execution_arn = "arn:aws:execute-api:us-east-1:123456789012:abcdefghij" }
  }
  mock_resource "aws_lambda_function" {
    defaults = {
      arn        = "arn:aws:lambda:us-east-1:123456789012:function:test"
      version    = "1"
      invoke_arn = "arn:aws:apigateway:us-east-1:lambda:path/2015-03-31/functions/arn:aws:lambda:us-east-1:123456789012:function:test/invocations"
    }
  }
  mock_resource "aws_lambda_alias" {
    defaults = {
      invoke_arn = "arn:aws:apigateway:us-east-1:lambda:path/2015-03-31/functions/arn:aws:lambda:us-east-1:123456789012:function:test:provisioned/invocations"
    }
  }
  mock_resource "aws_iam_role" {
    defaults = { arn = "arn:aws:iam::123456789012:role/test" }
  }
  mock_data "aws_iam_policy_document" {
    defaults = { json = "{}" }
  }
}

variables {
  name         = "example"
  architecture = "arm64"
  runtime      = "java17"
  layers       = []
  agent        = false
}

run "default_function" {
  command   = plan
  providers = { aws = aws }
  assert {
    condition     = local.jar == "handler" && length(module.api_gateway) == 0 && length(aws_lambda_alias.provisioned) == 0
    error_message = "The default STS handler needs neither a gateway nor provisioned capacity."
  }
}

run "sqs_wrapper" {
  command   = plan
  providers = { aws = aws }
  variables { function_project_dir = "sqs" }
  assert {
    condition     = local.wrapper == "/opt/otel-sqs-handler" && length(module.api_gateway) == 0
    error_message = "The SQS sample needs its event wrapper and no HTTP gateway."
  }
}

run "http_wrapper" {
  command   = plan
  providers = { aws = aws }
  variables { function_project_dir = "okhttp" }
  assert {
    condition     = local.wrapper == "/opt/otel-proxy-handler" && length(module.api_gateway) == 1 && length(aws_lambda_alias.provisioned) == 0
    error_message = "The HTTP sample needs an API Gateway without provisioned capacity."
  }
}

run "aws_sdk_agent" {
  command   = plan
  providers = { aws = aws }
  variables {
    function_project_dir = "aws-sdk"
    agent                = true
  }
  assert {
    condition     = length(module.api_gateway) == 1 && aws_lambda_provisioned_concurrency_config.lambda_api[0].provisioned_concurrent_executions == 2
    error_message = "The AWS SDK agent sample must retain its gateway and two provisioned instances."
  }
}

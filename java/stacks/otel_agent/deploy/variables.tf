# Copyright The OpenTelemetry Authors
# SPDX-License-Identifier: Apache-2.0

variable "name" {
  type        = string
  description = "Name of the function and optional API Gateway"
  default     = "otel-java-function-details"
}

variable "architecture" {
  type        = string
  description = "Instruction set for both layers and the function"
  default     = "arm64"
}

variable "runtime" {
  type        = string
  description = "Lambda runtime supported by the selected distro"
  default     = "java21"
}

variable "function_project_dir" {
  type        = string
  description = "Gradle function project under java/functions"
  default     = "function-details"

  validation {
    condition     = contains(["function-details", "aws-sdk", "okhttp", "sqs"], var.function_project_dir)
    error_message = "Select function-details, aws-sdk, okhttp or sqs."
  }
}

variable "function_handler" {
  type        = string
  description = "Optional Java class and method overriding the selected project entry point"
  default     = null
}

variable "tracing_mode" {
  type        = string
  description = "Lambda tracing mode"
  default     = "PassThrough"
}

variable "environment_variables" {
  type        = map(string)
  description = "Overrides for the Lambda environment"
  default     = {}
}

variable "collector_layer_arn" {
  type        = string
  description = "Existing collector layer version ARN, taking precedence over the local zip"
  default     = null
}

variable "collector_layer_zip" {
  type        = string
  description = "Override the default collector layer build output"
  default     = null
}

variable "sdk_layer_arn" {
  type        = string
  description = "Existing sdk layer version ARN, taking precedence over the local zip"
  default     = null
}

variable "sdk_layer_zip" {
  type        = string
  description = "Override the default sdk layer build output"
  default     = null
}

variable "collector_config_layer_arn" {
  type        = string
  description = "Optional layer containing /opt/config.yaml"
  default     = null
}

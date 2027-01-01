# Copyright The OpenTelemetry Authors
# SPDX-License-Identifier: Apache-2.0

variable "name" {
  type        = string
  description = "Name of the Lambda function created by this stack"
  default     = "otel-python-function-details"
}

variable "architecture" {
  type        = string
  description = "Lambda instruction set architecture (arm64 or x86_64), applied to the function and both layers"
  default     = "arm64"

  validation {
    condition     = contains(["arm64", "x86_64"], var.architecture)
    error_message = "architecture must be arm64 or x86_64."
  }
}

variable "runtime" {
  type        = string
  description = "Python Lambda runtime for the function"
  default     = "python3.14"
}

variable "collector_layer_arn" {
  type        = string
  description = "ARN of an already published collector layer version. When set, no collector layer is published"
  default     = null
}

variable "collector_layer_zip" {
  type        = string
  description = "Path to a locally built collector layer zip to publish. Defaults to the collector build output for the selected architecture"
  default     = null
}

variable "python_layer_arn" {
  type        = string
  description = "ARN of an already published Python layer version. When set, no Python layer is published"
  default     = null
}

variable "python_layer_zip" {
  type        = string
  description = "Path to a locally built Python layer zip to publish. Defaults to the Python distro build output"
  default     = null
}

variable "environment_variables" {
  type        = map(string)
  description = "Extra environment variables for the function, merged over the default execution wrapper"
  default     = {}
}

variable "function_handler" {
  type        = string
  description = "Handler of the function deployed by this stack"
  default     = "lambda_function.lambda_handler"
}

variable "function_source_path" {
  type        = string
  description = "Path to the function source to package. Defaults to the function-details handler; set to deploy a different function with the same layers"
  default     = null
}

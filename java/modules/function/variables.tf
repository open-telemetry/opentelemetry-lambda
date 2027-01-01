# Copyright The OpenTelemetry Authors
# SPDX-License-Identifier: Apache-2.0

variable "name" {
  type        = string
  description = "Lambda function name"
}

variable "architecture" {
  type        = string
  description = "Lambda instruction set"
}

variable "runtime" {
  type        = string
  description = "Java Lambda runtime"
}

variable "agent" {
  type        = bool
  description = "Use the Java agent instead of the wrapper"
}

variable "layers" {
  type        = list(string)
  description = "Ordered Lambda layer version ARNs"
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

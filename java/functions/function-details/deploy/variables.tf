# Copyright The OpenTelemetry Authors
# SPDX-License-Identifier: Apache-2.0

variable "name" {
  type        = string
  description = "Lambda function name"
  default     = "otel-java-function-details"
}

variable "architecture" {
  type        = string
  description = "Lambda instruction set"
  default     = "arm64"
}

variable "runtime" {
  type        = string
  description = "Java Lambda runtime"
  default     = "java17"
}

variable "agent" {
  type        = bool
  default     = false
  description = "Use the Java agent instead of the wrapper"
}

variable "layers" {
  type        = list(string)
  default     = []
  description = "Ordered Lambda layer version ARNs"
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

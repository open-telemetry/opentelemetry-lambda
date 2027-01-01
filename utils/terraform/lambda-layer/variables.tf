# Copyright The OpenTelemetry Authors
# SPDX-License-Identifier: Apache-2.0

variable "name" {
  type        = string
  description = "Name of the Lambda layer to publish"
}

variable "description" {
  type        = string
  description = "Description of the Lambda layer version"
  default     = null
}

variable "filename" {
  type        = string
  description = "Path to the layer zip to publish. Ignored when existing_arn is set"
  default     = null
}

variable "existing_arn" {
  type        = string
  description = "ARN of an already published layer version to reuse instead of publishing filename"
  default     = null
}

variable "compatible_runtimes" {
  type        = list(string)
  description = "Lambda runtimes the layer is compatible with"
  default     = []
}

variable "compatible_architectures" {
  type        = list(string)
  description = "Lambda instruction set architectures the layer is compatible with (arm64 or x86_64)"
  default     = []
}

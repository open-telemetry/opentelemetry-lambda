# Copyright The OpenTelemetry Authors
# SPDX-License-Identifier: Apache-2.0

variable "name" {
  type        = string
  description = "Name of the Python Lambda layer to publish"
  default     = "opentelemetry-python"
}

variable "architecture" {
  type        = string
  description = "Lambda instruction set architecture (arm64 or x86_64)"
  default     = "arm64"

  validation {
    condition     = contains(["arm64", "x86_64"], var.architecture)
    error_message = "architecture must be arm64 or x86_64."
  }
}

variable "filename" {
  type        = string
  description = "Path to the Python layer zip. Defaults to the zip built from this distro"
  default     = null
}

variable "existing_arn" {
  type        = string
  description = "ARN of an already published Python layer version to reuse instead of publishing a zip"
  default     = null
}

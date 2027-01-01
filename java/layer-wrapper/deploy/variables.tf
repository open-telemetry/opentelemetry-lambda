# Copyright The OpenTelemetry Authors
# SPDX-License-Identifier: Apache-2.0

variable "name" {
  type        = string
  description = "Name of the Java wrapper Lambda layer to publish"
  default     = null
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
  description = "Path to the Java wrapper layer zip. Defaults to the zip built from this distro"
  default     = null
}

variable "existing_arn" {
  type        = string
  description = "ARN of an already published Java wrapper layer version to reuse instead of publishing a zip"
  default     = null
}

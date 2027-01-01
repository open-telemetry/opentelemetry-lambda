# Copyright The OpenTelemetry Authors
# SPDX-License-Identifier: Apache-2.0

variable "name" {
  type        = string
  description = "Name of the collector Lambda layer to publish"
  default     = "otel-collector"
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
  description = "Path to the collector layer zip. Defaults to the zip packaged by the collector Makefile for the selected architecture"
  default     = null
}

variable "existing_arn" {
  type        = string
  description = "ARN of an already published collector layer version to reuse instead of publishing a zip"
  default     = null
}

variable "name" {
  type        = string
  description = "Name of the function-details Lambda function"
  default     = "otel-nodejs-function-details"
}

variable "architecture" {
  type        = string
  description = "Lambda instruction set architecture (arm64 or x86_64)"
  default     = "arm64"
}

variable "runtime" {
  type        = string
  description = "Lambda runtime for the integration test handler"
  default     = "nodejs24.x"
}

variable "layers" {
  type        = list(string)
  description = "Layer version ARNs supplied by the calling stack, in order"
  default     = []
}

variable "environment_variables" {
  type        = map(string)
  description = "Environment variables supplied by the calling stack, including any execution wrapper"
  default     = {}
}

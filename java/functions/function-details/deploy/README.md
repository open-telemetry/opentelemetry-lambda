# OpenTelemetry Java Function Details - Lambda Function (Terraform Deployment)

<!-- BEGIN_TF_DOCS -->

## Requirements

No requirements.

## Providers

No providers.

## Modules

| Name | Source | Version |
| ---- | ------ | ------- |
| <a name="module_function"></a> [function](#module\_function) | ../../../modules/function | n/a |

## Resources

No resources.

## Inputs

| Name | Description | Type | Default | Required |
| ---- | ----------- | ---- | ------- | :------: |
| <a name="input_agent"></a> [agent](#input\_agent) | Use the Java agent instead of the wrapper | `bool` | `false` | no |
| <a name="input_architecture"></a> [architecture](#input\_architecture) | Lambda instruction set | `string` | `"arm64"` | no |
| <a name="input_environment_variables"></a> [environment\_variables](#input\_environment\_variables) | Overrides for the Lambda environment | `map(string)` | `{}` | no |
| <a name="input_function_handler"></a> [function\_handler](#input\_function\_handler) | Optional Java class and method overriding the selected project entry point | `string` | `null` | no |
| <a name="input_layers"></a> [layers](#input\_layers) | Ordered Lambda layer version ARNs | `list(string)` | `[]` | no |
| <a name="input_name"></a> [name](#input\_name) | Lambda function name | `string` | `"otel-java-function-details"` | no |
| <a name="input_runtime"></a> [runtime](#input\_runtime) | Java Lambda runtime | `string` | `"java17"` | no |
| <a name="input_tracing_mode"></a> [tracing\_mode](#input\_tracing\_mode) | Lambda tracing mode | `string` | `"PassThrough"` | no |

## Outputs

| Name | Description |
| ---- | ----------- |
| <a name="output_api-gateway-url"></a> [api-gateway-url](#output\_api-gateway-url) | n/a |
| <a name="output_function_name"></a> [function\_name](#output\_function\_name) | n/a |
| <a name="output_function_role_name"></a> [function\_role\_name](#output\_function\_role\_name) | n/a |
| <a name="output_log_group_name"></a> [log\_group\_name](#output\_log\_group\_name) | n/a |

<!-- END_TF_DOCS -->

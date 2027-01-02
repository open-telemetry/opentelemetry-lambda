# OpenTelemetry Java Agent - Lambda Stack (Terraform Deployment)

<!-- BEGIN_TF_DOCS -->

## Requirements

No requirements.

## Providers

No providers.

## Modules

| Name | Source | Version |
| ---- | ------ | ------- |
| <a name="module_collector_layer"></a> [collector\_layer](#module\_collector\_layer) | ../../../../collector/deploy | n/a |
| <a name="module_function"></a> [function](#module\_function) | ../../../modules/function | n/a |
| <a name="module_java_layer"></a> [java\_layer](#module\_java\_layer) | ../../../distros/otel_agent/deploy | n/a |

## Resources

No resources.

## Inputs

| Name | Description | Type | Default | Required |
| ---- | ----------- | ---- | ------- | :------: |
| <a name="input_architecture"></a> [architecture](#input\_architecture) | Instruction set for both layers and the function | `string` | `"arm64"` | no |
| <a name="input_collector_config_layer_arn"></a> [collector\_config\_layer\_arn](#input\_collector\_config\_layer\_arn) | Optional layer containing /opt/config.yaml | `string` | `null` | no |
| <a name="input_collector_layer_arn"></a> [collector\_layer\_arn](#input\_collector\_layer\_arn) | Existing collector layer version ARN, taking precedence over the local zip | `string` | `null` | no |
| <a name="input_collector_layer_zip"></a> [collector\_layer\_zip](#input\_collector\_layer\_zip) | Override the default collector layer build output | `string` | `null` | no |
| <a name="input_environment_variables"></a> [environment\_variables](#input\_environment\_variables) | Overrides for the Lambda environment | `map(string)` | `{}` | no |
| <a name="input_function_handler"></a> [function\_handler](#input\_function\_handler) | Optional Java class and method overriding the selected project entry point | `string` | `null` | no |
| <a name="input_function_project_dir"></a> [function\_project\_dir](#input\_function\_project\_dir) | Gradle function project under java/functions | `string` | `"function-details"` | no |
| <a name="input_name"></a> [name](#input\_name) | Name of the function and optional API Gateway | `string` | `"otel-java-function-details"` | no |
| <a name="input_runtime"></a> [runtime](#input\_runtime) | Lambda runtime supported by the selected distro | `string` | `"java21"` | no |
| <a name="input_sdk_layer_arn"></a> [sdk\_layer\_arn](#input\_sdk\_layer\_arn) | Existing sdk layer version ARN, taking precedence over the local zip | `string` | `null` | no |
| <a name="input_sdk_layer_zip"></a> [sdk\_layer\_zip](#input\_sdk\_layer\_zip) | Override the default sdk layer build output | `string` | `null` | no |
| <a name="input_tracing_mode"></a> [tracing\_mode](#input\_tracing\_mode) | Lambda tracing mode | `string` | `"PassThrough"` | no |

## Outputs

| Name | Description |
| ---- | ----------- |
| <a name="output_api-gateway-url"></a> [api-gateway-url](#output\_api-gateway-url) | n/a |
| <a name="output_collector_layer_arn"></a> [collector\_layer\_arn](#output\_collector\_layer\_arn) | n/a |
| <a name="output_function_name"></a> [function\_name](#output\_function\_name) | n/a |
| <a name="output_function_role_name"></a> [function\_role\_name](#output\_function\_role\_name) | n/a |
| <a name="output_log_group_name"></a> [log\_group\_name](#output\_log\_group\_name) | n/a |
| <a name="output_sdk_layer_arn"></a> [sdk\_layer\_arn](#output\_sdk\_layer\_arn) | n/a |

<!-- END_TF_DOCS -->

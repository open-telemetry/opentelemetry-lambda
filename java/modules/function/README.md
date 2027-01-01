<!-- BEGIN_TF_DOCS -->

## Requirements

No requirements.

## Providers

| Name | Version |
| ---- | ------- |
| <a name="provider_aws"></a> [aws](#provider\_aws) | n/a |

## Modules

| Name | Source | Version |
| ---- | ------ | ------- |
| <a name="module_api_gateway"></a> [api\_gateway](#module\_api\_gateway) | ../../../utils/terraform/api-gateway-proxy | n/a |
| <a name="module_function"></a> [function](#module\_function) | terraform-aws-modules/lambda/aws | 8.13.4 |

## Resources

| Name | Type |
| ---- | ---- |
| [aws_lambda_alias.provisioned](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/lambda_alias) | resource |
| [aws_lambda_provisioned_concurrency_config.lambda_api](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/lambda_provisioned_concurrency_config) | resource |

## Inputs

| Name | Description | Type | Default | Required |
| ---- | ----------- | ---- | ------- | :------: |
| <a name="input_agent"></a> [agent](#input\_agent) | Use the Java agent instead of the wrapper | `bool` | n/a | yes |
| <a name="input_architecture"></a> [architecture](#input\_architecture) | Lambda instruction set | `string` | n/a | yes |
| <a name="input_environment_variables"></a> [environment\_variables](#input\_environment\_variables) | Overrides for the Lambda environment | `map(string)` | `{}` | no |
| <a name="input_function_handler"></a> [function\_handler](#input\_function\_handler) | Optional Java class and method overriding the selected project entry point | `string` | `null` | no |
| <a name="input_function_project_dir"></a> [function\_project\_dir](#input\_function\_project\_dir) | Gradle function project under java/functions | `string` | `"function-details"` | no |
| <a name="input_layers"></a> [layers](#input\_layers) | Ordered Lambda layer version ARNs | `list(string)` | n/a | yes |
| <a name="input_name"></a> [name](#input\_name) | Lambda function name | `string` | n/a | yes |
| <a name="input_runtime"></a> [runtime](#input\_runtime) | Java Lambda runtime | `string` | n/a | yes |
| <a name="input_tracing_mode"></a> [tracing\_mode](#input\_tracing\_mode) | Lambda tracing mode | `string` | `"PassThrough"` | no |

## Outputs

| Name | Description |
| ---- | ----------- |
| <a name="output_api-gateway-url"></a> [api-gateway-url](#output\_api-gateway-url) | n/a |
| <a name="output_function_name"></a> [function\_name](#output\_function\_name) | n/a |
| <a name="output_function_role_name"></a> [function\_role\_name](#output\_function\_role\_name) | n/a |
| <a name="output_log_group_name"></a> [log\_group\_name](#output\_log\_group\_name) | n/a |

<!-- END_TF_DOCS -->
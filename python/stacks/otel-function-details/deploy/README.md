# python/stacks/otel-function-details/deploy

<!-- BEGIN_TF_DOCS -->

## Requirements

No requirements.

## Providers

No providers.

## Modules

| Name | Source | Version |
|------|--------|---------|
| <a name="module_collector_layer"></a> [collector\_layer](#module\_collector\_layer) | ../../../../collector/deploy | n/a |
| <a name="module_function"></a> [function](#module\_function) | terraform-aws-modules/lambda/aws | 8.13.4 |
| <a name="module_python_layer"></a> [python\_layer](#module\_python\_layer) | ../../../distros/otel/deploy | n/a |

## Resources

No resources.

## Inputs

| Name | Description | Type | Default | Required |
|------|-------------|------|---------|:--------:|
| <a name="input_architecture"></a> [architecture](#input\_architecture) | Lambda instruction set architecture (arm64 or x86\_64), applied to the function and both layers | `string` | `"arm64"` | no |
| <a name="input_collector_layer_arn"></a> [collector\_layer\_arn](#input\_collector\_layer\_arn) | ARN of an already published collector layer version. When set, no collector layer is published | `string` | `null` | no |
| <a name="input_collector_layer_zip"></a> [collector\_layer\_zip](#input\_collector\_layer\_zip) | Path to a locally built collector layer zip to publish. Defaults to the collector build output for the selected architecture | `string` | `null` | no |
| <a name="input_environment_variables"></a> [environment\_variables](#input\_environment\_variables) | Extra environment variables for the function, merged over the default execution wrapper | `map(string)` | `{}` | no |
| <a name="input_function_handler"></a> [function\_handler](#input\_function\_handler) | Handler of the function deployed by this stack | `string` | `"lambda_function.lambda_handler"` | no |
| <a name="input_function_project_dir"></a> [function\_project\_dir](#input\_function\_project\_dir) | Name of the function project directory (within the functions directory) containing the function source code to package. | `string` | `"function-details"` | no |
| <a name="input_name"></a> [name](#input\_name) | Name of the Lambda function created by this stack | `string` | `"otel-python-function-details"` | no |
| <a name="input_python_layer_arn"></a> [python\_layer\_arn](#input\_python\_layer\_arn) | ARN of an already published Python layer version. When set, no Python layer is published | `string` | `null` | no |
| <a name="input_python_layer_zip"></a> [python\_layer\_zip](#input\_python\_layer\_zip) | Path to a locally built Python layer zip to publish. Defaults to the Python distro build output | `string` | `null` | no |
| <a name="input_runtime"></a> [runtime](#input\_runtime) | Python Lambda runtime for the function | `string` | `"python3.14"` | no |

## Outputs

| Name | Description |
|------|-------------|
| <a name="output_collector_layer_arn"></a> [collector\_layer\_arn](#output\_collector\_layer\_arn) | Collector layer version ARN attached to the function |
| <a name="output_function_name"></a> [function\_name](#output\_function\_name) | Name of the Lambda function created by this stack |
| <a name="output_log_group_name"></a> [log\_group\_name](#output\_log\_group\_name) | CloudWatch log group for the function |
| <a name="output_python_layer_arn"></a> [python\_layer\_arn](#output\_python\_layer\_arn) | Python layer version ARN attached to the function |

<!-- END_TF_DOCS -->

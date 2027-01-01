# python/functions/function-details/deploy

<!-- BEGIN_TF_DOCS -->

## Requirements

No requirements.

## Providers

No providers.

## Modules

| Name | Source | Version |
|------|--------|---------|
| <a name="module_function_details"></a> [function\_details](#module\_function\_details) | terraform-aws-modules/lambda/aws | 8.13.4 |

## Resources

No resources.

## Inputs

| Name | Description | Type | Default | Required |
|------|-------------|------|---------|:--------:|
| <a name="input_architecture"></a> [architecture](#input\_architecture) | Lambda instruction set architecture (arm64 or x86\_64) | `string` | `"arm64"` | no |
| <a name="input_environment_variables"></a> [environment\_variables](#input\_environment\_variables) | Environment variables supplied by the calling stack, including any execution wrapper | `map(string)` | `{}` | no |
| <a name="input_layers"></a> [layers](#input\_layers) | Layer version ARNs supplied by the calling stack, in order | `list(string)` | `[]` | no |
| <a name="input_name"></a> [name](#input\_name) | Name of the function-details Lambda function | `string` | `"otel-python-function-details"` | no |
| <a name="input_runtime"></a> [runtime](#input\_runtime) | Lambda runtime for the integration test handler | `string` | `"python3.14"` | no |

## Outputs

| Name | Description |
|------|-------------|
| <a name="output_function_name"></a> [function\_name](#output\_function\_name) | n/a |
| <a name="output_log_group_name"></a> [log\_group\_name](#output\_log\_group\_name) | n/a |

<!-- END_TF_DOCS -->

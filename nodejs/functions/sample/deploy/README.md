# nodejs/functions/sample/deploy

<!-- BEGIN_TF_DOCS -->

## Requirements

No requirements.

## Providers

| Name | Version |
|------|---------|
| <a name="provider_aws"></a> [aws](#provider\_aws) | 6.75.0 |

## Modules

| Name | Source | Version |
|------|--------|---------|
| <a name="module_hello-lambda-function"></a> [hello-lambda-function](#module\_hello-lambda-function) | terraform-aws-modules/lambda/aws | 8.13.4 |

## Resources

| Name | Type |
|------|------|
| [aws_lambda_permission.function_url](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/lambda_permission) | resource |
| [aws_lambda_permission.function_url_invoke](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/lambda_permission) | resource |
| [aws_region.current](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/data-sources/region) | data source |

## Inputs

| Name | Description | Type | Default | Required |
|------|-------------|------|---------|:--------:|
| <a name="input_account_id"></a> [account\_id](#input\_account\_id) | AWS account ID where the Lambda layers are published | `string` | `"184161586896"` | no |
| <a name="input_architecture"></a> [architecture](#input\_architecture) | Lambda function architecture, valid values are arm64 or x86\_64 | `string` | `"arm64"` | no |
| <a name="input_collector_layer_version"></a> [collector\_layer\_version](#input\_collector\_layer\_version) | Collector layer version, see latest releases here: https://github.com/open-telemetry/opentelemetry-lambda/releases | `string` | `"0_15_0"` | no |
| <a name="input_name"></a> [name](#input\_name) | Name of created function | `string` | `"hello-nodejs-awssdk"` | no |
| <a name="input_nodejs_layer_version"></a> [nodejs\_layer\_version](#input\_nodejs\_layer\_version) | Node.js layer version, see latest releases here: https://github.com/open-telemetry/opentelemetry-lambda/releases | `string` | `"0_14_0"` | no |
| <a name="input_runtime"></a> [runtime](#input\_runtime) | NodeJS runtime version used for sample Lambda Function | `string` | `"nodejs22.x"` | no |
| <a name="input_tracing_mode"></a> [tracing\_mode](#input\_tracing\_mode) | Lambda function tracing mode | `string` | `"PassThrough"` | no |

## Outputs

| Name | Description |
|------|-------------|
| <a name="output_function-url"></a> [function-url](#output\_function-url) | n/a |
| <a name="output_function_role_name"></a> [function\_role\_name](#output\_function\_role\_name) | n/a |

<!-- END_TF_DOCS -->

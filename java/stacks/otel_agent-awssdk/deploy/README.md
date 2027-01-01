# java/stacks/otel_agent-awssdk/deploy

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
| <a name="module_api-gateway"></a> [api-gateway](#module\_api-gateway) | ../../../../utils/terraform/api-gateway-proxy | n/a |
| <a name="module_hello-lambda-function"></a> [hello-lambda-function](#module\_hello-lambda-function) | terraform-aws-modules/lambda/aws | 8.13.4 |

## Resources

| Name | Type |
|------|------|
| [aws_lambda_alias.provisioned](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/lambda_alias) | resource |
| [aws_lambda_provisioned_concurrency_config.lambda_api](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/lambda_provisioned_concurrency_config) | resource |

## Inputs

| Name | Description | Type | Default | Required |
|------|-------------|------|---------|:--------:|
| <a name="input_architecture"></a> [architecture](#input\_architecture) | Lambda function architecture, valid values are arm64 or x86\_64 | `string` | `"x86_64"` | no |
| <a name="input_collector_config_layer_arn"></a> [collector\_config\_layer\_arn](#input\_collector\_config\_layer\_arn) | ARN for the Lambda layer containing the OpenTelemetry collector configuration file | `string` | n/a | yes |
| <a name="input_collector_layer_arn"></a> [collector\_layer\_arn](#input\_collector\_layer\_arn) | ARN for the Lambda layer containing the OpenTelemetry collector extension | `string` | n/a | yes |
| <a name="input_name"></a> [name](#input\_name) | Name of created function and API Gateway | `string` | `"hello-java-awssdk-agent"` | no |
| <a name="input_runtime"></a> [runtime](#input\_runtime) | java agent runtime used for sample Lambda Function | `string` | `"java11"` | no |
| <a name="input_sdk_layer_arn"></a> [sdk\_layer\_arn](#input\_sdk\_layer\_arn) | ARN for the Lambda layer containing the OpenTelemetry Java Agent | `string` | n/a | yes |
| <a name="input_tracing_mode"></a> [tracing\_mode](#input\_tracing\_mode) | Lambda function tracing mode | `string` | `"PassThrough"` | no |

## Outputs

| Name | Description |
|------|-------------|
| <a name="output_api-gateway-url"></a> [api-gateway-url](#output\_api-gateway-url) | n/a |
| <a name="output_function_role_name"></a> [function\_role\_name](#output\_function\_role\_name) | n/a |

<!-- END_TF_DOCS -->

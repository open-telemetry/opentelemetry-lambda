# utils/terraform/lambda-layer

<!-- BEGIN_TF_DOCS -->

## Requirements

No requirements.

## Providers

| Name | Version |
|------|---------|
| <a name="provider_aws"></a> [aws](#provider\_aws) | n/a |

## Modules

No modules.

## Resources

| Name | Type |
|------|------|
| [aws_lambda_layer_version.this](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/lambda_layer_version) | resource |

## Inputs

| Name | Description | Type | Default | Required |
|------|-------------|------|---------|:--------:|
| <a name="input_compatible_architectures"></a> [compatible\_architectures](#input\_compatible\_architectures) | Lambda instruction set architectures the layer is compatible with (arm64 or x86\_64) | `list(string)` | `[]` | no |
| <a name="input_compatible_runtimes"></a> [compatible\_runtimes](#input\_compatible\_runtimes) | Lambda runtimes the layer is compatible with | `list(string)` | `[]` | no |
| <a name="input_description"></a> [description](#input\_description) | Description of the Lambda layer version | `string` | `null` | no |
| <a name="input_existing_arn"></a> [existing\_arn](#input\_existing\_arn) | ARN of an already published layer version to reuse instead of publishing filename | `string` | `null` | no |
| <a name="input_filename"></a> [filename](#input\_filename) | Path to the layer zip to publish. Ignored when existing\_arn is set | `string` | `null` | no |
| <a name="input_name"></a> [name](#input\_name) | Name of the Lambda layer to publish | `string` | n/a | yes |

## Outputs

| Name | Description |
|------|-------------|
| <a name="output_arn"></a> [arn](#output\_arn) | Layer version ARN, whether newly published or passed through |
| <a name="output_layer_name"></a> [layer\_name](#output\_layer\_name) | Name of the Lambda layer |

<!-- END_TF_DOCS -->

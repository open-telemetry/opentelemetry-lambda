# collector/deploy

<!-- BEGIN_TF_DOCS -->

## Requirements

No requirements.

## Providers

No providers.

## Modules

| Name | Source | Version |
|------|--------|---------|
| <a name="module_collector_layer"></a> [collector\_layer](#module\_collector\_layer) | ../../utils/terraform/lambda-layer | n/a |

## Resources

No resources.

## Inputs

| Name | Description | Type | Default | Required |
|------|-------------|------|---------|:--------:|
| <a name="input_architecture"></a> [architecture](#input\_architecture) | Lambda instruction set architecture (arm64 or x86\_64) | `string` | `"arm64"` | no |
| <a name="input_existing_arn"></a> [existing\_arn](#input\_existing\_arn) | ARN of an already published collector layer version to reuse instead of publishing a zip | `string` | `null` | no |
| <a name="input_filename"></a> [filename](#input\_filename) | Path to the collector layer zip. Defaults to the zip packaged by the collector Makefile for the selected architecture | `string` | `null` | no |
| <a name="input_name"></a> [name](#input\_name) | Name of the collector Lambda layer to publish | `string` | `"otel-collector"` | no |

## Outputs

| Name | Description |
|------|-------------|
| <a name="output_arn"></a> [arn](#output\_arn) | Collector layer version ARN |
| <a name="output_layer_name"></a> [layer\_name](#output\_layer\_name) | Name of the collector Lambda layer |

<!-- END_TF_DOCS -->

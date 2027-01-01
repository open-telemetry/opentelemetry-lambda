# Python Terraform stack

Deploys the OpenTelemetry Python distro on Lambda as one stack:

- the collector layer, imported from [`collector/deploy`](../../../collector/deploy)
- the Python layer, imported from [`python/distros/otel/deploy`](../../distros/otel/deploy)
- a configurable function, defaulting to
  [`function-details`](../../functions/function-details/deploy), with both
  layers attached and `AWS_LAMBDA_EXEC_WRAPPER=/opt/otel-handler` set

Each component keeps its Terraform in its own folder and shares the
[`utils/terraform/lambda-layer`](../../../utils/terraform/lambda-layer)
module, so future per-language stacks can compose the same pieces instead of
duplicating them. The `function-details` module is unchanged: layers can
still be tested as before by passing layer ARNs to it directly.

## Usage

Build the layer zips (collector: `make -C collector package`, Python distro
build), then from `deploy/`:

```sh
tofu init
tofu apply
```

By default the stack publishes the locally built zips
(`collector/build/opentelemetry-collector-layer-<arch>.zip` and
`python/distros/otel/build/opentelemetry-python-layer.zip`). To reuse
already published layers instead, pass their ARNs:

```sh
tofu apply \
  -var collector_layer_arn=<collector layer version ARN> \
  -var python_layer_arn=<python layer version ARN>
```

Useful variables: `name`, `architecture` (`arm64`/`x86_64`), `runtime`,
`collector_layer_zip`, `python_layer_zip` and `environment_variables`
(merged over the default execution wrapper). See
[`deploy/variables.tf`](deploy/variables.tf) for the full list.

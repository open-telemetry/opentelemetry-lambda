# Ruby Lambda stack

This stack combines the collector and Ruby layers with a Ruby function.
It defaults to the function-details handler on Ruby 3.3 and arm64.

For each layer, supply an existing version ARN or build the layer first.
An ARN takes precedence over a local archive. The default paths are relative
to the repository root.

| Layer | Published version | Local override | Default build output |
| --- | --- | --- | --- |
| Ruby | `ruby_layer_arn` | `ruby_layer_zip` | `ruby/distros/otel/build/opentelemetry-ruby-layer.zip` |
| Collector | `collector_layer_arn` | `collector_layer_zip` | `collector/build/opentelemetry-collector-layer-{arm64,amd64}.zip` |

Match both layers to the function architecture. The collector uses the
`amd64` archive for Lambda's `x86_64` architecture.

To select another handler, set both inputs together. For example, the
following values package the handler under `ruby/functions/sample/handler`.

```hcl
function_project_dir = "sample"
function_handler     = "lambda_function.lambda_handler"
```

The stack packages the handler directory only. It does not create the sample
deployment's public URL or extra IAM policies. The execution wrapper defaults
to `/opt/otel-handler` and can be overridden via `environment_variables`.

For standalone function testing with a custom layer list, continue to use
`ruby/functions/function-details/deploy`.

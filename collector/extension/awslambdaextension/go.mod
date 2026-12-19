module github.com/open-telemetry/opentelemetry-lambda/collector/extension/awslambdaextension

go 1.26.0

require (
	go.uber.org/goleak v1.3.0
	go.uber.org/zap v1.28.0
)

require go.yaml.in/yaml/v3 v3.0.5 // indirect

require (
	github.com/golang-collections/go-datastructures v0.0.0-20150211160725-59788d5eb259
	github.com/stretchr/testify v1.12.1
	go.uber.org/multierr v1.10.0 // indirect
)

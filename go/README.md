# OpenTelemetry Lambda Go

Examples of Go applications on AWS Lambda with OpenTelemetry.

## Provided SDK

[OpenTelemetry Lambda SDK for Go](https://github.com/open-telemetry/opentelemetry-go-contrib/tree/main/instrumentation/github.com/aws/aws-lambda-go/otellambda) includes tracing APIs to instrument Lambda handler.
For other instrumentations, such as http, you'll need to include the corresponding library instrumentation from the [instrumentation project](https://github.com/open-telemetry/opentelemetry-go) and modify your code to use it in your function.

## Sample application

The [sample application](functions/sample/handler/function.go) shows the manual instrumentations of OpenTelemetry Lambda Go SDK for traces, metrics, and logs (via OTLP gRPC and `otelslog`) on a Lambda handler that triggers downstream requests to AWS S3 and HTTP. It bundles a sample-local [collector configuration](functions/sample/collector.yaml) with `traces`, `metrics`, and `logs` pipelines via `OPENTELEMETRY_COLLECTOR_CONFIG_URI`.

# OpenTelemetry Lambda .NET

NuGet package for running .NET applications on AWS Lambda with OpenTelemetry.

## Provided SDK

[OpenTelemetry Lambda SDK for .NET](https://github.com/open-telemetry/opentelemetry-dotnet-contrib/tree/main/src/OpenTelemetry.Instrumentation.AWSLambda) includes tracing APIs to instrument Lambda handlers and is provided on [NuGet](https://www.nuget.org/packages/OpenTelemetry.Instrumentation.AWSLambda).
For other instrumentations, such as HTTP, you'll need to include the corresponding library instrumentation from the [instrumentation project](https://github.com/open-telemetry/opentelemetry-dotnet) and modify your code to initialize it in your function.

## Sample application

The [sample application](functions/sample/handler/Function.cs) shows the manual instrumentations of OpenTelemetry Lambda .NET SDK on a Lambda handler that triggers a downstream request to AWS S3.

For a local smoke test without AWS credentials, invoke the function through SAM Local
with `{"smoke_test":true}` as the event. The handler still runs through the tracing
wrapper and returns `Hello Validator!` while skipping the S3 call. Normal requests
and deployed invocations still list buckets.

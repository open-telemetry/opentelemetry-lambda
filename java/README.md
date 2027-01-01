# OpenTelemetry Lambda Java

Layers for running Java applications on AWS Lambda with OpenTelemetry.

## Prerequisites

- Supports Lambda functions using Java 8 (java8.al2) and later
- The deprecated runtime Java 8 (java8) is not supported as it does not support [exec wrappers](https://docs.aws.amazon.com/lambda/latest/dg/runtimes-modify.html#runtime-wrapper).

## Provided layers

Two types of layers are provided

### Java agent

The [OpenTelemetry Java Agent](https://github.com/open-telemetry/opentelemetry-java-instrumentation)
is bundled into the base of the layer and can be loaded into a Lambda function by specifying the
`AWS_LAMBDA_EXEC_WRAPPER=/opt/otel-handler` in your Lambda configuration. The agent will be automatically
loaded and instrument your application for all supported libraries.

Note, automatic instrumentation has a notable impact on startup time on AWS Lambda and you will
generally need to use this along with provisioned concurrency and warmup requests to serve production
requests without causing timeouts on initial requests while it initializes.

#### Fast startup for Java agent

Fast startup mode is disabled by default but can be enabled by specifying the `OTEL_JAVA_AGENT_FAST_STARTUP_ENABLED=true`
in your Lambda configuration.

When fast startup mode is enabled, **JIT** (Just-In-Time) **Tiered compilation** is configured to stop at level 1
and bytecode verification is disabled. So, the JVM uses the **C1** compiler which is optimized for fast start-up time.
This compiler (**C1**) quickly produces optimized native code
but it does not generate any profiling data and never uses the **C2** compiler
which optimized for the best overall performance but uses more memory and takes a longer time to achieve it.
Therefore, this option is not enabled by default and needs to be enabled by the user explicitly
by taking care of the behavioural change mentioned above.

For more information about the idea behind this optimization, you can check the following resources:

- https://aws.amazon.com/tr/blogs/compute/optimizing-aws-lambda-function-performance-for-java/
- https://aws.amazon.com/tr/blogs/compute/increasing-performance-of-java-aws-lambda-functions-using-tiered-compilation/

### Wrapper

[OpenTelemetry Lambda Instrumentation](https://github.com/open-telemetry/opentelemetry-java-instrumentation/tree/main/instrumentation/aws-lambda)
and [OpenTelemetry SDK](https://github.com/open-telemetry/opentelemetry-java) are bundled into the
`java/lib` directory to be available on the classpath of the Lambda function. No code change is
needed to instrument the execution of your function, but you will need to set the `AWS_LAMBDA_EXEC_WRAPPER`
environment variable pointing to the appropriate wrapper for the type of handler.

- `/opt/otel-handler` - for wrapping regular handlers (implementing RequestHandler)
- `/opt/otel-sqs-handler` - for wrapping SQS-triggered function handlers (implementing RequestHandler)
- `/opt/otel-proxy-handler` - for wrapping regular handlers (implementing RequestHandler) proxied through API Gateway, enabling HTTP context propagation
- `/opt/otel-stream-handler` - for wrapping streaming handlers (implementing RequestStreamHandler), enabling HTTP context propagation for HTTP requests

[AWS SDK instrumentation](https://github.com/open-telemetry/opentelemetry-java-instrumentation/tree/main/instrumentation/aws-sdk/aws-sdk-2.2/library) is also
included and loaded automatically if you use the AWS SDK.

For any other library, such as OkHttp, you will need to include the corresponding library instrumentation
from the [instrumentation project](https://github.com/open-telemetry/opentelemetry-java-instrumentation) and
modify your code to initialize it in your function.

## Configuring Context Propagators

### If you emit your traces to AWS X-Ray (instead of a third-party service) and have enabled X-Ray Active Tracing

Please use the following environment variable for your lambda:
`OTEL_PROPAGATORS=tracecontext,baggage,xray-lambda`

### If you emit your traces to another system besides AWS X-Ray (Default Setting)

The following propagators are configured by default, but you can use this environment variable to customize it:
`OTEL_PROPAGATORS=tracecontext,baggage,xray`

For more information please read: https://opentelemetry.io/docs/specs/semconv/faas/aws-lambda

## Building

Run `./gradlew build` in the `java` directory to build the projects in the composite build.
To refresh their dependency locks, run `./gradlew :dependencies --write-locks` there.
The function-details handler is a separate build. Run the same commands in
`java/functions/function-details/handler` to build it and refresh its lockfile.

To build the Java Agent layer, run

```shell
./gradlew :otel_agent:build
```

The layer zip file will be present at `./distros/otel_agent/build/distributions/opentelemetry-javaagent-layer.zip`.

To build the wrapper layer, run

```shell
./gradlew :layer-wrapper:build
```

The layer zip file will be present at `./layer-wrapper/build/distributions/opentelemetry-javawrapper-layer.zip`.

### Build a single layer in Docker

Copy `gradlew` and `gradle/wrapper/` into the image, preserving their paths.
Copy the directories for the layer you need and run the corresponding command.

| Layer | Directories | Command |
| --- | --- | --- |
| Agent | `distros/otel_agent/` | `./gradlew -p distros/otel_agent assemble` |
| Wrapper | `layer-wrapper/` and `awssdk-autoconfigure/` side by side | `./gradlew -p layer-wrapper assemble` |

If the image includes the [Gradle version pinned by the wrapper](gradle/wrapper/gradle-wrapper.properties),
skip copying the wrapper files and use `gradle` in place of `./gradlew`.

## Sample applications

Sample applications are provided to show usage the above layers.

- [Application using AWS SDK](./functions/aws-sdk) - shows how both the wrapper and agent can be used
  with an application using AWS SDK without code change.

- [Application using OkHttp](./functions/okhttp) - shows the manual initialization of OkHttp
  library instrumentation for use with the wrapper. The agent would be usable without such a code change
  at the expense of the cold start overhead it introduces.

## Terraform stacks

From the Java directory, build a handler with
`./gradlew -p functions/function-details/handler shadowJar`. Substitute the
project name from the table for a different sample. The stack reads the
shadow JAR from that project's `handler/build/libs` directory.

Use `stacks/otel/deploy` for the wrapper (Java 17) or
`stacks/otel_agent/deploy` for the agent (Java 21). Both default to
`function-details` on arm64. Each stack composes the collector, its own
language layer, and the shared function module. For each layer, supply an
existing version ARN (`collector_layer_arn`, `sdk_layer_arn`) or build its
ZIP first. Override archive paths with `collector_layer_zip` and
`sdk_layer_zip`. Published ARNs take precedence. Match the selected
architecture and runtime to your artifacts.

| Previous stack | New stack | `function_project_dir` | Additional resources |
| --- | --- | --- | --- |
| otel-awssdk | otel | aws-sdk | API Gateway, S3 bucket listing |
| otel-okhttp | otel | okhttp | API Gateway |
| otel-sqs | otel | sqs | No event source mapping |
| otel_agent-function-details | otel_agent | function-details | None |
| otel_agent-awssdk | otel_agent | aws-sdk | API Gateway, S3 bucket listing, alias with two provisioned instances |
| otel_agent-sqs | otel_agent | sqs | No event source mapping |

For example, to use a published collector and wrapper with the SQS handler,
build the SQS JAR and set these inputs in the wrapper stack.

```hcl
name                 = "otel-java-sqs"
function_project_dir = "sqs"
collector_layer_arn  = "<collector version ARN>"
sdk_layer_arn        = "<Java wrapper version ARN>"
```

The handler class follows the project. Override it with `function_handler`
for a different entry point in the same JAR. Use `environment_variables`
to override instrumentation defaults. The agent accepts an optional
`collector_config_layer_arn` containing `/opt/config.yaml`.

**Existing deployments:** The stack paths, module addresses and defaults
have changed. Keep each deployment's state separate. Preserve its name,
architecture and runtime where compatible, and review a state migration
plan before applying. Switching directories alone does not migrate resources.
The AWS SDK agent example incurs provisioned concurrency charges. The HTTP
samples create API endpoints. Neither is enabled by the default project.

Each sample also has a standalone deployment in `functions/<project>/deploy`.
Build the handler JAR first and pass the matching layer ARNs in `layers`.
Set `agent = true` for agent instrumentation. The individual deployments
and both stacks use `modules/function` for the Lambda configuration.

To test sample selection without building JARs or connecting to AWS, run
`terraform init -backend=false` and `terraform test` in `modules/function`.
The same commands work with `tofu`. These tests use a mocked AWS provider
and plan only. Build the selected JAR before planning a real stack.

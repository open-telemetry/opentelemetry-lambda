# OpenTelemetry Lambda Ruby

Scripts and files used to build AWS Lambda Layers for running OpenTelemetry on AWS Lambda for Ruby.

**Requirement**
* Ruby 3.3.0/3.4.0
* [SAM CLI](https://docs.aws.amazon.com/serverless-application-model/latest/developerguide/serverless-sam-cli-install.html)
* [AWS CLI](https://docs.aws.amazon.com/cli/latest/userguide/install-cliv2.html)
* [Go](https://go.dev/doc/install)
* [Docker](https://docs.docker.com/get-docker)

**Building Lambda Ruby Layer With OpenTelemetry Ruby Dependencies**

1. Run build script from `distros/otel`

```bash
./build.sh
```

Layer is stored in `distros/otel/build` folder

**Running the tests**

From the `ruby` directory, install the shared development gems and run the tests of every project:

```bash
bundle install
bundle exec rake test
```

Every directory in `distros` that has a `Rakefile` is included.

**Default GEM_PATH**

The [default GEM_PATH](https://docs.aws.amazon.com/lambda/latest/dg/ruby-package.html#ruby-package-dependencies-layers) for aws lambda ruby is `/opt/ruby/gems/<ruby_vesion>` after lambda function loads this layer.

**Define AWS_LAMBDA_EXEC_WRAPPER**

Point `AWS_LAMBDA_EXEC_WRAPPER` to `/opt/otel-handler` to take advantage of layer wrapper that load all opentelemetry ruby components
e.g.
```
AWS_LAMBDA_EXEC_WRAPPER: /opt/otel-handler
```

#### There are two ways to define the AWS_LAMBDA_EXEC_WRAPPER that point to either binary executable or script (normally bash).

Method 1: define the AWS_LAMBDA_EXEC_WRAPPER in function from template.yml
```yaml
AWSTemplateFormatVersion: '2010-09-09'
Transform: 'AWS::Serverless-2016-10-31'
Description: OpenTelemetry Ruby Lambda layer for Ruby
Parameters:
  LayerName:
    ...
Resources:
  OTelLayer:
    ...
  api:
    ...
  function:
    Type: AWS::Serverless::Function
    Properties:
      ...
      Environment:
        Variables:
          AWS_LAMBDA_EXEC_WRAPPER: /opt/otel-handler # this is an example of the path

```

Method 2: directly update the environmental variable in lambda console: Configuration -> Environemntal variables

For more information about aws lambda wrapper and wrapper layer, check [aws lambda runtime-wrapper](https://docs.aws.amazon.com/lambda/latest/dg/runtimes-modify.html#runtime-wrapper). We provide a sample wrapper file in `distros/otel/layer/otel-handler` as reference.

### Sample App

1. Install the SAM CLI and Docker.
2. From the repository root, run `cd ruby/functions/sample`.
3. Build the function with its published OpenTelemetry Ruby layer reference.

```bash
sam build -u -t .aws-sam/template.yml
```
4. Test with local simulation
```bash
sam local start-api --skip-pull-image
```

5. curl the lambda function
```bash
curl http://127.0.0.1:3000
# Expected: Hello <OpenTelemetry SDK version>
```
SAM local needs AWS credentials and a region to download the published layer on first use.

### Test with Jaeger Endpoint

Assume you have a lambda function with current [released layer](https://github.com/open-telemetry/opentelemetry-lambda/releases/tag/layer-ruby%2F0.1.0), and you want to test it out that send trace to jaeger endpoint, below should be your environmental variable.
```
AWS_LAMBDA_EXEC_WRAPPER=/opt/otel-handler
OTEL_EXPORTER_OTLP_TRACES_ENDPOINT=http://<jaeger_endpoint:port_number>/v1/traces
```
Try with `jaeger-all-in-one` at [Jaeger](https://www.jaegertracing.io/docs/1.57/getting-started/)



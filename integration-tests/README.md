# E2E Testing

This test suite contains a simple setup to deploy lambda functions using the otel layers. These functions then use the aws-sdk library provided in the lambda runtime to make an sts call. We evaluate whether the expected telemetry was generated for this aws-sdk call.
The setup is very basic, it serves more as a smoke check than an "all-covering" test suite.

## How it works

A single parameterized test (`tests/layer.test.ts`) runs for one language per invocation, selected via the `TEST_LANGUAGE` env var. Each language's runtime, handler and expected instrumentation scopes live in the `LANGUAGE_CONFIG` map in `globalSetup.ts`, which deploys a CDK stack (real AWS resources, so AWS credentials are required) and provides the function/log-group/scopes to the test. To add a language, add an entry to `LANGUAGE_CONFIG` and a handler under `{{language}}/functions/function-details/handler`.

Supported languages: `nodejs`, `python`, `ruby`, `javaagent`, `javawrapper`.

In CI, the test runs automatically on every layer release (gated before publishing) and can be triggered manually via the "E2E Testing" workflow.

## Prerequisites (GitHub Actions setup)

The tests run in CI under an AWS account that needs a one-time setup.

1. **CDK bootstrap** the account in `us-east-1` once, so the conventional CDK asset bucket (`cdk-*-assets-<account>-us-east-1`) exists. The stack deploys with `CliCredentialsStackSynthesizer`, which uses the caller's credentials directly but still uploads the lambda/layer assets to that bucket:

    ```shell
    cdk bootstrap aws://<account>/us-east-1
    ```

2. **Deploy the IAM stack** at `utils/aws-cloudformation/aws-cf-stack-for-integration-tests.yml`. It creates the `github-otel-lambda-integration-test-role` that GitHub Actions assumes (scoped to deploying `IntegrationTest-*` stacks and reading their logs in `us-east-1`):

    ```shell
    aws cloudformation deploy \
        --template-file utils/aws-cloudformation/aws-cf-stack-for-integration-tests.yml \
        --stack-name otel-lambda-integration-test-iam \
        --parameter-overrides GitHubOrgName=<org> RepositoryName=opentelemetry-lambda \
        --capabilities CAPABILITY_NAMED_IAM \
        --region us-east-1
    ```

    An AWS account can only have one OIDC provider for GitHub actions (`token.actions.githubusercontent.com` URL). By default the stack creates one but if the account already has it (e.g. from the `layer-publish` stack at `aws-cf-stack-for-layer-publish.yml`), you have to pass its ARN via `GithubOIDCProviderArn` instead and the stack will reference it rather than create a duplicate:

    ```shell
    aws iam list-open-id-connect-providers   # find the existing ARN
    # ...add to the command above:
    #   --parameter-overrides GitHubOrgName=<org> RepositoryName=opentelemetry-lambda \
    #     GithubOIDCProviderArn=arn:aws:iam::<account>:oidc-provider/token.actions.githubusercontent.com
    ```

    > [!IMPORTANT]
    > When referencing an existing OIDC provider, this stack does not own it. If the stack that created it is deleted, this role's trust also breaks.

3. Set the stack's `RoleARN` output as the repository secret **`INTEGRATION_TEST_ROLE_ARN`** (consumed by `.github/workflows/e2e-testing.yml`).

### SAM smoke test

Python and Ruby distro CI extracts the built layer ZIP and starts a local Lambda
endpoint with the distro's SAM template. The smoke test invokes the function on
x86_64 and arm64 and checks that the layer wrapper is executable. It runs on fork
pull requests without AWS credentials.

## Running tests locally

Locally you only need AWS credentials configured (profile or SSO) with permissions to deploy the stack, in a `us-east-1` account that has been CDK-bootstrapped (see step 1 from prerequisites above).

Build the layer zips you want to test (collector + the language's instrumentation layer), then run from this directory:

```shell
TEST_LANGUAGE=nodejs \
TEST_ARCHITECTURE=amd64 \
COLLECTOR_LAYER_ZIP=/path/to/opentelemetry-collector-layer-amd64.zip \
INSTRUMENTATION_LAYER_ZIP=/path/to/opentelemetry-nodejs-layer.zip \
npm test
```

## Running the Java tests locally

The Java tests (`javaagent`, `javawrapper`) deploy a prebuilt handler jar. Build it first before running those tests locally:

```shell
cd ../java/functions/function-details/handler && ./gradlew shadowJar
```

## Using the function-details Terraform modules

Each of `java`, `nodejs`, `python` and `ruby` has a module under
`functions/function-details/deploy`. Each module creates a function for direct
invocation and exposes `function_name` and `log_group_name`. The test suite still
uses CDK.

The Java module uses the JAR built above. The other modules package their
sibling `handler` directories. By default the functions run without layers or
an execution wrapper. A calling stack can pass the collector and instrumentation
layer ARNs in `layers` and set `AWS_LAMBDA_EXEC_WRAPPER` in `environment_variables`.
Use distinct `name` values when testing multiple configurations together.

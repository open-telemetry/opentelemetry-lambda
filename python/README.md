# OpenTelemetry Lambda Python

Scripts and files used to build AWS Lambda Layers for running OpenTelemetry on AWS Lambda for Python.

### Sample App

From `python/functions/sample`, run `sam build --use-container --template-file .aws-sam/template.yml`. The function uses the published OpenTelemetry Python layer for the selected AWS region.

From the same directory, run `./run.sh` to build and deploy with your configured AWS credentials and region. Use `./run.sh -b` to build the ZIP locally, or `./run.sh -d` to deploy a previous build.

### Building the layer

1. Install
   * [SAM CLI](https://docs.aws.amazon.com/serverless-application-model/latest/developerguide/serverless-sam-cli-install.html) 1.174.0 or later
   * [AWS CLI](https://docs.aws.amazon.com/cli/latest/userguide/install-cliv2.html)
   * [Go](https://go.dev/doc/install)
   * [Docker](https://docs.docker.com/get-docker)
   * [uv](https://docs.astral.sh/uv/getting-started/installation/) 0.6.0 or later to run the layer Makefile or `python/functions/sample/build.sh` directly.
     For the sample app, `sam build` requires uv 0.6.15 or later unless you pass `--use-container`. The SAM build image includes uv.
2. Run aws configure to [set aws credential(with administrator permissions)](https://docs.aws.amazon.com/serverless-application-model/latest/developerguide/serverless-sam-cli-install-mac.html#serverless-sam-cli-install-mac-iam-permissions) and default region.
3. Download a local copy of this repository from Github.
4. Navigate to the path `cd python/distros/otel`
5. If you just want to create a zip file with the OpenTelemetry Python AWS Lambda layer, then use the `-b true` option: `bash ../../../utils/sam/run.sh -n <LAYER_NAME_HERE> -b true`
6. If you want to create the layer and automatically publish it, use no options: `bash ../../../utils/sam/run.sh`

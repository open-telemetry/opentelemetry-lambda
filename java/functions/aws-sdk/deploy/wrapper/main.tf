module "hello-lambda-function" {
  source  = "terraform-aws-modules/lambda/aws"
  version = "8.13.4"

  architectures = compact([var.architecture])
  function_name = var.name
  handler       = "io.opentelemetry.lambda.sampleapps.awssdk.AwsSdkRequestHandler::handleRequest"
  runtime       = var.runtime

  create_package         = false
  local_existing_package = "${path.module}/../../handler/build/libs/aws-sdk-all.jar"

  memory_size = 384
  timeout     = 20

  layers = compact([
    var.collector_layer_arn,
    var.sdk_layer_arn
  ])

  environment_variables = {
    AWS_LAMBDA_EXEC_WRAPPER = "/opt/otel-proxy-handler"
  }

  tracing_mode = var.tracing_mode

  create_lambda_function_url                   = true
  authorization_type                           = "NONE"
  create_unqualified_alias_lambda_function_url = true

  allowed_triggers = {
    AllowFunctionUrl = {
      principal              = "*"
      action                 = "lambda:InvokeFunctionUrl"
      function_url_auth_type = "NONE"
    }
    AllowFunctionInvocationViaFunctionUrl = {
      principal                = "*"
      action                   = "lambda:InvokeFunction"
      invoked_via_function_url = true
    }
  }

  attach_policy_statements = true
  policy_statements = {
    s3 = {
      effect = "Allow"
      actions = [
        "s3:ListAllMyBuckets"
      ]
      resources = [
        "*"
      ]
    }
  }
}


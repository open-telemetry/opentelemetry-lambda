module "hello-lambda-function" {
  source  = "terraform-aws-modules/lambda/aws"
  version = "8.13.4"

  architectures = compact([var.architecture])
  function_name = var.name
  handler       = "lambda_function.lambda_handler"
  runtime       = var.runtime

  create_package         = false
  local_existing_package = "${path.module}/../build/function.zip"

  memory_size = 384
  timeout     = 20

  layers = compact([
    var.collector_layer_arn,
    var.sdk_layer_arn
  ])

  environment_variables = {
    AWS_LAMBDA_EXEC_WRAPPER = "/opt/otel-handler"
  }

  tracing_mode = var.tracing_mode

  create_lambda_function_url = true
  authorization_type         = "NONE"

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

# A function URL with the NONE auth type needs both permissions to allow public access.
# See https://docs.aws.amazon.com/lambda/latest/dg/urls-auth.html
resource "aws_lambda_permission" "function_url" {
  function_name          = module.hello-lambda-function.lambda_function_name
  action                 = "lambda:InvokeFunctionUrl"
  principal              = "*"
  function_url_auth_type = "NONE"
}

resource "aws_lambda_permission" "function_url_invoke" {
  function_name            = module.hello-lambda-function.lambda_function_name
  action                   = "lambda:InvokeFunction"
  principal                = "*"
  invoked_via_function_url = true
}

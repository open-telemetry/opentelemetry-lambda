rootProject.name = "opentelemetry-lambda-java"

includeBuild("distros/otel_agent")
includeBuild("layer-wrapper")
includeBuild("functions/aws-sdk/handler") { name = "aws-sdk" }
includeBuild("functions/okhttp/handler") { name = "okhttp" }
includeBuild("functions/sqs/handler") { name = "sqs" }

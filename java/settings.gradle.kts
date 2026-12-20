rootProject.name = "opentelemetry-lambda-java"

includeBuild("distros/otel_agent")
includeBuild("layer-wrapper")
includeBuild("awssdk-autoconfigure")
includeBuild("sample-apps/aws-sdk")
includeBuild("sample-apps/okhttp")
includeBuild("sample-apps/sqs")

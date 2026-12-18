rootProject.name = "opentelemetry-lambda-java"

includeBuild("layer-javaagent")
includeBuild("layer-wrapper")
includeBuild("awssdk-autoconfigure")
includeBuild("sample-apps/aws-sdk")
includeBuild("sample-apps/okhttp")
includeBuild("sample-apps/sqs")

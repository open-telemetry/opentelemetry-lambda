// TODO(anuraaga): Move this into instrumentation repo

plugins {
    `java-library`
}

base.archivesName = "opentelemetry-lambda-awsdk-autoconfigure"

dependencies {
    implementation(platform(awsSdkLibs.otel.instrumentation.bom))
    compileOnly(platform(awsSdkLibs.aws.sdk.bom))

    compileOnly(awsSdkLibs.otel.api)
    compileOnly(awsSdkLibs.aws.core)

    implementation(awsSdkLibs.otel.aws.sdk)
}

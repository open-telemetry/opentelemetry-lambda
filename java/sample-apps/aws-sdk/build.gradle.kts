plugins {
    java
    alias(libs.plugins.shadow)
}

dependencies {
    implementation(platform(awsSdkSampleLibs.otel.instrumentation.bom))
    implementation(platform(awsSdkSampleLibs.log4j.bom))
    implementation(platform(awsSdkSampleLibs.aws.sdk.bom))

    implementation(awsSdkSampleLibs.otel.api)
    implementation(awsSdkSampleLibs.lambda.core)
    implementation(awsSdkSampleLibs.lambda.events)
    implementation(awsSdkSampleLibs.log4j.core)
    implementation(awsSdkSampleLibs.aws.s3)

    runtimeOnly(awsSdkSampleLibs.log4j.slf4j.impl)
}

tasks {
    assemble {
        dependsOn("shadowJar")
    }
}

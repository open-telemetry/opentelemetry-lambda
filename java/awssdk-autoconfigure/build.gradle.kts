// TODO(anuraaga): Move this into instrumentation repo

plugins {
    `java-library`
    id("com.diffplug.spotless") version "8.12.0"
}

group = "io.opentelemetry.lambda"

java {
    sourceCompatibility = JavaVersion.VERSION_1_8
    targetCompatibility = JavaVersion.VERSION_1_8
}

spotless {
    java {
        googleJavaFormat()
    }
}

dependencyLocking {
    lockAllConfigurations()
}

base.archivesName = "opentelemetry-lambda-awsdk-autoconfigure"

dependencies {
    implementation(platform("io.opentelemetry.instrumentation:opentelemetry-instrumentation-bom-alpha:2.34.0-alpha"))
    compileOnly(platform("software.amazon.awssdk:bom:2.61.1"))

    compileOnly("io.opentelemetry:opentelemetry-api")
    compileOnly("software.amazon.awssdk:aws-core")

    implementation("io.opentelemetry.instrumentation:opentelemetry-aws-sdk-2.2")
}

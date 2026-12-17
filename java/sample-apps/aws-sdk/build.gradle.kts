plugins {
    java
    id("com.diffplug.spotless") version "8.12.0"
    id("com.gradleup.shadow") version "9.6.1"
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

dependencies {
    implementation(platform("io.opentelemetry.instrumentation:opentelemetry-instrumentation-bom-alpha:2.34.0-alpha"))
    implementation(platform("org.apache.logging.log4j:log4j-bom:2.26.1"))
    implementation(platform("software.amazon.awssdk:bom:2.61.1"))

    implementation("io.opentelemetry:opentelemetry-api")
    implementation("com.amazonaws:aws-lambda-java-core:1.4.1")
    implementation("com.amazonaws:aws-lambda-java-events:3.17.0")
    implementation("org.apache.logging.log4j:log4j-core")
    implementation("software.amazon.awssdk:s3")

    runtimeOnly("org.apache.logging.log4j:log4j-slf4j-impl")
}

tasks {
    assemble {
        dependsOn("shadowJar")
    }
}

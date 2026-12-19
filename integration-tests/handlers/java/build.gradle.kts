plugins {
    java
    id("com.gradleup.shadow") version "9.6.1"
}

repositories {
    mavenCentral()
}

java {
    toolchain {
        languageVersion = JavaLanguageVersion.of(17)
    }
}

dependencies {
    implementation(platform("software.amazon.awssdk:bom:2.61.1"))
    implementation("software.amazon.awssdk:sts")
    implementation("com.amazonaws:aws-lambda-java-core:1.4.1")
    implementation("com.amazonaws:aws-lambda-java-events:3.17.0")
}

tasks {
    shadowJar {
        archiveBaseName = "handler"
        archiveClassifier = "all"
        archiveVersion = ""
    }

    assemble {
        dependsOn("shadowJar")
    }
}

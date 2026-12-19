plugins {
    `java-library`
}

group = "io.opentelemetry.lambda"

java {
    sourceCompatibility = JavaVersion.VERSION_1_8
    targetCompatibility = JavaVersion.VERSION_1_8
}

dependencyLocking {
    lockAllConfigurations()
}

dependencies {
    runtimeOnly(platform("io.opentelemetry.instrumentation:opentelemetry-instrumentation-bom-alpha:2.34.0-alpha"))

    runtimeOnly("io.opentelemetry.instrumentation:opentelemetry-aws-sdk-2.2-autoconfigure")

    runtimeOnly("io.opentelemetry.instrumentation:opentelemetry-aws-lambda-events-3.11")
    runtimeOnly("io.opentelemetry:opentelemetry-exporter-logging")
    runtimeOnly("io.opentelemetry:opentelemetry-exporter-otlp")
    runtimeOnly("io.opentelemetry:opentelemetry-extension-trace-propagators")
    runtimeOnly("io.opentelemetry:opentelemetry-sdk-extension-autoconfigure")
    runtimeOnly("io.opentelemetry.contrib:opentelemetry-aws-resources:1.63.0-alpha")
}

tasks {
    val layerContents = copySpec {
        from(configurations["runtimeClasspath"]) {
            into("java/lib")
        }

        // Can be used by redistributions of the wrapper to add more libraries.
        from("build/extensions") {
            into("java/lib")
        }

        from("scripts") {
                filePermissions {
                        unix("755")
                }
        }
    }

    val createZipLayer = register<Zip>("createLayer") {
        archiveFileName.set("opentelemetry-javawrapper-layer.zip")
        destinationDirectory.set(file("$buildDir/distributions"))
        with(layerContents)
    }

    val createTarLayer = register<Tar>("createTarLayer") {
        archiveFileName.set("opentelemetry-javawrapper-layer.tar.gz")
        destinationDirectory.set(file("$buildDir/distributions"))
        compression = Compression.GZIP
        with(layerContents)
    }

    named("assemble") {
        dependsOn(createZipLayer, createTarLayer)
    }
}

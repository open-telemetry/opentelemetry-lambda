plugins {
    `java-library`
}

dependencies {
    runtimeOnly(platform(wrapperLibs.otel.instrumentation.bom))

    runtimeOnly(project(":awssdk-autoconfigure"))

    runtimeOnly(wrapperLibs.otel.lambda.events)
    runtimeOnly(wrapperLibs.otel.exporter.logging)
    runtimeOnly(wrapperLibs.otel.exporter.otlp)
    runtimeOnly(wrapperLibs.otel.trace.propagators)
    runtimeOnly(wrapperLibs.otel.autoconfigure)
    runtimeOnly(wrapperLibs.otel.aws.resources)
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

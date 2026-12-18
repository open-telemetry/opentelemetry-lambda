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

val agentClasspath = configurations.create("agentClasspath") {
    extendsFrom(configurations["implementation"])
    isCanBeConsumed = false
    isCanBeResolved = true
    attributes {
        attribute(Bundling.BUNDLING_ATTRIBUTE, objects.named(Bundling::class.java, Bundling.SHADOWED))
    }
}

dependencies {
    implementation("io.opentelemetry.javaagent:opentelemetry-javaagent:2.34.0")
}

tasks {
    val createLayer = register<Zip>("createLayer") {
        archiveFileName.set("opentelemetry-javaagent-layer.zip")
        destinationDirectory.set(file("$buildDir/distributions"))

        from(agentClasspath) {
            rename(".*.jar", "opentelemetry-javaagent.jar")
        }

        from("scripts")
    }

    named("assemble") {
        dependsOn(createLayer)
    }
}

plugins {
    alias(libs.plugins.spotless)
}

allprojects {
    group = "io.opentelemetry.lambda"

    plugins.apply("com.diffplug.spotless")

    plugins.withId("java") {
        configure<JavaPluginExtension> {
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
    }
}

// Include each Java project when refreshing locks with :dependencies --write-locks.
if (gradle.startParameter.isWriteDependencyLocks) {
    tasks.named("dependencies") {
        dependsOn(subprojects.map { "${it.path}:dependencies" })
    }
}

plugins {
    base
}

listOf("clean", "assemble", "check", "build").forEach { taskName ->
    tasks.named(taskName) {
        dependsOn(gradle.includedBuilds.map { it.task(":$taskName") })
    }
}

if (gradle.startParameter.isWriteDependencyLocks) {
    tasks.named("dependencies") {
        dependsOn(gradle.includedBuilds.map { it.task(":dependencies") })
    }
}

plugins {
    base
}

listOf("clean", "assemble", "check", "build").forEach { taskName ->
    tasks.named(taskName) {
        dependsOn(gradle.includedBuilds.map { it.task(":$taskName") })
    }
}

val spotlessBuilds = listOf("aws-sdk", "okhttp", "sqs")
listOf("spotlessApply", "spotlessCheck").forEach { taskName ->
    tasks.register(taskName) {
        dependsOn(spotlessBuilds.map { gradle.includedBuild(it).task(":$taskName") })
    }
}

if (gradle.startParameter.isWriteDependencyLocks) {
    tasks.named("dependencies") {
        dependsOn(gradle.includedBuilds.map { it.task(":dependencies") })
    }
}

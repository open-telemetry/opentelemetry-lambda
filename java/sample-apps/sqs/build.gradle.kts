plugins {
    java
    alias(libs.plugins.shadow)
}

dependencies {
    implementation(platform(sqsSampleLibs.log4j.bom))

    implementation(sqsSampleLibs.lambda.core)
    implementation(sqsSampleLibs.lambda.events)
    implementation(sqsSampleLibs.log4j.core)

    runtimeOnly(sqsSampleLibs.log4j.slf4j.impl)
}

tasks {
    assemble {
        dependsOn("shadowJar")
    }
}

plugins {
    java
    alias(libs.plugins.shadow)
}

dependencies {
    implementation(platform(okhttpSampleLibs.otel.instrumentation.bom))
    implementation(platform(okhttpSampleLibs.log4j.bom))

    implementation(okhttpSampleLibs.lambda.core)
    implementation(okhttpSampleLibs.lambda.events)
    implementation(okhttpSampleLibs.okhttp)
    implementation(okhttpSampleLibs.otel.okhttp)
    implementation(okhttpSampleLibs.log4j.core)

    runtimeOnly(okhttpSampleLibs.log4j.slf4j.impl)
}

tasks {
    assemble {
        dependsOn("shadowJar")
    }
}

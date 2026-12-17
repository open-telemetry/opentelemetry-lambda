dependencyResolutionManagement {
    repositories {
        mavenCentral()
        mavenLocal()
    }

    versionCatalogs {
        create("awsSdkLibs") { from(files("awssdk-autoconfigure/libs.versions.toml")) }
        create("javaagentLibs") { from(files("layer-javaagent/libs.versions.toml")) }
        create("wrapperLibs") { from(files("layer-wrapper/libs.versions.toml")) }
        create("awsSdkSampleLibs") { from(files("sample-apps/aws-sdk/libs.versions.toml")) }
        create("okhttpSampleLibs") { from(files("sample-apps/okhttp/libs.versions.toml")) }
        create("sqsSampleLibs") { from(files("sample-apps/sqs/libs.versions.toml")) }
    }
}

include(":awssdk-autoconfigure")
include(":layer-javaagent")
include(":layer-wrapper")
include(":sample-apps:aws-sdk")
include(":sample-apps:okhttp")
include(":sample-apps:sqs")

rootProject.name = "opentelemetry-lambda-java"

rootProject.name = "layer-wrapper"

dependencyResolutionManagement {
    repositories {
        mavenCentral()
        mavenLocal()
    }
}

includeBuild("../awssdk-autoconfigure")

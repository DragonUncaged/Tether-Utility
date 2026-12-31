plugins {
    `kotlin-dsl`
}

repositories {
    mavenCentral()
    gradlePluginPortal()
}

dependencies {
    implementation("org.tukaani:xz:1.10") // Gradle cannot unpack .tar.xz itself
}

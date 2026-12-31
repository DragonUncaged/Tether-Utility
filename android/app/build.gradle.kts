import org.jetbrains.kotlin.gradle.dsl.JvmTarget

plugins {
    alias(libs.plugins.android.application)
    alias(libs.plugins.kotlin.android)
    alias(libs.plugins.kotlin.compose)
    alias(libs.plugins.kotlin.serialization)
}

android {
    namespace = "com.dragonuncaged.tetherutility"
    compileSdk = 36
    buildToolsVersion = "35.0.0"

    defaultConfig {
        applicationId = "com.dragonuncaged.tetherutility"
        minSdk = 26 // the first version with notification channels
        targetSdk = 36
        versionCode = 3 // the start screen shows it, so raise it for every build that is handed out
        versionName = "0.1.0"
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    buildFeatures { compose = true }
    lint {
        warningsAsErrors = true
        // Newer library and tool versions appear all the time; that must not
        // break a build that did not change.
        disable += setOf("GradleDependency", "NewerVersionAvailable", "AndroidGradlePluginVersion", "OldTargetApi")
        // It wants the launcher icon out of mipmap-anydpi-v26, where aapt2 does not find it.
        disable += "ObsoleteSdkInt"
    }
    testOptions.unitTests.all {
        // The test classes share nothing, so run them side by side.
        it.maxParallelForks = (Runtime.getRuntime().availableProcessors() / 2).coerceIn(1, 4)
        it.systemProperty("fixtures", rootDir.resolve("../testdata/qr").path)
        it.systemProperty("updateFixtures", providers.gradleProperty("updateFixtures").isPresent)
        it.inputs.dir(rootDir.resolve("../testdata/qr"))
        it.inputs.file(rootDir.resolve("../schemas/qr-payload.v1.json"))
        it.inputs.file(rootDir.resolve("../README.md"))
    }
}

kotlin {
    compilerOptions {
        jvmTarget = JvmTarget.JVM_17
        allWarningsAsErrors = true
    }
}

dependencies {
    implementation(libs.androidx.core)
    implementation(libs.androidx.activity.compose)
    implementation(libs.androidx.lifecycle.compose)
    implementation(libs.androidx.lifecycle.service)
    implementation(platform(libs.compose.bom))
    implementation(libs.compose.ui)
    implementation(libs.compose.material3)
    implementation(libs.coroutines.android)
    implementation(libs.serialization.json)
    implementation(libs.zxing.core)
    testImplementation(libs.junit)
}

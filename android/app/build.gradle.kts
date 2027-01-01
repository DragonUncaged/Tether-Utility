import java.util.Properties
import org.jetbrains.kotlin.gradle.dsl.JvmTarget

plugins {
    alias(libs.plugins.android.application)
    alias(libs.plugins.kotlin.android)
    alias(libs.plugins.kotlin.compose)
    alias(libs.plugins.kotlin.serialization)
}

// The engine that turns a VPN's packets into SOCKS5 connections, built from source.
// To update it, change both lines; the hash is on the project's release page.
val engineVersion = "2.21.0"
val engineSha256 = "c44024187f71ddcda046e719aae4176db53838601c0b76e92457046ef56c59fc"

// The owner's key for release builds, from environment variables or from
// android/keystore.properties. Without one a release build stays unsigned.
val signingKeys = listOf("TETHER_KEYSTORE", "TETHER_KEYSTORE_PASSWORD", "TETHER_KEY_ALIAS", "TETHER_KEY_PASSWORD")
val signingFile = Properties().apply {
    providers.fileContents(rootProject.layout.projectDirectory.file("keystore.properties")).asText.orNull
        ?.let { load(it.reader()) }
}
val signing = signingKeys.mapNotNull { key ->
    (providers.environmentVariable(key).orNull ?: signingFile.getProperty(key))?.takeIf(String::isNotEmpty)?.let { key to it }
}.toMap()
if (signing.isNotEmpty() && signing.size < signingKeys.size) {
    throw GradleException("To sign a release, also set ${(signingKeys - signing.keys).joinToString()}")
}

android {
    namespace = "com.dragonuncaged.tetherutility"
    compileSdk = 36
    buildToolsVersion = "35.0.0"
    ndkVersion = "28.2.13676358"

    defaultConfig {
        applicationId = "com.dragonuncaged.tetherutility"
        minSdk = 26 // the first version with notification channels
        targetSdk = 36
        versionCode = 10 // the start screen shows it, so raise it for every build that is handed out
        versionName = "0.1.1"
    }

    if (signing.isNotEmpty()) {
        signingConfigs.create("release") {
            storeFile = rootProject.file(signing.getValue("TETHER_KEYSTORE"))
            storePassword = signing.getValue("TETHER_KEYSTORE_PASSWORD")
            keyAlias = signing.getValue("TETHER_KEY_ALIAS")
            keyPassword = signing.getValue("TETHER_KEY_PASSWORD")
        }
    }
    buildTypes {
        release {
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"))
            signingConfig = signingConfigs.findByName("release")
        }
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
        it.inputs.file(rootDir.resolve("../docs/build.md"))
    }
}

val fetchEngine by tasks.registering(FetchEngine::class) {
    url = "https://github.com/heiher/hev-socks5-tunnel/releases/download/$engineVersion/hev-socks5-tunnel-$engineVersion.tar.xz"
    sha256 = engineSha256
    source = layout.buildDirectory.dir("engine/source")
}
val buildEngine by tasks.registering(BuildEngine::class) {
    source = fetchEngine.flatMap { it.source }
    jni = layout.projectDirectory.dir("src/main/jni")
    abis = listOf("arm64-v8a", "armeabi-v7a", "x86_64", "x86")
    minSdk = android.defaultConfig.minSdk
    ndkVersion = android.ndkVersion
    ndk = androidComponents.sdkComponents.ndkDirectory
}
val collectLicences by tasks.registering(CollectLicences::class) {
    source = fetchEngine.flatMap { it.source }
    others = rootProject.layout.projectDirectory.dir("licences")
}
androidComponents.onVariants { variant ->
    variant.sources.jniLibs?.addGeneratedSourceDirectory(buildEngine, BuildEngine::libraries)
    variant.sources.assets?.addGeneratedSourceDirectory(collectLicences, CollectLicences::assets)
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
    implementation(libs.androidx.camera.camera2)
    implementation(libs.androidx.camera.lifecycle)
    implementation(libs.androidx.camera.view)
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

// Android app module template (Kotlin DSL). Not a complete build: the point is
// the SDK levels, the Compose setup, and the dependency list the plan expects.
//
// TODO(agent): generate the Gradle wrapper (gradlew) in this folder, add
// settings.gradle.kts + the root build file, and a real launcher icon.
plugins {
    id("com.android.application") version "8.7.0"
    id("org.jetbrains.kotlin.android") version "2.0.21"
    id("org.jetbrains.kotlin.plugin.compose") version "2.0.21"
}

android {
    namespace = "com.example.tlu"
    compileSdk = 35

    defaultConfig {
        applicationId = "com.example.tlu"
        // LocalOnlyHotspot is API 26. Below 26 the app cannot share at all.
        minSdk = 26
        targetSdk = 35
        versionCode = 1
        versionName = "0.1.0-template"
    }

    buildTypes {
        release {
            isMinifyEnabled = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro")
        }
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    kotlinOptions { jvmTarget = "17" }
    buildFeatures { compose = true }
}

dependencies {
    implementation("androidx.core:core-ktx:1.15.0")
    implementation("androidx.activity:activity-compose:1.9.3")
    implementation("androidx.lifecycle:lifecycle-runtime-compose:2.8.7")

    // Compose BOM — pick the versions that match the AGP/Kotlin above.
    implementation(platform("androidx.compose:compose-bom:2024.12.01"))
    implementation("androidx.compose.ui:ui")
    implementation("androidx.compose.material3:material3")

    // QR: either the bundled ML Kit scanner or ZXing core for encoding.
    implementation("com.google.zxing:core:3.5.3")
    // implementation("com.google.mlkit:barcode-scanning:17.3.0") // connect mode

    // Coroutines (StateFlow in the services).
    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-android:1.9.0")

    // TODO(agent): the connect-mode engine. Choose one:
    //   - hev-socks5-tunnel via NDK/CMake (C, small, what HotShare uses), or
    //   - tun2socks (Go/gVisor) via gomobile (bigger .aar).
    // implementation(project(":hev-socks5-tunnel")) // JNI wrapper module
}

plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.plugin.compose")
}

android {
    namespace = "app.farmmanager"
    compileSdk = 37
    compileSdkMinor = 2

    defaultConfig {
        applicationId = "app.farmmanager"
        minSdk = 28 // Android 9: hardware-backed keys for the saved sign-in
        targetSdk = 37
        versionCode = 1
        versionName = "0.1.0"
    }

    // Your own release key, if you make one (see docs/PHONE-APP.md); otherwise the debug key.
    val signing = File(System.getProperty("user.home"), ".farm-manager-signing")
    val haveKey = File(signing, "release.p12").exists()
    signingConfigs {
        create("release") {
            storeFile = File(signing, "release.p12")
            storePassword = File(signing, "password.txt").takeIf { it.exists() }?.readText()?.trim()
            keyAlias = "farmmanager"
            keyPassword = storePassword
        }
    }

    buildTypes {
        release {
            signingConfig = signingConfigs.getByName(if (haveKey) "release" else "debug")
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro")
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    buildFeatures {
        compose = true
    }
}

dependencies {
    val composeBom = platform("androidx.compose:compose-bom:2026.11.01")
    implementation(composeBom)
    implementation("androidx.compose.ui:ui")
    implementation("androidx.compose.material3:material3")
    implementation("androidx.compose.animation:animation")
    debugImplementation("androidx.compose.ui:ui-tooling")

    implementation("androidx.core:core-ktx:1.19.1")
    implementation("androidx.activity:activity-compose:1.13.0")
    implementation("androidx.lifecycle:lifecycle-viewmodel-compose:2.11.1")
    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-android:1.11.0")

    testImplementation("junit:junit:4.13.2")
    testImplementation("org.json:json:20250517") // Android's org.json, for unit tests on the computer
}

kotlin {
    compilerOptions {
        optIn.addAll("androidx.compose.material3.ExperimentalMaterial3Api", "androidx.compose.foundation.layout.ExperimentalLayoutApi")
    }
}

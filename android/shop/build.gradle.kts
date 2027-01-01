plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.plugin.compose")
}

// The customers' app: browse the farm's shop, order and follow orders. It is only a window on the shop's own
// address, which it asks for the first time, or which you build in: gradlew :shop:assembleRelease -PshopUrl=https://shop.example.com
android {
    namespace = "app.farmshop"
    compileSdk = 37
    compileSdkMinor = 2

    defaultConfig {
        applicationId = "app.farmshop"
        minSdk = 28
        targetSdk = 37
        versionCode = 3
        versionName = "1.1.0"
        testInstrumentationRunner = "androidx.test.runner.AndroidJUnitRunner"
        val url = providers.gradleProperty("shopUrl").getOrElse("")
        require(url.none { it == '"' || it == '\\' || it.isWhitespace() }) { "shopUrl is not an address" }
        buildConfigField("String", "SHOP_URL", "\"$url\"")
    }

    // The same release key as the farm app's, if you made one (see docs/PHONE-APP.md); otherwise the debug key.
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
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"))
        }
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    buildFeatures {
        compose = true
        buildConfig = true
    }
}

dependencies {
    val composeBom = platform("androidx.compose:compose-bom:2026.11.01")
    implementation(composeBom)
    implementation("androidx.compose.ui:ui")
    implementation("androidx.compose.material3:material3")
    implementation("androidx.compose.material:material-icons-extended")
    implementation("androidx.compose.animation:animation")
    implementation("androidx.core:core-ktx:1.19.1")
    implementation("androidx.activity:activity-compose:1.13.0")
    implementation("androidx.lifecycle:lifecycle-viewmodel-compose:2.11.1")
    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-android:1.11.0")

    androidTestImplementation(composeBom)
    androidTestImplementation("androidx.compose.ui:ui-test-junit4")
    androidTestImplementation("androidx.test.ext:junit:1.3.0")
    androidTestImplementation("androidx.test:runner:1.7.0")
    debugImplementation("androidx.compose.ui:ui-test-manifest")
    testImplementation("junit:junit:4.13.2")
    testImplementation("org.json:json:20250517")
}

kotlin {
    compilerOptions {
        optIn.addAll("androidx.compose.material3.ExperimentalMaterial3Api", "androidx.compose.foundation.layout.ExperimentalLayoutApi")
    }
}

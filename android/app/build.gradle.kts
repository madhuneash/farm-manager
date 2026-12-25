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
        versionCode = 2
        versionName = "1.0.0"
        testInstrumentationRunner = "androidx.test.runner.AndroidJUnitRunner"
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
            ndk { abiFilters += "arm64-v8a" } // the engine is built for 64-bit phones only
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

    // The licences of the libraries inside the app travel with it.
    sourceSets["main"].assets.srcDir("../../packaging/licences")

    // The engine is started as a program, so it must be unpacked on install.
    packaging {
        jniLibs.useLegacyPackaging = true
    }
}

// Builds the Farm Manager engine (the same Go program as the laptop's) for Android phones (arm64) and packs
// it as libfarmengine.so. Needs Go installed; set GO=path\to\go if it isn't on the PATH. There is no x86_64
// emulator build: Go needs the NDK's C tools for android/amd64, and a plain Linux build trips the
// emulator's system-call filter.
fun engineTask(name: String, goOs: String, goArch: String, outDir: String) = tasks.register(name, Exec::class) {
    val repo = rootProject.projectDir.parentFile
    val out = layout.projectDirectory.file("$outDir/libfarmengine.so")
    workingDir = repo
    inputs.files(fileTree(repo) { include("go.mod", "go.sum", "cmd/**", "internal/**", "web/**"); exclude("**/*_test.go") })
    outputs.file(out)
    val goExe = System.getenv("GO") ?: listOf(
        File(System.getenv("ProgramFiles") ?: "", "Go/bin/go.exe"), File("/usr/local/go/bin/go"),
    ).firstOrNull { it.exists() }?.path ?: "go"
    environment("CGO_ENABLED", "0")
    environment("GOOS", goOs)
    environment("GOARCH", goArch)
    commandLine(goExe, "build", "-trimpath", "-ldflags=-s -w", "-o", out.asFile.path, "./cmd/farm-manager")
}
val phoneEngine = engineTask("buildEngine", "android", "arm64", "src/main/jniLibs/arm64-v8a")
tasks.named("preBuild") { dependsOn(phoneEngine) }

dependencies {
    val composeBom = platform("androidx.compose:compose-bom:2026.11.01")
    implementation(composeBom)
    implementation("androidx.compose.ui:ui")
    implementation("androidx.compose.material3:material3")
    implementation("androidx.compose.material:material-icons-extended") // the top bar, tabs and small controls
    implementation("androidx.compose.animation:animation")
    debugImplementation("androidx.compose.ui:ui-tooling")

    implementation("androidx.core:core-ktx:1.19.1")
    implementation("androidx.activity:activity-compose:1.13.0")
    implementation("androidx.lifecycle:lifecycle-viewmodel-compose:2.11.1")
    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-android:1.11.0")
    implementation("androidx.work:work-runtime-ktx:2.11.0")
    implementation("com.google.android.gms:play-services-code-scanner:16.1.0") // QR labels; the scanner runs in Play services, no camera permission

    // On-screen tests of gestures and shared components, run on an emulator (connectedDebugAndroidTest)
    androidTestImplementation(composeBom)
    androidTestImplementation("androidx.compose.ui:ui-test-junit4")
    androidTestImplementation("androidx.test.ext:junit:1.3.0")
    androidTestImplementation("androidx.test:runner:1.7.0")
    debugImplementation("androidx.compose.ui:ui-test-manifest")

    testImplementation("junit:junit:4.13.2")
    testImplementation("org.json:json:20250517") // Android's org.json, for unit tests on the computer
}

kotlin {
    compilerOptions {
        optIn.addAll("androidx.compose.material3.ExperimentalMaterial3Api", "androidx.compose.foundation.layout.ExperimentalLayoutApi")
    }
}

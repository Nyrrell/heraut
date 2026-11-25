plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
}

// Release signing: HERAUT_KEYSTORE (a .jks made by `make android-keystore`,
// key alias "heraut") and HERAUT_KEYSTORE_PASSWORD. Every release must be
// signed with the same key, or Android refuses the update.
val keystore: String? = System.getenv("HERAUT_KEYSTORE")?.takeIf { it.isNotEmpty() }

android {
    namespace = "io.github.nyrrell.heraut"
    compileSdk = 35
    buildToolsVersion = "35.0.0"

    defaultConfig {
        applicationId = "io.github.nyrrell.heraut"
        minSdk = 26
        targetSdk = 35
        versionCode = (project.findProperty("versionCode") as String?)?.toInt() ?: 1
        versionName = (project.findProperty("versionName") as String?) ?: "0.1.0"
    }

    signingConfigs {
        if (keystore != null) {
            create("release") {
                storeFile = file(keystore)
                storePassword = System.getenv("HERAUT_KEYSTORE_PASSWORD")
                keyAlias = "heraut"
                keyPassword = System.getenv("HERAUT_KEYSTORE_PASSWORD")
            }
        }
    }

    buildTypes {
        release {
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro")
            signingConfigs.findByName("release")?.let { signingConfig = it }
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    kotlinOptions {
        jvmTarget = "17"
    }
    buildFeatures {
        buildConfig = true
    }
    // No Google dependency info block in the APK (F-Droid style).
    dependenciesInfo {
        includeInApk = false
        includeInBundle = false
    }
}

dependencies {
    implementation("com.squareup.okhttp3:okhttp:4.12.0")
    implementation("com.squareup.okhttp3:okhttp-sse:4.12.0")
}

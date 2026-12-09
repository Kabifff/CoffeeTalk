// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
}

// Release signing comes from environment variables set by GitHub Actions secrets
// (KP_KEYSTORE = path to the keystore file, KP_KEYSTORE_PASSWORD, KP_KEY_ALIAS, KP_KEY_PASSWORD).
// The key never goes in git. Without them, only a debug build is made.
val releaseKeystore = System.getenv("KP_KEYSTORE")?.let { file(it) }?.takeIf { it.exists() }
val appVersion = (System.getenv("KP_VERSION") ?: "0.1.0").removePrefix("v")
val appVersionCode = System.getenv("KP_VERSION_CODE")?.toIntOrNull() ?: 1

android {
    namespace = "org.kaffeprat.app"
    compileSdk = 36

    defaultConfig {
        applicationId = "org.kaffeprat.app"
        minSdk = 28 // llama.cpp's Android build needs Android 9 or newer
        targetSdk = 36
        versionCode = appVersionCode
        versionName = appVersion
        ndk { abiFilters += listOf("arm64-v8a") }
    }

    signingConfigs {
        if (releaseKeystore != null) create("release") {
            storeFile = releaseKeystore
            storePassword = System.getenv("KP_KEYSTORE_PASSWORD")
            keyAlias = System.getenv("KP_KEY_ALIAS")
            keyPassword = System.getenv("KP_KEY_PASSWORD")
        }
    }

    buildTypes {
        release {
            isMinifyEnabled = false
            if (releaseKeystore != null) signingConfig = signingConfigs.getByName("release")
        }
    }

    // The CoffeeTalk server and the llama.cpp engine are programs, packaged as lib*.so so Android
    // unpacks them to a folder where apps may run programs. They must stay unpacked and unstripped.
    packaging {
        jniLibs {
            useLegacyPackaging = true
            keepDebugSymbols += listOf("**/*.so")
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    kotlinOptions { jvmTarget = "17" }
    buildFeatures { buildConfig = true }
}

dependencies {
    implementation(project(":reports"))
    implementation("androidx.core:core-ktx:1.15.0")
    implementation("androidx.activity:activity-ktx:1.9.3")
    implementation("androidx.webkit:webkit:1.12.1")
    // Talks to the CoffeeTalk watch app (Wear OS Data Layer).
    implementation("com.google.android.gms:play-services-wearable:18.2.0")
    // Play services brings an old Fragment library; this newer one makes permission requests work right.
    implementation("androidx.fragment:fragment-ktx:1.8.5")
    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-play-services:1.9.0")
}

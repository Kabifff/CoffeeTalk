// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
}

// Release signing comes from environment variables set by GitHub Actions secrets
// (KP_KEYSTORE = path to the keystore file, KP_KEYSTORE_PASSWORD, KP_KEY_ALIAS, KP_KEY_PASSWORD).
// The key never goes in git. Without them, release builds come out unsigned (F-Droid signs its own).
val releaseKeystore = System.getenv("KP_KEYSTORE")?.let { file(it) }?.takeIf { it.exists() }
// The version comes from ../version.properties (see ../build.gradle.kts).
val appVersion = rootProject.extra["appVersion"] as String
val appVersionCode = rootProject.extra["appVersionCode"] as Int
// Two editions from one codebase:
//  GitHub (the default): links to the CoffeeTalk watch app through Google Play services, and
//    updates itself from GitHub Releases.
//  F-Droid (-Pkp.fdroid=true): neither. F-Droid delivers its updates, and its recipe deletes
//    github.gradle, src/github and the wear folder, so no Google code is anywhere near it.
val fdroid = providers.gradleProperty("kp.fdroid").orNull == "true"

android {
    namespace = "org.coffeetalk.app"
    compileSdk = 36

    defaultConfig {
        applicationId = "org.coffeetalk.app"
        minSdk = 28 // llama.cpp's Android build needs Android 9 or newer
        targetSdk = 36
        versionCode = appVersionCode
        versionName = appVersion
        ndk { abiFilters += listOf("arm64-v8a") }
        buildConfigField("String", "EDITION", if (fdroid) "\"fdroid\"" else "\"github\"")
    }

    sourceSets {
        getByName("main").java.srcDir(if (fdroid) "src/fdroid/java" else "src/github/java")
        // The GitHub edition's extra manifest: the watch link service and permission to install updates.
        if (!fdroid) listOf("debug", "release").forEach { getByName(it).manifest.srcFile("src/github/AndroidManifest.xml") }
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

    // F-Droid rejects the encrypted list of dependencies that Android Studio adds to APKs.
    dependenciesInfo {
        includeInApk = false
        includeInBundle = false
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    kotlinOptions { jvmTarget = "17" }
    buildFeatures { buildConfig = true }
    testOptions { unitTests { isIncludeAndroidResources = true } }
}

dependencies {
    implementation(project(":reports"))
    implementation("androidx.core:core-ktx:1.15.0")
    implementation("androidx.activity:activity-ktx:1.9.3")
    implementation("androidx.webkit:webkit:1.12.1")
    // Play services brings an old Fragment library; this newer one makes permission requests work right.
    implementation("androidx.fragment:fragment-ktx:1.8.5")

    // Tests of what other apps can share to a chat (./gradlew :app:testDebugUnitTest).
    testImplementation("junit:junit:4.13.2")
    testImplementation("org.robolectric:robolectric:4.16")
}

tasks.withType<Test>().configureEach {
    systemProperty("robolectric.dependency.repo.url", "https://maven-central.storage-download.googleapis.com/maven2/")
}

// The GitHub edition only: the watch link's Google Play services libraries.
if (!fdroid) apply(from = "github.gradle")

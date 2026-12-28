// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
//
// CoffeeTalk for Wear OS (Galaxy Watch 4 and newer): tap, ask out loud, hear the answer.
// Same application ID and signing key as the phone app, so the two can talk over the Wear OS Data Layer.
plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
    id("org.jetbrains.kotlin.plugin.compose")
}

val releaseKeystore = System.getenv("KP_KEYSTORE")?.let { file(it) }?.takeIf { it.exists() }
// The same version as the phone app, from ../version.properties (see ../build.gradle.kts).
val appVersion = rootProject.extra["appVersion"] as String
val appVersionCode = rootProject.extra["appVersionCode"] as Int

android {
    namespace = "org.coffeetalk.wear"
    compileSdk = 36
    defaultConfig {
        applicationId = "org.coffeetalk.app"
        minSdk = 30 // Wear OS 3 (Galaxy Watch 4) and newer
        targetSdk = 36
        // Watch builds use their own, higher version codes, as stores require for one app ID.
        versionCode = 1_000_000 + appVersionCode
        versionName = appVersion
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
        release { isMinifyEnabled = false; signingConfig = signingConfigs.findByName("release") }
    }
    buildFeatures { compose = true }
    testOptions { unitTests { isIncludeAndroidResources = true } }
    compileOptions { sourceCompatibility = JavaVersion.VERSION_17; targetCompatibility = JavaVersion.VERSION_17 }
    kotlinOptions { jvmTarget = "17" }
}

dependencies {
    implementation(project(":reports"))
    implementation(platform("androidx.compose:compose-bom:2024.12.01"))
    implementation("androidx.wear.compose:compose-material:1.4.1")
    implementation("androidx.wear.compose:compose-foundation:1.4.1")
    implementation("androidx.activity:activity-compose:1.9.3")
    implementation("androidx.lifecycle:lifecycle-runtime-ktx:2.8.7")
    implementation("androidx.wear.tiles:tiles:1.4.1")
    implementation("androidx.wear:wear-input:1.2.0") // the watch keyboard, handwriting and dictation
    implementation("androidx.wear.protolayout:protolayout:1.2.1")
    implementation("androidx.concurrent:concurrent-futures:1.2.0")
    implementation("com.google.android.gms:play-services-wearable:18.2.0")
    // Play services brings an old Fragment library; this newer one makes permission requests work right.
    implementation("androidx.fragment:fragment-ktx:1.8.5")
    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-android:1.9.0")
    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-play-services:1.9.0")

    // Screenshot tests of the watch screens, run on the computer (./gradlew :wear:testDebugUnitTest).
    testImplementation("junit:junit:4.13.2")
    testImplementation("org.robolectric:robolectric:4.16")
    testImplementation("androidx.compose.ui:ui-test-junit4")
    debugImplementation("androidx.compose.ui:ui-test-manifest")
}

tasks.withType<Test>().configureEach {
    systemProperty("robolectric.dependency.repo.url", "https://maven-central.storage-download.googleapis.com/maven2/")
    systemProperty("kaffeprat.shots", layout.buildDirectory.dir("screenshots").get().asFile.path)
}

// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
pluginManagement {
    repositories {
        google()
        // Google's copy of Maven Central, for build machines that can't reach Maven Central.
        // Keep it on a line of its own: F-Droid's recipe deletes this line.
        maven("https://maven-central.storage-download.googleapis.com/maven2/")
        mavenCentral()
        gradlePluginPortal()
    }
}
dependencyResolutionManagement {
    repositoriesMode.set(RepositoriesMode.FAIL_ON_PROJECT_REPOS)
    repositories {
        google()
        // Google's copy of Maven Central (see above). F-Droid's recipe deletes this line.
        maven("https://maven-central.storage-download.googleapis.com/maven2/")
        mavenCentral()
    }
}
rootProject.name = "CoffeeTalk"
// -Pkp.fdroid=true builds the F-Droid edition: no Google Play services, no self-updates, no watch app.
val fdroid = providers.gradleProperty("kp.fdroid").orNull == "true"
include(":app")
include(":reports")
// The watch app talks to the phone through Google Play services, so F-Droid's recipe deletes its folder.
if (file("wear").exists() && !fdroid) include(":wear")

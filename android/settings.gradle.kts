// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
pluginManagement {
    repositories { google(); maven("https://maven-central.storage-download.googleapis.com/maven2/"); mavenCentral(); gradlePluginPortal() }
}
dependencyResolutionManagement {
    repositoriesMode.set(RepositoriesMode.FAIL_ON_PROJECT_REPOS)
    repositories { google(); maven("https://maven-central.storage-download.googleapis.com/maven2/"); mavenCentral() }
}
rootProject.name = "CoffeeTalk"
include(":app")
include(":wear")
include(":reports")

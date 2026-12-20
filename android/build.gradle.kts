// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
import java.util.Properties

plugins {
    id("com.android.application") version "8.13.2" apply false
    id("com.android.library") version "8.13.2" apply false
    id("org.jetbrains.kotlin.android") version "2.1.0" apply false
    id("org.jetbrains.kotlin.plugin.compose") version "2.1.0" apply false
}

// The app's version is written in version.properties, so each release tag holds its own number
// (F-Droid reads it from there). Test builds from GitHub Actions pass KP_VERSION (like
// 0.6.1-dev.42) instead. The version code follows from the version: 0.6.0 is 6000, and a test
// build of 0.6.1 is 6009, just before 0.6.1 itself (6010).
val versionFile = Properties().apply { file("version.properties").inputStream().use { load(it) } }
val appVersion = (System.getenv("KP_VERSION")?.takeIf { it.isNotBlank() } ?: versionFile.getProperty("versionName")).removePrefix("v")
val appVersionCode = Regex("""^(\d+)\.(\d{1,2})\.(\d{1,2})(-.+)?$""").matchEntire(appVersion)?.let { m ->
    val (major, minor, patch, test) = m.destructured
    major.toInt() * 100_000 + minor.toInt() * 1_000 + patch.toInt() * 10 - (if (test.isEmpty()) 0 else 1)
} ?: error("The version \"$appVersion\" should look like 1.2.3")
if (appVersion == versionFile.getProperty("versionName")) {
    check(versionFile.getProperty("versionCode") == appVersionCode.toString()) {
        "version.properties: versionCode should be $appVersionCode for version $appVersion"
    }
}
extra["appVersion"] = appVersion
extra["appVersionCode"] = appVersionCode

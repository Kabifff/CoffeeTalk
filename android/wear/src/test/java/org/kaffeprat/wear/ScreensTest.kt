// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the Kaffeprat contributors
package org.kaffeprat.wear

import android.graphics.Bitmap
import android.graphics.Canvas
import androidx.activity.ComponentActivity
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode
import java.io.File

/** Draws each watch screen on a round 1.4-inch-class display and saves pictures to build/screenshots. */
@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w227dp-h227dp-small-notlong-round-watch-xhdpi-keyshidden-nonav")
class ScreensTest {
    @get:Rule val compose = createAndroidComposeRule<ComponentActivity>()

    private val pc = Server("Desktop PC", "http://192.168.1.20:11500/", "kp_test")

    private fun shot(name: String, ui: Ui, level: Float = 0f, speakOn: Boolean = true) {
        compose.mainClock.autoAdvance = false
        compose.setContent { WatchApp(ui, level, pc, speakOn, WatchActions()) }
        compose.mainClock.advanceTimeBy(700)
        lateinit var bmp: Bitmap
        compose.runOnUiThread {
            val v = compose.activity.window.decorView
            bmp = Bitmap.createBitmap(v.width, v.height, Bitmap.Config.ARGB_8888)
            v.draw(Canvas(bmp))
        }
        val dir = File(System.getProperty("kaffeprat.shots") ?: "build/screenshots").apply { mkdirs() }
        File(dir, "$name.png").outputStream().use { bmp.compress(Bitmap.CompressFormat.PNG, 100, it) }
    }

    @Test fun ready() = shot("1-ready", Ui.Ready())
    @Test fun listening() = shot("2-listening", Ui.Listening(false), level = 0.6f)
    @Test fun thinking() = shot("3-thinking", Ui.Thinking(viaPhone = true))
    @Test fun answer() = shot(
        "4-answer",
        Ui.Answer(
            "How long should I rest a pour-over after roasting?",
            "For most light and medium roasts, give the beans three to seven days after roasting. " +
                "Darker roasts are often ready in two or three. Resting lets carbon dioxide escape, " +
                "so the bloom is calmer and the cup tastes clearer.",
            speaking = true,
        ),
    )
    @Test fun answerDone() = shot(
        "4b-answer-done",
        Ui.Answer("What's the weather like for a mesh node on the roof?", "Short answer.", speaking = false),
    )
    @Test fun setup() = shot("5-setup", Ui.NeedsPhone)
    @Test fun problem() = shot("6-problem", Ui.Problem("Couldn't reach Desktop PC. Is the computer on, and is your phone nearby or the watch on Wi-Fi?"))
    @Test fun crash() = shot("7-crash", Ui.CrashAsk(1))
}

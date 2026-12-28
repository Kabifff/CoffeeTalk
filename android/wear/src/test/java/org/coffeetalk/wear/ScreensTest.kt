// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
package org.coffeetalk.wear

import android.graphics.Bitmap
import android.graphics.Canvas
import androidx.activity.ComponentActivity
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import androidx.compose.ui.test.onRoot
import androidx.compose.ui.test.performTouchInput
import androidx.compose.ui.test.swipeUp
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode
import java.io.File

private val pc = Server("Desktop PC", "http://192.168.1.20:11500/", "kp_test", user = "Chris")
private val now = System.currentTimeMillis() / 1000

private val someChats = listOf(
    ChatInfo("a1", "Resting beans after roasting", now - 120),
    ChatInfo("b2", "Solar enclosure for the Heltec node", now - 3 * 3600, live = true),
    ChatInfo("c3", "Lawns to Legumes plant list", now - 3 * 86400),
    ChatInfo("d4", "Cancun excursions", now - 40 * 86400),
)

private val roastChat = Conversation(
    ChatInfo("a1", "Resting beans after roasting", now - 120),
    listOf(
        Turn("user", "How long should I rest a pour-over after roasting?"),
        Turn(
            "assistant",
            "For most light and medium roasts, give the beans three to seven days after roasting. " +
                "Darker roasts are often ready in two or three.",
        ),
        Turn("user", "And for espresso?"),
        Turn("assistant", "Longer: about one to two weeks, so the shot is steadier and less sour."),
    ),
)

/** Draws the watch screens and saves pictures to build/screenshots. */
abstract class WatchShots(private val prefix: String) {
    @get:Rule val compose = createAndroidComposeRule<ComponentActivity>()

    protected fun shot(name: String, ui: Ui, home: Home = Home(), level: Float = 0f, speakOn: Boolean = true, scroll: Int = 0) {
        compose.mainClock.autoAdvance = false
        compose.setContent { WatchApp(ui, level, pc, speakOn, WatchActions(), home) }
        compose.mainClock.advanceTimeBy(700)
        repeat(scroll) {
            compose.onRoot().performTouchInput { swipeUp(startY = bottom * 0.8f, endY = top + bottom * 0.2f, durationMillis = 300) }
            compose.mainClock.advanceTimeBy(1500)
        }
        lateinit var bmp: Bitmap
        compose.runOnUiThread {
            val v = compose.activity.window.decorView
            bmp = Bitmap.createBitmap(v.width, v.height, Bitmap.Config.ARGB_8888)
            v.draw(Canvas(bmp))
        }
        val dir = File(System.getProperty("kaffeprat.shots") ?: "build/screenshots").apply { mkdirs() }
        File(dir, "$prefix$name.png").outputStream().use { bmp.compress(Bitmap.CompressFormat.PNG, 100, it) }
    }

    private val full = Home(someChats, computers = 2, version = "0.2.4")

    @Test fun home() = shot("1-home", Ui.Ready(), full)
    @Test fun homeScrolled() = shot("1b-home-scrolled", Ui.Ready(), full, scroll = 1)
    @Test fun homeSettings() = shot("1c-home-settings", Ui.Ready(), full, scroll = 3)
    @Test fun homeLoading() = shot("1d-home-loading", Ui.Ready(), Home(loading = true))
    @Test fun homeEmpty() = shot("1e-home-empty", Ui.Ready("I didn't hear anything."), Home())
    @Test fun homeUpdate() = shot(
        "1f-home-update", Ui.Ready(),
        full.copy(update = "0.4.0", updateStatus = "Getting the update from your phone… 40%", updating = true), scroll = 4,
    )
    @Test fun listening() = shot("2-listening", Ui.Listening(false), level = 0.6f)
    @Test fun thinking() = shot("3-thinking", Ui.Thinking(viaPhone = true, question = "What should I plant in the shade?"))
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
    @Test fun chat() = shot("5-chat", Ui.Chat(roastChat.chat, roastChat))
    @Test fun chatAnswering() = shot("5b-chat-answering", Ui.Chat(roastChat.chat, roastChat.copy(writing = "Longer: about one to two weeks.")))
    @Test fun chatWriting() = shot("5c-chat-writing", Ui.Chat(roastChat.chat, roastChat.copy(writing = "")))
    @Test fun chatLoading() = shot("5d-chat-loading", Ui.Chat(ChatInfo("a1", "Resting beans after roasting")))
    @Test fun setup() = shot("6-setup", Ui.SignIn())
    @Test fun signInProblem() = shot("6-setup-problem", Ui.SignIn(problem = "That code didn't work: it may have expired.", canCancel = true))
    @Test fun problem() = shot("7-problem", Ui.Problem("Couldn't reach Desktop PC. Is the computer on, and is your phone nearby or the watch on Wi-Fi?"))
    @Test fun crash() = shot("8-crash", Ui.CrashAsk(1))
}

/** A 44 mm Galaxy Watch class screen. */
@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w227dp-h227dp-small-notlong-round-watch-xhdpi-keyshidden-nonav")
class ScreensTest : WatchShots("")

/** A small screen: Pixel Watch and 40 mm Galaxy Watch class. */
@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w192dp-h192dp-small-notlong-round-watch-xhdpi-keyshidden-nonav")
class SmallScreensTest : WatchShots("small-")

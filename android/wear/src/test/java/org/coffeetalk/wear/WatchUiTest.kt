// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
package org.coffeetalk.wear

import androidx.activity.ComponentActivity
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.test.hasScrollAction
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.onRoot
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollToNode
import androidx.compose.ui.test.performTouchInput
import androidx.compose.ui.test.swipeRight
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** Taps on the watch screens do what they say. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], qualifiers = "w192dp-h192dp-small-notlong-round-watch-xhdpi-keyshidden-nonav")
class WatchUiTest {
    @get:Rule val compose = createAndroidComposeRule<ComponentActivity>()

    private val pc = Server("Desktop PC", "http://192.168.1.20:11500/", "kp_test")
    private val did = mutableListOf<String>()
    private val actions = WatchActions(
        tapOrb = { did += "talk" },
        type = { did += "type" },
        home = { did += "home" },
        openChat = { did += "open ${it.id}" },
        toggleVoice = { did += "voice" },
        addComputer = { did += "add" },
        signInWithPhone = { did += "phone" },
        signInOnWatch = { did += "watch" },
        nextServer = { did += "computer" },
    )

    @Test fun homeHasEverything() {
        val home = Home(listOf(ChatInfo("a1", "Roast notes"), ChatInfo("b2", "Mesh nodes")), computers = 2)
        compose.setContent { WatchApp(Ui.Ready(), 0f, pc, true, actions, home) }
        fun tap(text: String) {
            compose.onNode(hasScrollAction()).performScrollToNode(hasText(text))
            compose.onNodeWithText(text).performClick()
        }
        tap("Type a question")
        tap("Mesh nodes")
        tap("Speak answers")
        tap("Computer")
        tap("Sign in to a computer")
        assertEquals(listOf("type", "open b2", "voice", "computer", "add"), did)
    }

    @Test fun updateFromPhone() {
        var updates = 0
        compose.setContent { WatchApp(Ui.Ready(), 0f, pc, true, WatchActions(updateWatch = { updates++ }), Home(update = "0.4.0")) }
        compose.onNode(hasScrollAction()).performScrollToNode(hasText("Update to 0.4.0"))
        compose.onNodeWithText("Update to 0.4.0").performClick()
        assertEquals(1, updates)
    }

    @Test fun signInBothWays() {
        compose.setContent { WatchApp(Ui.SignIn(), 0f, null, true, actions, Home()) }
        compose.onNodeWithText("With my phone").performClick()
        compose.onNode(hasScrollAction()).performScrollToNode(hasText("On this watch"))
        compose.onNodeWithText("On this watch").performClick()
        assertEquals(listOf("phone", "watch"), did)
    }

    @Test fun swipeGoesBackHome() {
        val c = Conversation(ChatInfo("a1", "Roast notes"), listOf(Turn("user", "hi"), Turn("assistant", "Hello!")))
        compose.setContent { WatchApp(Ui.Chat(c.chat, c), 0f, pc, true, actions, Home()) }
        compose.onRoot().performTouchInput { swipeRight() }
        compose.waitForIdle()
        assertEquals(listOf("home"), did)
    }

    // Listening and thinking can always be left, so the app never gets stuck on the microphone.
    @Test fun listeningAndThinkingCanBeLeft() {
        var ui by mutableStateOf<Ui>(Ui.Listening(followUp = false))
        compose.setContent { WatchApp(ui, 0.3f, pc, true, actions, Home()) }
        for (screen in listOf(Ui.Listening(false), Ui.Listening(true), Ui.Thinking(false, "hi"), Ui.Thinking(true))) {
            ui = screen
            compose.waitForIdle()
            compose.runOnUiThread { compose.activity.onBackPressedDispatcher.onBackPressed() }
            compose.waitForIdle()
            compose.onRoot().performTouchInput { swipeRight() }
            compose.waitForIdle()
        }
        assertEquals(List(8) { "home" }, did)
    }

    @Test fun backButtonGoesBackHome() {
        compose.setContent { WatchApp(Ui.Answer("hi", "Hello!", speaking = false), 0f, pc, true, actions, Home()) }
        compose.runOnUiThread { compose.activity.onBackPressedDispatcher.onBackPressed() }
        compose.waitForIdle()
        assertEquals(listOf("home"), did)
    }
}

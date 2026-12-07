// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the Kaffeprat contributors
package org.kaffeprat.wear

import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.scale
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.wear.compose.foundation.lazy.ScalingLazyColumn
import androidx.wear.compose.foundation.lazy.ScalingLazyListState
import androidx.wear.compose.foundation.lazy.rememberScalingLazyListState
import androidx.wear.compose.material.Button
import androidx.wear.compose.material.ButtonDefaults
import androidx.wear.compose.material.ChipDefaults
import androidx.wear.compose.material.CircularProgressIndicator
import androidx.wear.compose.material.Colors
import androidx.wear.compose.material.CompactChip
import androidx.wear.compose.material.Icon
import androidx.wear.compose.material.MaterialTheme
import androidx.wear.compose.material.PositionIndicator
import androidx.wear.compose.material.Scaffold
import androidx.wear.compose.material.Text
import androidx.wear.compose.material.TimeText
import androidx.wear.compose.material.scrollAway

// Saint Paul colors, turned up for a black watch screen.
private val Green = Color(0xFF2FD975)
private val River = Color(0xFF22A8F0)
private val Lilac = Color(0xFF8F6BFF)
private val Gold = Color(0xFFFFB300)
private val Orange = Color(0xFFFF7A00)
private val Magenta = Color(0xFFFF3D8B)
private val Muted = Color(0xFFB9C6B0)
private val Brand = listOf(Green, River, Lilac)

/** What the watch is doing right now. */
sealed interface Ui {
    data object NeedsPhone : Ui
    data class Ready(val note: String = "") : Ui
    data class Listening(val followUp: Boolean) : Ui
    data class Thinking(val viaPhone: Boolean) : Ui
    data class Answer(val question: String, val answer: String, val speaking: Boolean) : Ui
    data class Problem(val message: String) : Ui
    /** Kaffeprat crashed last time: send the report? */
    data class CrashAsk(val count: Int, val sending: Boolean = false) : Ui
}

/** What taps on the watch screen do. */
class WatchActions(
    val tapOrb: () -> Unit = {},
    val nextServer: () -> Unit = {},
    val retry: () -> Unit = {},
    val stopSpeaking: () -> Unit = {},
    val toggleVoice: () -> Unit = {},
    val newConversation: () -> Unit = {},
    val sendCrash: (always: Boolean) -> Unit = {},
    val skipCrash: () -> Unit = {},
)

@Composable
fun WatchApp(ui: Ui, level: Float, server: Server?, speakOn: Boolean, actions: WatchActions, update: String = "") {
    MaterialTheme(colors = Colors(primary = Green, secondary = River, onPrimary = Color.Black, background = Color.Black)) {
        val listState = rememberScalingLazyListState(initialCenterItemIndex = 0)
        Scaffold(
            timeText = { TimeText(if (ui is Ui.Answer) Modifier.scrollAway(listState, itemIndex = 0) else Modifier) },
            positionIndicator = { if (ui is Ui.Answer) PositionIndicator(scalingLazyListState = listState) },
        ) {
            when (ui) {
                is Ui.NeedsPhone -> Message(
                    "Set up on your phone",
                    "Open Kaffeprat on your phone, then tap ⌚ next to your computer.",
                )
                is Ui.Answer -> AnswerScreen(ui, speakOn, listState, actions)
                is Ui.Problem -> Message("Hmm…", ui.message, action = "Try again", onAction = actions.retry)
                is Ui.CrashAsk -> CrashScreen(ui, actions)
                else -> OrbScreen(ui, level, server, actions, update)
            }
        }
    }
}

@Composable
private fun OrbScreen(u: Ui, level: Float, server: Server?, actions: WatchActions, update: String) {
    val label = when (u) {
        is Ui.Listening -> if (u.followUp) "Anything else?" else "Listening…"
        is Ui.Thinking -> if (u.viaPhone) "Thinking… (via phone)" else "Thinking…"
        is Ui.Ready -> u.note.ifEmpty { "Tap to ask" }
        else -> ""
    }
    Column(
        Modifier.fillMaxSize().padding(horizontal = 18.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center,
    ) {
        Spacer(Modifier.height(14.dp))
        Orb(u, level, 92.dp, actions.tapOrb)
        Spacer(Modifier.height(10.dp))
        Text(label, textAlign = TextAlign.Center, fontSize = 15.sp, fontWeight = FontWeight.Medium, maxLines = 2)
        if (server != null && u is Ui.Ready) {
            Spacer(Modifier.height(6.dp))
            CompactChip(
                onClick = actions.nextServer,
                label = { Text(server.label, maxLines = 1, fontSize = 12.sp) },
                colors = ChipDefaults.secondaryChipColors(),
            )
        }
        if (update.isNotEmpty() && u is Ui.Ready) {
            Spacer(Modifier.height(4.dp))
            Text("Watch app $update is out", color = Gold, fontSize = 11.sp, textAlign = TextAlign.Center, maxLines = 1)
        }
    }
}

@Composable
private fun Orb(u: Ui, level: Float, size: Dp, onTap: () -> Unit) {
    val pulse = rememberInfiniteTransition(label = "pulse")
    val breathe by pulse.animateFloat(
        1f, 1.06f, infiniteRepeatable(tween(1400, easing = FastOutSlowInEasing), RepeatMode.Reverse), label = "breathe",
    )
    val lvl by animateFloatAsState(level, tween(90), label = "level")
    val colors = when (u) {
        is Ui.Listening -> listOf(Magenta, Orange, Gold)
        else -> Brand
    }
    val scale = when (u) {
        is Ui.Listening -> 1f + lvl * 0.28f
        is Ui.Ready -> breathe
        else -> 1f
    }
    Box(Modifier.size(size + 16.dp), contentAlignment = Alignment.Center) {
        if (u is Ui.Thinking) {
            CircularProgressIndicator(
                modifier = Modifier.size(size + 14.dp), indicatorColor = Gold, trackColor = Color.Transparent, strokeWidth = 4.dp,
            )
        }
        Box(
            Modifier
                .size(size)
                .scale(scale)
                .clip(CircleShape)
                .background(Brush.linearGradient(colors))
                .clickable(onClick = onTap)
                .semantics { contentDescription = if (u is Ui.Listening) "Stop listening" else "Ask Kaffeprat" },
            contentAlignment = Alignment.Center,
        ) {
            Icon(painterResource(R.drawable.ic_mic), contentDescription = null, tint = Color.White, modifier = Modifier.size(size * 0.42f))
        }
    }
}

@Composable
private fun AnswerScreen(u: Ui.Answer, speakOn: Boolean, listState: ScalingLazyListState, actions: WatchActions) {
    val parts = remember(u.answer) { pieces(u.answer.ifBlank { "(no answer)" }) }
    ScalingLazyColumn(
        Modifier.fillMaxSize(),
        state = listState,
        autoCentering = null,
        contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 30.dp, bottom = 40.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        item {
            Text(
                "“${u.question}”", color = Muted, fontStyle = FontStyle.Italic, fontSize = 13.sp,
                textAlign = TextAlign.Center, modifier = Modifier.fillMaxWidth().padding(horizontal = 10.dp, vertical = 4.dp),
            )
        }
        // Short pieces scroll and shrink nicely at the curved edges of a round screen.
        items(parts.size) { i ->
            Text(
                parts[i], fontSize = 15.sp,
                modifier = Modifier.fillMaxWidth().padding(horizontal = 4.dp, vertical = 2.dp)
                    .clickable { if (u.speaking) actions.stopSpeaking() },
            )
        }
        item {
            Row(Modifier.padding(top = 6.dp), horizontalArrangement = Arrangement.Center, verticalAlignment = Alignment.CenterVertically) {
                Button(
                    onClick = actions.tapOrb,
                    colors = ButtonDefaults.buttonColors(backgroundColor = if (u.speaking) Magenta else Green),
                    modifier = Modifier.size(ButtonDefaults.DefaultButtonSize),
                ) {
                    Icon(
                        painterResource(if (u.speaking) R.drawable.ic_stop else R.drawable.ic_mic),
                        contentDescription = if (u.speaking) "Stop talking" else "Ask a follow-up", tint = Color.White,
                    )
                }
                Spacer(Modifier.width(10.dp))
                CompactChip(
                    onClick = actions.toggleVoice,
                    label = { Text(if (speakOn) "Voice on" else "Voice off", fontSize = 12.sp) },
                    colors = ChipDefaults.secondaryChipColors(),
                )
            }
        }
        item {
            CompactChip(
                onClick = actions.newConversation,
                label = { Text("New conversation", fontSize = 12.sp) },
                colors = ChipDefaults.childChipColors(),
                modifier = Modifier.padding(top = 4.dp, bottom = 24.dp),
            )
        }
    }
}

/** After a crash: asks before sending anything. */
@Composable
private fun CrashScreen(u: Ui.CrashAsk, actions: WatchActions) {
    ScalingLazyColumn(
        Modifier.fillMaxSize(),
        autoCentering = null,
        contentPadding = PaddingValues(start = 14.dp, end = 14.dp, top = 28.dp, bottom = 32.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        item { Text("Kaffeprat ran into a problem", fontWeight = FontWeight.Bold, fontSize = 15.sp, textAlign = TextAlign.Center) }
        item {
            Text(
                "Send a report to its developer? It has the version, watch model and what went wrong. Never your questions or answers.",
                color = Muted, fontSize = 12.sp, textAlign = TextAlign.Center, modifier = Modifier.padding(vertical = 6.dp),
            )
        }
        if (u.sending) {
            item { CircularProgressIndicator(indicatorColor = Green, modifier = Modifier.size(28.dp)) }
        } else {
            item {
                CompactChip(onClick = { actions.sendCrash(false) }, label = { Text("Send", fontSize = 13.sp) },
                    colors = ChipDefaults.primaryChipColors(), modifier = Modifier.padding(top = 2.dp))
            }
            item {
                CompactChip(onClick = { actions.sendCrash(true) }, label = { Text("Always send", fontSize = 12.sp) },
                    colors = ChipDefaults.secondaryChipColors(), modifier = Modifier.padding(top = 4.dp))
            }
            item {
                CompactChip(onClick = actions.skipCrash, label = { Text("Don't send", fontSize = 12.sp) },
                    colors = ChipDefaults.childChipColors(), modifier = Modifier.padding(top = 4.dp))
            }
        }
    }
}

/** Splits an answer into paragraphs, and long paragraphs into a couple of sentences each. */
fun pieces(text: String): List<String> = text.trim().split(Regex("\\n\\s*\\n")).flatMap { para ->
    val sentences = para.trim().split(Regex("(?<=[.!?])\\s+(?=[A-Z0-9“\"'(])"))
    if (para.length <= 160) listOf(para.trim())
    else sentences.chunked(2).map { it.joinToString(" ") }
}.filter { it.isNotBlank() }

@Composable
private fun Message(title: String, body: String, action: String? = null, onAction: () -> Unit = {}) {
    Column(
        Modifier.fillMaxSize().padding(horizontal = 22.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center,
    ) {
        Box(
            Modifier.size(34.dp).clip(CircleShape).background(Brush.linearGradient(Brand)),
            contentAlignment = Alignment.Center,
        ) { Icon(painterResource(R.drawable.ic_mic), contentDescription = null, tint = Color.White, modifier = Modifier.size(18.dp)) }
        Spacer(Modifier.height(8.dp))
        Text(title, fontWeight = FontWeight.Bold, fontSize = 15.sp, textAlign = TextAlign.Center)
        Spacer(Modifier.height(4.dp))
        Text(body, color = Muted, fontSize = 12.sp, textAlign = TextAlign.Center, maxLines = 5)
        if (action != null) {
            Spacer(Modifier.height(8.dp))
            CompactChip(onClick = onAction, label = { Text(action, fontSize = 12.sp) })
        }
    }
}

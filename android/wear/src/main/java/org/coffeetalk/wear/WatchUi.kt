// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
package org.coffeetalk.wear

import androidx.activity.compose.BackHandler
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
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.wear.compose.foundation.lazy.ScalingLazyColumn
import androidx.wear.compose.foundation.lazy.ScalingLazyListScope
import androidx.wear.compose.foundation.lazy.ScalingLazyListState
import androidx.wear.compose.foundation.lazy.rememberScalingLazyListState
import androidx.wear.compose.foundation.rememberSwipeToDismissBoxState
import androidx.wear.compose.material.Button
import androidx.wear.compose.material.ButtonDefaults
import androidx.wear.compose.material.Chip
import androidx.wear.compose.material.ChipDefaults
import androidx.wear.compose.material.CircularProgressIndicator
import androidx.wear.compose.material.Colors
import androidx.wear.compose.material.CompactChip
import androidx.wear.compose.material.Icon
import androidx.wear.compose.material.ListHeader
import androidx.wear.compose.material.MaterialTheme
import androidx.wear.compose.material.PositionIndicator
import androidx.wear.compose.material.Scaffold
import androidx.wear.compose.material.Switch
import androidx.wear.compose.material.SwitchDefaults
import androidx.wear.compose.material.SwipeToDismissBox
import androidx.wear.compose.material.Text
import androidx.wear.compose.material.TimeText
import androidx.wear.compose.material.ToggleChip
import androidx.wear.compose.material.ToggleChipDefaults
import androidx.wear.compose.material.scrollAway

// The app's faded colors, light enough for a black watch screen.
private val Green = Color(0xFF5E9468)
private val River = Color(0xFF4F8FA8)
private val Lilac = Color(0xFF8E79B0)
private val Gold = Color(0xFFDDA63F)
private val Orange = Color(0xFFCF7438)
private val Magenta = Color(0xFFC0607F)
private val Muted = Color(0xFFC4BCA2)
private val Brand = listOf(Green, River, Lilac)

/** What the watch is showing right now. */
sealed interface Ui {
    /**
     * Not signed in to a computer yet (or adding another): sign in with the phone, or on the watch
     * with the computer's address and a link code. [busy] says what's happening, [problem] what went wrong.
     */
    data class SignIn(val busy: String = "", val problem: String = "", val canCancel: Boolean = false) : Ui
    /** The home screen: ask, your conversations, settings. [note] says what just happened. */
    data class Ready(val note: String = "") : Ui
    data class Listening(val followUp: Boolean) : Ui
    data class Thinking(val viaPhone: Boolean, val question: String = "") : Ui
    data class Answer(val question: String, val answer: String, val speaking: Boolean) : Ui
    /** One conversation; [conversation] is null while it loads. */
    data class Chat(val info: ChatInfo, val conversation: Conversation? = null, val problem: String = "") : Ui
    data class Problem(val message: String) : Ui
    /** CoffeeTalk crashed last time: send the report? */
    data class CrashAsk(val count: Int, val sending: Boolean = false) : Ui
}

/** What the home screen lists. */
data class Home(
    val chats: List<ChatInfo> = emptyList(),
    val loading: Boolean = false,
    val problem: String = "",
    val computers: Int = 1,
    val version: String = "",
    val update: String = "",
    /** How updating from the phone is going, or "". */
    val updateStatus: String = "",
    val updating: Boolean = false,
)

/** What taps on the watch screen do. */
class WatchActions(
    val tapOrb: () -> Unit = {},
    val type: () -> Unit = {},
    val nextServer: () -> Unit = {},
    val retry: () -> Unit = {},
    val home: () -> Unit = {},
    val stopSpeaking: () -> Unit = {},
    val toggleVoice: () -> Unit = {},
    val signInWithPhone: () -> Unit = {},
    val signInOnWatch: () -> Unit = {},
    val addComputer: () -> Unit = {},
    val openChat: (ChatInfo) -> Unit = {},
    val openCurrent: () -> Unit = {},
    val reload: () -> Unit = {},
    val sendCrash: (always: Boolean) -> Unit = {},
    val skipCrash: () -> Unit = {},
    val updateWatch: () -> Unit = {},
)

@Composable
fun WatchApp(ui: Ui, level: Float, server: Server?, speakOn: Boolean, actions: WatchActions, home: Home = Home()) {
    MaterialTheme(colors = Colors(primary = Green, secondary = River, onPrimary = Color.Black, background = Color.Black)) {
        // A conversation, an answer, a problem, listening or thinking goes back to the home screen with a
        // swipe or the back button, so you can always get out (an answer on its way shows up in your conversations).
        val canGoBack = ui is Ui.Chat || ui is Ui.Answer || ui is Ui.Problem || ui is Ui.Listening || ui is Ui.Thinking ||
            (ui is Ui.SignIn && ui.canCancel)
        BackHandler(enabled = canGoBack, onBack = actions.home)
        if (canGoBack) {
            val swipe = rememberSwipeToDismissBoxState()
            SwipeToDismissBox(onDismissed = actions.home, state = swipe, backgroundKey = "home", contentKey = ui::class) { behind ->
                if (behind) HomeScreen("", server, speakOn, home, actions) else Screen(ui, level, server, speakOn, actions, home)
            }
        } else {
            Screen(ui, level, server, speakOn, actions, home)
        }
    }
}

@Composable
private fun Screen(ui: Ui, level: Float, server: Server?, speakOn: Boolean, actions: WatchActions, home: Home) {
    when (ui) {
        is Ui.SignIn -> SignInScreen(ui, actions)
        is Ui.Ready -> HomeScreen(ui.note, server, speakOn, home, actions)
        is Ui.Answer -> AnswerScreen(ui, speakOn, actions)
        is Ui.Chat -> ChatScreen(ui, actions)
        is Ui.Problem -> Message("Hmm…", ui.message, listOf("Try again" to actions.retry, "Home" to actions.home))
        is Ui.CrashAsk -> CrashScreen(ui, actions)
        is Ui.Listening, is Ui.Thinking -> OrbScreen(ui, level, actions)
    }
}

/** A scrolling screen with the time at the top (which moves away as you scroll) and a scroll bar. */
@Composable
private fun Scrolling(
    state: ScalingLazyListState,
    padding: PaddingValues = PaddingValues(start = 10.dp, end = 10.dp, top = 28.dp, bottom = 36.dp),
    content: ScalingLazyListScope.() -> Unit,
) {
    Scaffold(
        timeText = { TimeText(Modifier.scrollAway(state)) },
        positionIndicator = { PositionIndicator(scalingLazyListState = state) },
    ) {
        ScalingLazyColumn(
            Modifier.fillMaxSize(),
            state = state,
            contentPadding = padding,
            horizontalAlignment = Alignment.CenterHorizontally,
            content = content,
        )
    }
}

@Composable
private fun HomeScreen(note: String, server: Server?, speakOn: Boolean, home: Home, actions: WatchActions) {
    val state = rememberScalingLazyListState(initialCenterItemIndex = 1)
    Scrolling(state) {
        item { Orb(Ui.Ready(), 0f, if (smallScreen()) 48.dp else 60.dp, actions.tapOrb) }
        item {
            Text(
                note.ifEmpty { "Tap to talk" }, fontSize = 14.sp, fontWeight = FontWeight.Medium, textAlign = TextAlign.Center,
                maxLines = 2, modifier = Modifier.padding(horizontal = 12.dp),
            )
        }
        item {
            Chip(
                label = { Text("Type a question", maxLines = 1) },
                onClick = actions.type,
                icon = { Icon(painterResource(R.drawable.ic_keyboard), contentDescription = null, modifier = Modifier.size(ChipDefaults.IconSize)) },
                colors = ChipDefaults.primaryChipColors(),
                modifier = Modifier.fillMaxWidth(),
            )
        }
        item { ListHeader { Text("Conversations", color = Muted) } }
        when {
            home.chats.isEmpty() && home.loading -> item {
                CircularProgressIndicator(indicatorColor = Green, modifier = Modifier.size(24.dp))
            }
            home.chats.isEmpty() && home.problem.isNotEmpty() -> {
                item { Hint(home.problem) }
                item { SmallChip("Try again", R.drawable.ic_refresh, actions.reload) }
            }
            home.chats.isEmpty() -> item { Hint("Nothing yet. What you ask here, on your phone or on your computer shows up here.") }
            else -> {
                home.chats.forEach { c -> item(key = c.id) { ChatChip(c, actions) } }
                item {
                    if (home.problem.isNotEmpty()) Hint(home.problem)
                    else SmallChip(if (home.loading) "Refreshing…" else "Refresh", R.drawable.ic_refresh, actions.reload)
                }
            }
        }
        item { ListHeader { Text("Settings", color = Muted) } }
        item { Toggle("Speak answers", speakOn, actions.toggleVoice) }
        if (server != null) item {
            Chip(
                label = { Text("Computer", maxLines = 1) },
                secondaryLabel = {
                    Text(if (home.computers > 1) "${server.label} · tap to switch" else server.label, maxLines = 2, overflow = TextOverflow.Ellipsis)
                },
                onClick = actions.nextServer,
                icon = { Icon(painterResource(R.drawable.ic_computer), contentDescription = null, modifier = Modifier.size(ChipDefaults.IconSize)) },
                colors = ChipDefaults.secondaryChipColors(),
                modifier = Modifier.fillMaxWidth(),
            )
        }
        item { SmallChip("Sign in to a computer", R.drawable.ic_computer, actions.addComputer) }
        if (home.update.isNotEmpty()) item {
            Chip(
                label = { Text("Update to ${home.update}", maxLines = 1) },
                secondaryLabel = { Text(if (home.updating) "Updating…" else "From your phone", maxLines = 1) },
                onClick = { if (!home.updating) actions.updateWatch() },
                icon = { Icon(painterResource(R.drawable.ic_refresh), contentDescription = null, modifier = Modifier.size(ChipDefaults.IconSize)) },
                colors = ChipDefaults.primaryChipColors(backgroundColor = Gold, contentColor = Color.Black),
                modifier = Modifier.fillMaxWidth(),
            )
        }
        if (home.updateStatus.isNotEmpty()) item {
            Text(
                home.updateStatus,
                color = Gold, fontSize = 12.sp, textAlign = TextAlign.Center, modifier = Modifier.padding(top = 4.dp, start = 8.dp, end = 8.dp),
            )
        }
        if (home.version.isNotEmpty()) item {
            Text("CoffeeTalk ${home.version}", color = Muted, fontSize = 11.sp, modifier = Modifier.padding(top = 4.dp))
        }
    }
}

@Composable
private fun ChatChip(c: ChatInfo, actions: WatchActions) {
    val age = if (c.live) "Answering…" else Chats.ago(c.updatedAt)
    val sub = listOf(c.owner, age).filter { it.isNotEmpty() }.joinToString(" · ")
    Chip(
        label = { Text(c.title, maxLines = 2, overflow = TextOverflow.Ellipsis) },
        secondaryLabel = if (sub.isEmpty()) null else ({ Text(sub, maxLines = 1, color = if (c.live) Gold else Color.Unspecified) }),
        onClick = { actions.openChat(c) },
        icon = { Icon(painterResource(R.drawable.ic_chat), contentDescription = null, modifier = Modifier.size(ChipDefaults.SmallIconSize)) },
        colors = ChipDefaults.secondaryChipColors(),
        modifier = Modifier.fillMaxWidth(),
    )
}

@Composable
private fun Toggle(label: String, on: Boolean, flip: () -> Unit, hint: String = "") {
    ToggleChip(
        checked = on,
        onCheckedChange = { flip() },
        label = { Text(label, maxLines = 2) },
        secondaryLabel = if (hint.isEmpty() || on) null else ({ Text(hint, maxLines = 1, color = Muted) }),
        toggleControl = { Switch(checked = on, colors = SwitchDefaults.colors(checkedThumbColor = Green, checkedTrackColor = Green)) },
        colors = ToggleChipDefaults.toggleChipColors(),
        modifier = Modifier.fillMaxWidth(),
    )
}

@Composable
private fun SmallChip(label: String, icon: Int, onClick: () -> Unit, modifier: Modifier = Modifier) {
    CompactChip(
        onClick = onClick,
        label = { Text(label, fontSize = 12.sp, maxLines = 1) },
        icon = { Icon(painterResource(icon), contentDescription = null, modifier = Modifier.size(ChipDefaults.SmallIconSize)) },
        colors = ChipDefaults.secondaryChipColors(),
        modifier = modifier,
    )
}

/** Signing in: with the phone, or on the watch with an address and a link code. */
@Composable
private fun SignInScreen(u: Ui.SignIn, actions: WatchActions) {
    val state = rememberScalingLazyListState(initialCenterItemIndex = 1)
    Scrolling(state, PaddingValues(start = 12.dp, end = 12.dp, top = 30.dp, bottom = 36.dp)) {
        item {
            Box(
                Modifier.size(34.dp).clip(CircleShape).background(Brush.linearGradient(Brand)),
                contentAlignment = Alignment.Center,
            ) { Icon(painterResource(R.drawable.ic_computer), contentDescription = null, tint = Color.White, modifier = Modifier.size(18.dp)) }
        }
        item { Text("Sign in", fontWeight = FontWeight.Bold, fontSize = 15.sp, textAlign = TextAlign.Center) }
        if (u.busy.isNotEmpty()) {
            item { CircularProgressIndicator(indicatorColor = Green, modifier = Modifier.size(24.dp)) }
            item { Hint(u.busy) }
            return@Scrolling
        }
        item {
            if (u.problem.isNotEmpty()) Text(u.problem, color = Gold, fontSize = 12.sp, textAlign = TextAlign.Center)
            else Hint("Connect the watch to your CoffeeTalk computer.")
        }
        item {
            Chip(
                label = { Text("With my phone", maxLines = 1) },
                secondaryLabel = { Text("Uses the phone's sign-in", maxLines = 1) },
                onClick = actions.signInWithPhone,
                colors = ChipDefaults.primaryChipColors(),
                modifier = Modifier.fillMaxWidth(),
            )
        }
        item {
            Chip(
                label = { Text("On this watch", maxLines = 1) },
                secondaryLabel = { Text("Address and link code", maxLines = 1) },
                onClick = actions.signInOnWatch,
                icon = { Icon(painterResource(R.drawable.ic_keyboard), contentDescription = null, modifier = Modifier.size(ChipDefaults.IconSize)) },
                colors = ChipDefaults.secondaryChipColors(),
                modifier = Modifier.fillMaxWidth(),
            )
        }
        item { Hint("For a link code: CoffeeTalk on your computer → Account → Link a phone or watch.") }
        if (u.canCancel) item { SmallChip("Cancel", R.drawable.ic_home, actions.home) }
    }
}

@Composable
private fun Hint(text: String) {
    Text(text, color = Muted, fontSize = 12.sp, textAlign = TextAlign.Center, modifier = Modifier.padding(horizontal = 10.dp, vertical = 2.dp))
}

/** Listening and thinking: just the circle, big, so it's easy to tap. */
@Composable
private fun OrbScreen(u: Ui, level: Float, actions: WatchActions) {
    val label = when (u) {
        is Ui.Listening -> if (u.followUp) "Anything else?" else "Listening…"
        is Ui.Thinking -> "Thinking…"
        else -> ""
    }
    val hint = when {
        u is Ui.Listening -> "Tap when you're done"
        u is Ui.Thinking && u.viaPhone -> "through your phone"
        else -> ""
    }
    val question = (u as? Ui.Thinking)?.question.orEmpty()
    Scaffold(timeText = { TimeText() }) {
        Column(
            Modifier.fillMaxSize().padding(horizontal = 22.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.Center,
        ) {
            Spacer(Modifier.height(10.dp))
            Orb(u, level, if (smallScreen()) 64.dp else 80.dp, actions.tapOrb)
            Spacer(Modifier.height(6.dp))
            Text(label, textAlign = TextAlign.Center, fontSize = 15.sp, fontWeight = FontWeight.Medium, maxLines = 1)
            if (hint.isNotEmpty()) Text(hint, color = Muted, fontSize = 12.sp, textAlign = TextAlign.Center, maxLines = 1)
            if (question.isNotEmpty()) {
                Text(
                    "“$question”", color = Muted, fontSize = 12.sp, textAlign = TextAlign.Center, maxLines = 2,
                    overflow = TextOverflow.Ellipsis, fontStyle = FontStyle.Italic,
                )
            }
        }
    }
}

/** Pixel Watch and 40 mm Galaxy Watch class screens. */
@Composable
private fun smallScreen() = LocalConfiguration.current.screenHeightDp < 210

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
                .semantics { contentDescription = if (u is Ui.Listening) "Stop listening" else "Ask CoffeeTalk out loud" },
            contentAlignment = Alignment.Center,
        ) {
            Icon(painterResource(R.drawable.ic_mic), contentDescription = null, tint = Color.White, modifier = Modifier.size(size * 0.42f))
        }
    }
}

/** Talk or type: the two ways to ask, side by side. */
@Composable
private fun AskButtons(actions: WatchActions, speaking: Boolean = false) {
    Row(Modifier.padding(top = 6.dp), horizontalArrangement = Arrangement.Center, verticalAlignment = Alignment.CenterVertically) {
        Button(
            onClick = actions.tapOrb,
            colors = ButtonDefaults.buttonColors(backgroundColor = if (speaking) Magenta else Green),
            modifier = Modifier.size(ButtonDefaults.DefaultButtonSize),
        ) {
            Icon(
                painterResource(if (speaking) R.drawable.ic_stop else R.drawable.ic_mic),
                contentDescription = if (speaking) "Stop talking" else "Say more", tint = Color.White,
            )
        }
        Spacer(Modifier.width(12.dp))
        Button(
            onClick = actions.type,
            colors = ButtonDefaults.buttonColors(backgroundColor = River),
            modifier = Modifier.size(ButtonDefaults.DefaultButtonSize),
        ) {
            Icon(painterResource(R.drawable.ic_keyboard), contentDescription = "Type", tint = Color.White)
        }
    }
}

@Composable
private fun AnswerScreen(u: Ui.Answer, speakOn: Boolean, actions: WatchActions) {
    val parts = remember(u.answer) { pieces(u.answer.ifBlank { "(no answer)" }) }
    val state = rememberScalingLazyListState(initialCenterItemIndex = 0)
    Scrolling(state, PaddingValues(start = 16.dp, end = 16.dp, top = 30.dp, bottom = 40.dp)) {
        item { Question(u.question) }
        // Short pieces scroll and shrink nicely at the curved edges of a round screen.
        items(parts.size) { i ->
            Text(
                parts[i], fontSize = 15.sp,
                modifier = Modifier.fillMaxWidth().padding(horizontal = 8.dp, vertical = 2.dp)
                    .clickable { if (u.speaking) actions.stopSpeaking() },
            )
        }
        item { AskButtons(actions, u.speaking) }
        item {
            CompactChip(
                onClick = actions.toggleVoice,
                label = { Text(if (speakOn) "Speaking answers" else "Not speaking", fontSize = 12.sp) },
                colors = ChipDefaults.secondaryChipColors(),
                modifier = Modifier.padding(top = 6.dp),
            )
        }
        item { SmallChip("Whole conversation", R.drawable.ic_chat, actions.openCurrent, Modifier.padding(top = 4.dp)) }
        item { SmallChip("Home", R.drawable.ic_home, actions.home, Modifier.padding(top = 4.dp)) }
    }
}

@Composable
private fun Question(text: String) {
    Text(
        "“$text”", color = Muted, fontStyle = FontStyle.Italic, fontSize = 13.sp,
        textAlign = TextAlign.Center, modifier = Modifier.fillMaxWidth().padding(horizontal = 10.dp, vertical = 4.dp),
    )
}

/** One conversation, newest at the bottom, with talk and type buttons to carry on. */
@Composable
private fun ChatScreen(u: Ui.Chat, actions: WatchActions) {
    val c = u.conversation
    // Each turn is cut into short pieces; the screen opens on the start of the latest turn.
    val rows = remember(c) {
        val out = mutableListOf<Pair<String, String>>() // (kind, text)
        var lastStart = 0
        c?.turns?.forEach { t ->
            lastStart = out.size
            if (t.role == "user") out.add("you" to t.text) else pieces(t.text).forEach { out.add("kp" to it) }
        }
        c?.writing?.let { w ->
            lastStart = out.size
            if (w.isEmpty()) out.add("thinking" to "")
            else {
                pieces(w).forEach { out.add("kp" to it) }
                out.add("writing" to "")
            }
        }
        out to lastStart
    }
    val headerItems = 1 + (if (c == null || u.problem.isNotEmpty()) 1 else 0) + (if (c?.more == true) 1 else 0)
    val state = remember(u.info.id, rows.first.size) { ScalingLazyListState(initialCenterItemIndex = headerItems + rows.second) }
    Scrolling(state, PaddingValues(start = 14.dp, end = 14.dp, top = 30.dp, bottom = 40.dp)) {
        item {
            Text(
                u.info.title, fontWeight = FontWeight.Bold, fontSize = 14.sp, textAlign = TextAlign.Center, maxLines = 2,
                overflow = TextOverflow.Ellipsis, modifier = Modifier.padding(horizontal = 12.dp, vertical = 4.dp),
            )
        }
        when {
            u.problem.isNotEmpty() -> item { Hint(u.problem) }
            c == null -> item { CircularProgressIndicator(indicatorColor = Green, modifier = Modifier.size(24.dp)) }
        }
        if (c?.more == true) item { Hint("Earlier messages are on your phone and computer.") }
        if (c != null && c.turns.isEmpty() && c.writing == null) item { Hint("Nothing here yet. Ask something!") }
        rows.first.forEach { (kind, text) ->
            item {
                when (kind) {
                    "you" -> Question(text)
                    "thinking" -> Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.padding(4.dp)) {
                        CircularProgressIndicator(indicatorColor = Gold, modifier = Modifier.size(16.dp), strokeWidth = 2.dp)
                        Spacer(Modifier.width(6.dp))
                        Text("Thinking…", color = Gold, fontSize = 13.sp)
                    }
                    "writing" -> Text("Writing…", color = Gold, fontSize = 12.sp, modifier = Modifier.padding(2.dp))
                    else -> Text(text, fontSize = 15.sp, modifier = Modifier.fillMaxWidth().padding(horizontal = 8.dp, vertical = 2.dp))
                }
            }
        }
        if (u.problem.isNotEmpty()) item { SmallChip("Try again", R.drawable.ic_refresh, actions.retry, Modifier.padding(top = 4.dp)) }
        item { AskButtons(actions) }
        item { SmallChip("All conversations", R.drawable.ic_home, actions.home, Modifier.padding(top = 8.dp)) }
    }
}

/** After a crash: asks before sending anything. */
@Composable
private fun CrashScreen(u: Ui.CrashAsk, actions: WatchActions) {
    val state = rememberScalingLazyListState(initialCenterItemIndex = 0)
    Scrolling(state, PaddingValues(start = 14.dp, end = 14.dp, top = 28.dp, bottom = 32.dp)) {
        item { Text("CoffeeTalk ran into a problem", fontWeight = FontWeight.Bold, fontSize = 15.sp, textAlign = TextAlign.Center) }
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
private fun Message(title: String, body: String, buttons: List<Pair<String, () -> Unit>> = emptyList()) {
    val state = rememberScalingLazyListState(initialCenterItemIndex = 1)
    Scrolling(state, PaddingValues(start = 16.dp, end = 16.dp, top = 30.dp, bottom = 36.dp)) {
        item {
            Box(
                Modifier.size(34.dp).clip(CircleShape).background(Brush.linearGradient(Brand)),
                contentAlignment = Alignment.Center,
            ) { Icon(painterResource(R.drawable.ic_mic), contentDescription = null, tint = Color.White, modifier = Modifier.size(18.dp)) }
        }
        item { Text(title, fontWeight = FontWeight.Bold, fontSize = 15.sp, textAlign = TextAlign.Center) }
        item { Text(body, color = Muted, fontSize = 12.sp, textAlign = TextAlign.Center, modifier = Modifier.padding(horizontal = 4.dp)) }
        buttons.forEachIndexed { i, (label, onClick) ->
            item {
                CompactChip(
                    onClick = onClick, label = { Text(label, fontSize = 12.sp) },
                    colors = if (i == 0) ChipDefaults.primaryChipColors() else ChipDefaults.secondaryChipColors(),
                    modifier = Modifier.padding(top = 4.dp),
                )
            }
        }
    }
}

// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
package org.coffeetalk.wear

import org.json.JSONArray
import org.json.JSONObject
import java.io.IOException
import java.text.SimpleDateFormat
import java.util.Calendar
import java.util.Date
import java.util.Locale

/** One conversation in the list: the same conversations as on the phone and computer. */
data class ChatInfo(
    val id: String,
    val title: String,
    val updatedAt: Long = 0, // seconds
    val live: Boolean = false, // CoffeeTalk is answering in it right now
    val owner: String = "", // someone else's conversation shared with you
)

/** One turn: something you asked ("user") or CoffeeTalk's answer ("assistant"). */
data class Turn(val role: String, val text: String)

/** The last part of a conversation, as much as fits a watch. */
data class Conversation(
    val chat: ChatInfo,
    val turns: List<Turn>,
    val writing: String? = null, // an answer being written right now, on this or another device
    val more: Boolean = false, // earlier turns are on the phone and computer
)

/** Reads CoffeeTalk's answers about conversations. Works with computers old and new. */
object Chats {
    const val SHOWN = 30

    private fun failIfError(body: String) {
        if (!body.trimStart().startsWith("{")) return
        val e = runCatching { JSONObject(body).optString("error") }.getOrDefault("")
        if (e.isNotEmpty()) throw IOException(e)
    }

    private fun info(o: JSONObject, fallbackTitle: String = "Conversation") = ChatInfo(
        id = o.optString("id"),
        title = o.optString("title").trim().ifEmpty { fallbackTitle },
        updatedAt = o.optLong("updatedAt"),
        live = o.optBoolean("live"),
        owner = o.optString("ownerName").takeIf { o.has("ownerId").not() } ?: "",
    )

    fun list(body: String): List<ChatInfo> {
        failIfError(body)
        val a = runCatching { JSONArray(body) }.getOrElse { throw IOException("CoffeeTalk sent back something unexpected.") }
        return (0 until a.length()).mapNotNull { i -> a.optJSONObject(i)?.let { info(it) }?.takeIf { it.id.isNotEmpty() } }.take(SHOWN)
    }

    fun conversation(body: String): Conversation {
        failIfError(body)
        val o = runCatching { JSONObject(body) }.getOrElse { throw IOException("CoffeeTalk sent back something unexpected.") }
        val chat = info(o.optJSONObject("chat") ?: JSONObject())
        val msgs = o.optJSONArray("messages") ?: JSONArray()
        val turns = (0 until msgs.length()).mapNotNull { i ->
            val m = msgs.optJSONObject(i) ?: return@mapNotNull null
            val role = m.optString("role")
            if (role != "user" && role != "assistant") return@mapNotNull null
            var text = m.optString("content").trim()
            if (text.isEmpty()) {
                // A reply that used tools (from a computer without the watch's short form) keeps its words in parts.
                val parts = m.optJSONArray("parts") ?: JSONArray()
                text = (0 until parts.length()).mapNotNull { j ->
                    parts.optJSONObject(j)?.takeIf { it.optString("type") == "text" }?.optString("text")?.trim()?.ifEmpty { null }
                }.joinToString("\n\n")
            }
            if (text.isEmpty() && (m.optJSONArray("images")?.length() ?: 0) > 0) text = "(a picture)"
            if (text.isEmpty()) null else Turn(role, text)
        }
        val live = o.optJSONObject("live")
        return Conversation(
            chat = chat,
            turns = turns.takeLast(SHOWN),
            writing = live?.optString("content")?.trim(),
            more = o.optBoolean("more") || turns.size > SHOWN,
        )
    }

    /** "now", "5 min", "3 h", "Tue", "Mar 4". */
    fun ago(seconds: Long, now: Long = System.currentTimeMillis()): String {
        if (seconds <= 0) return ""
        val ms = seconds * 1000
        val mins = (now - ms) / 60_000
        return when {
            mins < 1 -> "now"
            mins < 60 -> "$mins min"
            mins < 24 * 60 -> "${mins / 60} h"
            mins < 6 * 24 * 60 -> SimpleDateFormat("EEE", Locale.getDefault()).format(Date(ms))
            sameYear(ms, now) -> SimpleDateFormat("MMM d", Locale.getDefault()).format(Date(ms))
            else -> SimpleDateFormat("MMM yyyy", Locale.getDefault()).format(Date(ms))
        }
    }

    private fun sameYear(a: Long, b: Long): Boolean {
        val ca = Calendar.getInstance().apply { timeInMillis = a }
        val cb = Calendar.getInstance().apply { timeInMillis = b }
        return ca.get(Calendar.YEAR) == cb.get(Calendar.YEAR)
    }
}

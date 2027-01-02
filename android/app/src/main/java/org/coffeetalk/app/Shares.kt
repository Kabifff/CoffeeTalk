// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
package org.coffeetalk.app

import android.content.ContentResolver
import android.content.Context
import android.content.Intent
import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.ImageDecoder
import android.net.Uri
import android.provider.OpenableColumns
import android.webkit.MimeTypeMap
import androidx.core.content.IntentCompat
import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.io.IOException
import java.io.InputStream
import java.net.HttpURLConnection
import java.net.URL
import java.util.UUID

/**
 * Things sent here from other apps' Share menu: web pages, pictures, documents, recordings and text.
 *
 * Each is read and copied straight away (Android lets us read it only for a while), then waits here
 * until a CoffeeTalk page takes it into a chat. That can take some time: the computer may have to be
 * found, or picked, or signed in to. The page gets a list of items (toJson) and fetches the copies
 * from addresses only it is told (see open), which MainActivity answers instead of the computer.
 *
 * A shared web page is read by the phone, not the computer: the link was open here, and a computer
 * that fetches any address it's given could be used to look around its own network.
 */
object Shares {
    /** Where the page fetches the copies from, on its own address. */
    const val PATH = "/kaffeprat-shared/"
    const val MAX_FILES = 10
    private const val MAX_BYTES = 50L * 1024 * 1024
    private const val MAX_RECORDING = 500L * 1024 * 1024 // hours of sound, or a long video
    private const val MAX_PAGE = 5L * 1024 * 1024
    private const val MAX_SIDE = 1536 // as big as the chat keeps pictures

    /** kind is "file", "page" (a web page: its link, and its HTML if it could be read) or "text". */
    class Item(val kind: String, val name: String = "", val type: String = "", val file: File? = null, val text: String = "", val error: String = "")

    class Share(val id: String, val items: List<Item>) {
        fun toJson(): JSONObject {
            val list = JSONArray()
            items.forEachIndexed { i, it ->
                list.put(JSONObject().put("kind", it.kind).put("name", it.name).put("type", it.type)
                    .put("text", it.text).put("error", it.error)
                    .put("src", if (it.file != null) "$PATH$id/$i" else ""))
            }
            return JSONObject().put("id", id).put("items", list)
        }
    }

    private val waiting = mutableListOf<Share>()

    @Synchronized fun all(): List<Share> = waiting.toList()

    @Synchronized private fun add(s: Share) { waiting.add(s) }

    /** The page has it in a chat now, or it isn't wanted anymore. */
    @Synchronized
    fun done(id: String) {
        waiting.filter { it.id == id }.forEach { s -> s.items.forEach { it.file?.delete() } }
        waiting.removeAll { it.id == id }
    }

    /** The copy at one of the addresses given to the page, or null. */
    @Synchronized
    fun open(path: String): Item? {
        val parts = path.removePrefix(PATH).split('/')
        if (!path.startsWith(PATH) || parts.size != 2) return null
        return waiting.firstOrNull { it.id == parts[0] }?.items?.getOrNull(parts[1].toIntOrNull() ?: -1)?.takeIf { it.file != null }
    }

    /** What an app sent: files, and the text or link that came with them. */
    class Sent(val files: List<Uri>, val type: String, val text: String, val title: String)

    /** What's in a Share or Process Text intent, or null if it's something else or empty. */
    fun read(ctx: Context, intent: Intent?): Sent? {
        if (intent?.action == Intent.ACTION_PROCESS_TEXT) {
            val selected = intent.getCharSequenceExtra(Intent.EXTRA_PROCESS_TEXT)?.toString()?.trim()?.take(4_000) ?: ""
            if (selected.isEmpty()) return null
            return Sent(emptyList(), "text/plain", selected, "")
        }
        val files = when (intent?.action) {
            Intent.ACTION_SEND -> listOfNotNull(IntentCompat.getParcelableExtra(intent, Intent.EXTRA_STREAM, Uri::class.java))
            Intent.ACTION_SEND_MULTIPLE -> IntentCompat.getParcelableArrayListExtra(intent, Intent.EXTRA_STREAM, Uri::class.java) ?: emptyList<Uri>()
            else -> return null
        }.filterNotNull().filter { allowed(ctx, it) }
        val text = intent.getCharSequenceExtra(Intent.EXTRA_TEXT)?.toString()?.trim() ?: ""
        val title = (intent.getStringExtra(Intent.EXTRA_SUBJECT) ?: intent.getStringExtra(Intent.EXTRA_TITLE) ?: "").trim()
        if (files.isEmpty() && text.isEmpty()) return null
        return Sent(files, intent.type ?: "", text, title)
    }

    /** Only what the other app may give away: never a path, or CoffeeTalk's own files. */
    private fun allowed(ctx: Context, uri: Uri): Boolean {
        val owner = uri.authority?.substringAfterLast('@') ?: return false
        return uri.scheme == ContentResolver.SCHEME_CONTENT && owner != ctx.packageName && !owner.startsWith(ctx.packageName + ".")
    }

    private val LINK = Regex("""https?://[^\s<>"]+""", RegexOption.IGNORE_CASE)

    /** The web address in some shared text, when there's exactly one. */
    fun linkIn(text: String): String? {
        val found = LINK.findAll(text).map { m ->
            var u = m.value.trimEnd('.', ',', ';', ':', '!', '?', '\'', '”', '’', '»')
            if (u.endsWith(")") && '(' !in u) u = u.dropLast(1)
            u
        }.distinct().toList()
        return found.singleOrNull()
    }

    /** Copies and reads what was sent, and keeps it for the page. Slow: not on the main thread. */
    fun prepare(ctx: Context, sent: Sent, userAgent: String): Share {
        val id = UUID.randomUUID().toString()
        val dir = File(ctx.cacheDir, "shared").apply { mkdirs() }
        // Copies left behind when the app was stopped before a page took them.
        val kept = all().flatMap { it.items }.mapNotNull { it.file?.name }.toSet()
        dir.listFiles()?.forEach { if (it.name !in kept && System.currentTimeMillis() - it.lastModified() > 3_600_000) it.delete() }
        val items = mutableListOf<Item>()
        sent.files.take(MAX_FILES).forEachIndexed { i, uri -> items.add(copy(ctx, uri, sent.type, File(dir, "$id-$i"))) }
        val link = if (sent.files.isEmpty()) linkIn(sent.text) else null
        if (link != null) items.add(fetch(link, sent.title, userAgent, File(dir, "$id-page")))
        // Words around the link are kept, with the link; a link alone is shown as its page.
        if (sent.text.isNotEmpty() && sent.text != link) items.add(Item("text", text = sent.text))
        return Share(id, items).also { add(it) }
    }

    private fun copy(ctx: Context, uri: Uri, sentType: String, to: File): Item {
        val cr = ctx.contentResolver
        val type = (runCatching { cr.getType(uri) }.getOrNull() ?: sentType.takeUnless { it.contains('*') } ?: "").lowercase()
        val recording = type.startsWith("audio/") || type.startsWith("video/")
        var name = runCatching {
            cr.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)?.use { c -> if (c.moveToFirst()) c.getString(0) else null }
        }.getOrNull()?.trim()?.ifEmpty { null } ?: if (type.startsWith("image/")) "Picture" else if (recording) "Recording" else "Document"
        if ('.' !in name) MimeTypeMap.getSingleton().getExtensionFromMimeType(type)?.let { name += ".$it" }
        // The chat keeps a smaller copy of a picture, so make it here: phone photos can be huge, and
        // the page can't open HEIC ones.
        if (type.startsWith("image/") && runCatching { shrink(ctx, uri, to) }.isSuccess) return Item("file", name, "image/jpeg", to)
        return try {
            val input = cr.openInputStream(uri) ?: throw IOException("It can't be opened")
            input.use { save(it, to, if (recording) MAX_RECORDING else MAX_BYTES) }
            Item("file", name, type, to)
        } catch (e: TooBig) {
            to.delete()
            Item("file", name, type, error = "big")
        } catch (e: Exception) { // IOException, SecurityException, or whatever the other app throws
            to.delete()
            Item("file", name, type, error = "read")
        }
    }

    private class TooBig : IOException("Too big")

    private fun save(input: InputStream, to: File, max: Long) {
        var n = 0L
        val buf = ByteArray(64 * 1024)
        to.outputStream().use { out ->
            while (true) {
                val r = input.read(buf)
                if (r < 0) break
                n += r
                if (n > max) throw TooBig()
                out.write(buf, 0, r)
            }
        }
    }

    private fun shrink(ctx: Context, uri: Uri, to: File) {
        val pic = ImageDecoder.decodeBitmap(ImageDecoder.createSource(ctx.contentResolver, uri)) { d, info, _ ->
            d.allocator = ImageDecoder.ALLOCATOR_SOFTWARE
            val s = MAX_SIDE.toDouble() / maxOf(info.size.width, info.size.height)
            if (s < 1) d.setTargetSize(maxOf(1, (info.size.width * s).toInt()), maxOf(1, (info.size.height * s).toInt()))
        }
        // See-through parts turn white, not black.
        val flat = Bitmap.createBitmap(pic.width, pic.height, Bitmap.Config.ARGB_8888)
        Canvas(flat).apply { drawColor(Color.WHITE); drawBitmap(pic, 0f, 0f, null) }
        to.outputStream().use { if (!flat.compress(Bitmap.CompressFormat.JPEG, 95, it)) throw IOException("Couldn't save the picture") }
    }

    /** Reads a web page (or the PDF or picture a link leads to). */
    private fun fetch(link: String, title: String, userAgent: String, to: File): Item {
        try {
            var url = URL(link)
            repeat(8) {
                if (url.protocol != "http" && url.protocol != "https") throw IOException("Not a web address")
                val c = url.openConnection() as HttpURLConnection
                try {
                    c.connectTimeout = 10_000
                    c.readTimeout = 15_000
                    c.instanceFollowRedirects = false // done here, as Java won't go from http to https
                    c.setRequestProperty("User-Agent", userAgent)
                    c.setRequestProperty("Accept", "text/html,application/xhtml+xml,application/pdf,text/plain;q=0.9,*/*;q=0.8")
                    c.setRequestProperty("Accept-Language", java.util.Locale.getDefault().toLanguageTag() + ",en;q=0.8")
                    val code = c.responseCode
                    if (code in 300..399) {
                        url = URL(url, c.getHeaderField("Location") ?: throw IOException("Nowhere to go"))
                        return@repeat
                    }
                    if (code != 200) throw IOException("The site answered $code")
                    val type = c.contentType ?: "text/html"
                    val plain = type.substringBefore(';').trim().lowercase()
                    val page = plain == "text/html" || plain == "application/xhtml+xml"
                    if (!page && plain != "application/pdf" && plain != "text/plain" && !plain.startsWith("image/")) throw IOException("Not a page")
                    c.inputStream.use { save(it, to, if (page) MAX_PAGE else MAX_BYTES) }
                    if (page) return Item("page", title, type, to, link)
                    var name = Uri.decode(url.path.substringAfterLast('/')).ifEmpty { url.host }
                    if (plain == "application/pdf" && !name.endsWith(".pdf", true)) name += ".pdf"
                    return Item("file", name, plain, to)
                } finally { c.disconnect() }
            }
            throw IOException("Too many redirects")
        } catch (e: Exception) { // no connection, an odd address, a site that says no
            to.delete()
            return Item("page", title, "", null, link, "read")
        }
    }
}

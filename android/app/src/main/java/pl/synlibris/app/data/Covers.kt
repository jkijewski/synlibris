package pl.synlibris.app.data

import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.util.LruCache
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import java.io.File

/** Small cover cache (APP-030): memory plus at most 20 MB on disk, deleted on unpairing. */
class Covers(cacheDir: File) {
    private val dir = File(cacheDir, "covers").apply { mkdirs() }
    private val mem = object : LruCache<String, Bitmap>(16 * 1024 * 1024) {
        override fun sizeOf(key: String, value: Bitmap) = value.byteCount
    }

    suspend fun get(api: Api, id: String, thumb: Boolean): Bitmap? =
        get(id + if (thumb) "_t" else "") { api.cover(id, thumb) }

    /** A wish's cover (WISH-010), cached like an item's. */
    suspend fun wish(api: Api, id: String): Bitmap? = get("w_$id") { api.wishCover(id) }

    private suspend fun get(key: String, fetch: suspend () -> ByteArray?): Bitmap? {
        mem.get(key)?.let { return it }
        return withContext(Dispatchers.IO) {
            val f = File(dir, "$key.jpg")
            val bytes = if (f.exists()) f.readBytes().also { f.setLastModified(System.currentTimeMillis()) } else
                runCatching { fetch() }.getOrNull()?.also { f.writeBytes(it); trim() }
            bytes?.let { BitmapFactory.decodeByteArray(it, 0, it.size) }?.also { mem.put(key, it) }
        }
    }

    fun forget(id: String) {
        listOf(id, id + "_t").forEach { mem.remove(it); File(dir, "$it.jpg").delete() }
    }

    fun clear() {
        mem.evictAll()
        dir.listFiles()?.forEach { it.delete() }
    }

    private fun trim() {
        val files = dir.listFiles()?.sortedBy { it.lastModified() } ?: return
        var total = files.sumOf { it.length() }
        for (f in files) {
            if (total <= MAX_BYTES) break
            total -= f.length()
            f.delete()
        }
    }

    companion object {
        const val MAX_BYTES = 20L * 1024 * 1024
    }
}

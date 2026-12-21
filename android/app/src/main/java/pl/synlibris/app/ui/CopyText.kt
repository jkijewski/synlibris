package pl.synlibris.app.ui

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context

/**
 * The app's only clipboard write (APP-040, LEND-090, SHARE-045): the user
 * taps Copy on a prepared reminder or message text, or Copy link on a shared
 * wishlist, and pastes it into a messenger themselves. No other app is
 * opened. scripts/check-privacy.sh allows the clipboard in this file only.
 */
object CopyText {
    fun copy(context: Context, text: String) {
        val cm = context.getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
        cm.setPrimaryClip(ClipData.newPlainText("SynLibris", text))
    }
}

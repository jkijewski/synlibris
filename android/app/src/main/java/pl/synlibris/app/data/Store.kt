package pl.synlibris.app.data

import android.content.Context
import androidx.core.content.edit
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Base64
import java.security.KeyStore
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

/**
 * What the phone keeps (APP-030): the NAS addresses (local and remote), the pinned certificate
 * fingerprint and the device token, encrypted with a key that never leaves
 * the Android Keystore. Nothing else; no catalogue data.
 */
open class Store(context: Context) {
    private val prefs = context.getSharedPreferences("synlibris", Context.MODE_PRIVATE)

    data class Pairing(
        val baseUrl: String, // local (home network) address
        val remoteUrl: String?, // used only away from home (APP-015)
        val sharePort: Int,
        val fingerprint: String,
        val token: String,
        val deviceId: String,
        val userName: String,
        val role: String,
    )

    open fun load(): Pairing? {
        val enc = prefs.getString("token", null) ?: return null
        val token = runCatching { decrypt(enc) }.getOrNull() ?: return null
        return Pairing(
            baseUrl = prefs.getString("base_url", "") ?: "",
            remoteUrl = prefs.getString("remote_url", null),
            sharePort = prefs.getInt("share_port", 0),
            fingerprint = prefs.getString("fp", "") ?: "",
            token = token,
            deviceId = prefs.getString("device_id", "") ?: "",
            userName = prefs.getString("user_name", "") ?: "",
            role = prefs.getString("role", "") ?: "",
        )
    }

    open fun save(p: Pairing) {
        prefs.edit(commit = true) {
            putString("base_url", p.baseUrl)
            putString("remote_url", p.remoteUrl)
            putInt("share_port", p.sharePort)
            putString("fp", p.fingerprint)
            putString("token", encrypt(p.token))
            putString("device_id", p.deviceId)
            putString("user_name", p.userName)
            putString("role", p.role)
        }
    }

    /**
     * CAT-080: this phone asks "Where?" after adding an item (default on),
     * and remembers the last place chosen. Kept on the phone only.
     */
    var askPlace: Boolean
        get() = prefs.getBoolean("ask_place", true)
        set(v) { prefs.edit { putBoolean("ask_place", v) } }
    var lastPlace: String
        get() = prefs.getString("last_place", "") ?: ""
        set(v) { prefs.edit { putString("last_place", v) } }

    /** Unpairing deletes everything, including the key (APP-030). */
    fun clear() {
        prefs.edit(commit = true) { clear() }
        runCatching { keyStore().deleteEntry(KEY_ALIAS) }
    }

    private fun keyStore(): KeyStore = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }

    private fun key(): SecretKey {
        (keyStore().getEntry(KEY_ALIAS, null) as? KeyStore.SecretKeyEntry)?.let { return it.secretKey }
        val gen = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore")
        gen.init(
            KeyGenParameterSpec.Builder(KEY_ALIAS, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
                .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                .setKeySize(256)
                .build()
        )
        return gen.generateKey()
    }

    private fun encrypt(plain: String): String {
        val c = Cipher.getInstance("AES/GCM/NoPadding")
        c.init(Cipher.ENCRYPT_MODE, key())
        val out = c.iv + c.doFinal(plain.toByteArray())
        return Base64.encodeToString(out, Base64.NO_WRAP)
    }

    private fun decrypt(enc: String): String {
        val b = Base64.decode(enc, Base64.NO_WRAP)
        val c = Cipher.getInstance("AES/GCM/NoPadding")
        c.init(Cipher.DECRYPT_MODE, key(), GCMParameterSpec(128, b, 0, 12))
        return String(c.doFinal(b, 12, b.size - 12))
    }

    companion object {
        private const val KEY_ALIAS = "synlibris_device_token"
    }
}

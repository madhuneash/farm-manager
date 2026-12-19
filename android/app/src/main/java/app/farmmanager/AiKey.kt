package app.farmmanager

import android.content.Context
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Base64
import java.io.File
import java.security.KeyStore
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

/**
 * The farmer's own Claude API key, for the phone to do the overnight checks, advice and plant photos without a
 * laptop. It is encrypted with a key that never leaves the phone's keystore, kept out of backups, never synced,
 * and only sent to Anthropic. Requests are billed to the key's Anthropic account.
 */
object AiKey {
    private const val ALIAS = "farm-claude-key"
    private fun file(c: Context) = File(c.noBackupFilesDir, "claude-key.enc")
    private fun prefs(c: Context) = c.getSharedPreferences("ai", Context.MODE_PRIVATE)

    private fun secret(): SecretKey {
        val ks = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
        (ks.getKey(ALIAS, null) as? SecretKey)?.let { return it }
        val gen = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore")
        gen.init(KeyGenParameterSpec.Builder(ALIAS, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
            .setBlockModes(KeyProperties.BLOCK_MODE_GCM).setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE).build())
        return gen.generateKey()
    }

    fun save(c: Context, key: String) {
        val cipher = Cipher.getInstance("AES/GCM/NoPadding").apply { init(Cipher.ENCRYPT_MODE, secret()) }
        val out = cipher.iv + cipher.doFinal(key.trim().toByteArray())
        file(c).writeText(Base64.encodeToString(out, Base64.NO_WRAP))
    }

    fun read(c: Context): String? = runCatching {
        val raw = Base64.decode(file(c).readText(), Base64.NO_WRAP)
        val cipher = Cipher.getInstance("AES/GCM/NoPadding").apply { init(Cipher.DECRYPT_MODE, secret(), GCMParameterSpec(128, raw, 0, 12)) }
        String(cipher.doFinal(raw, 12, raw.size - 12))
    }.getOrNull()?.takeIf { it.isNotBlank() }

    fun has(c: Context) = file(c).exists()

    fun clear(c: Context) {
        file(c).delete()
    }

    /** Whether the phone itself runs the check each night (off when a paired laptop does it). */
    fun nightly(c: Context) = prefs(c).getBoolean("nightly", true)
    fun setNightly(c: Context, on: Boolean) = prefs(c).edit().putBoolean("nightly", on).apply()

    /** The most paid requests a month; 0 means no limit. Each night's check uses two or three. */
    fun limit(c: Context) = prefs(c).getInt("limit", 100)
    fun setLimit(c: Context, n: Int) = prefs(c).edit().putInt("limit", n).apply()

    /** "sk-ant-…" keys only, so a mistyped paste is caught before it's tried. */
    fun looksValid(key: String) = key.trim().let { it.startsWith("sk-ant-") && it.length in 40..300 && it.none(Char::isWhitespace) }
}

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

/** A cloud AI service the farmer can use with a key of their own. The engine knows the same ones (internal/agent/cloud.go). */
enum class AiService(val id: String, val label: String, val keys: String, private val start: String) {
    Claude("claude", "Claude", "console.anthropic.com", "sk-ant-"),
    OpenAI("openai", "OpenAI", "platform.openai.com", "sk-"),
    Gemini("gemini", "Gemini", "aistudio.google.com", "");

    /** Catches a mistyped paste, or another service's key, before it is tried. */
    fun looksValid(key: String) = key.trim().let { k -> k.startsWith(start) && k.length in 30..300 && k.none(Char::isWhitespace) && (this == Claude || !k.startsWith("sk-ant-")) && (this != Gemini || !k.startsWith("sk-")) }
}

/**
 * The farmer's own AI keys, for the phone to do the overnight checks, advice, photos and questions without a laptop.
 * Each is encrypted with a key that never leaves the phone's keystore, kept out of backups, never synced, and only
 * sent to its own service, which bills the requests to the farmer's account there. One service is used at a time.
 */
object AiKey {
    private const val ALIAS = "farm-claude-key"
    private fun file(c: Context, s: AiService) = File(c.noBackupFilesDir, "${s.id}-key.enc")
    private fun prefs(c: Context) = c.getSharedPreferences("ai", Context.MODE_PRIVATE)

    private fun secret(): SecretKey {
        val ks = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
        (ks.getKey(ALIAS, null) as? SecretKey)?.let { return it }
        val gen = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore")
        gen.init(KeyGenParameterSpec.Builder(ALIAS, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
            .setBlockModes(KeyProperties.BLOCK_MODE_GCM).setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE).build())
        return gen.generateKey()
    }

    fun service(c: Context) = AiService.entries.firstOrNull { it.id == prefs(c).getString("service", "") } ?: AiService.Claude
    fun setService(c: Context, s: AiService) = prefs(c).edit().putString("service", s.id).commit()

    /** The model chosen for a service; empty = the one the app recommends. */
    fun model(c: Context, s: AiService = service(c)) = prefs(c).getString("model_${s.id}", "").orEmpty()
    fun setModel(c: Context, s: AiService, model: String) = prefs(c).edit().putString("model_${s.id}", model).commit()

    fun save(c: Context, s: AiService, key: String) {
        val cipher = Cipher.getInstance("AES/GCM/NoPadding").apply { init(Cipher.ENCRYPT_MODE, secret()) }
        val out = cipher.iv + cipher.doFinal(key.trim().toByteArray())
        file(c, s).writeText(Base64.encodeToString(out, Base64.NO_WRAP))
    }

    fun read(c: Context, s: AiService = service(c)): String? = runCatching {
        val raw = Base64.decode(file(c, s).readText(), Base64.NO_WRAP)
        val cipher = Cipher.getInstance("AES/GCM/NoPadding").apply { init(Cipher.DECRYPT_MODE, secret(), GCMParameterSpec(128, raw, 0, 12)) }
        String(cipher.doFinal(raw, 12, raw.size - 12))
    }.getOrNull()?.takeIf { it.isNotBlank() }

    fun has(c: Context, s: AiService = service(c)) = file(c, s).exists()

    fun clear(c: Context, s: AiService) {
        file(c, s).delete()
    }

    /** Whether the phone itself runs the check each night (off when a paired laptop does it). */
    fun nightly(c: Context) = prefs(c).getBoolean("nightly", true)
    fun setNightly(c: Context, on: Boolean) = prefs(c).edit().putBoolean("nightly", on).apply()

    /** The most paid requests a month; 0 means no limit. Each night's check uses two or three. */
    fun limit(c: Context) = prefs(c).getInt("limit", 100)
    fun setLimit(c: Context, n: Int) = prefs(c).edit().putInt("limit", n).apply()
}

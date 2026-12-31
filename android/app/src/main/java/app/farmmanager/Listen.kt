package app.farmmanager

import android.content.Context
import android.content.Intent
import android.os.Build
import android.os.Bundle
import android.speech.RecognitionListener
import android.speech.RecognizerIntent
import android.speech.SpeechRecognizer
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue

/** Why nothing was understood, in words that say what to do about it. [loud]: whether the microphone heard anything at all. */
internal fun speechProblem(error: Int, loud: Boolean): String = when (error) {
    SpeechRecognizer.ERROR_NETWORK, SpeechRecognizer.ERROR_NETWORK_TIMEOUT, SpeechRecognizer.ERROR_SERVER, 11 -> "Speaking needs the internet, and it could not be reached. Try again, or type it." // 11: server disconnected
    SpeechRecognizer.ERROR_INSUFFICIENT_PERMISSIONS -> "The microphone is not allowed. Allow it in the phone's settings for this app and for Google."
    12, 13 -> "This phone can't understand this language yet. Choose another language above, or type it." // not supported, not downloaded
    SpeechRecognizer.ERROR_AUDIO, SpeechRecognizer.ERROR_RECOGNIZER_BUSY, SpeechRecognizer.ERROR_CLIENT, 10 -> "The microphone is busy. Close other apps that use it, then try again."
    else -> if (loud) "The words were not clear. Check the language above, then say it again slowly." else "Nothing was heard. Speak close to the phone, and check that the microphone is on."
}

/**
 * Listens inside the app, so the words show as they are said and a problem has a name; the phone's own window only
 * says that it didn't catch it. Used from the main thread only.
 */
internal class Listener(private val context: Context, private val heard: (String) -> Unit, private val failed: (String) -> Unit) : RecognitionListener {
    var on by mutableStateOf(false); private set
    var words by mutableStateOf(""); private set
    var level by mutableFloatStateOf(0f); private set
    private var ears: SpeechRecognizer? = null
    private var tag = ""
    private var tries = 0
    private var low = 99f
    private var high = -99f

    fun start(language: String) { tag = language; tries = 0; listen(false) }

    private fun listen(onPhone: Boolean) {
        stop(); words = ""; low = 99f; high = -99f
        ears = (if (onPhone && Build.VERSION.SDK_INT >= 31) SpeechRecognizer.createOnDeviceSpeechRecognizer(context) else SpeechRecognizer.createSpeechRecognizer(context)).also {
            it.setRecognitionListener(this)
            it.startListening(Intent(RecognizerIntent.ACTION_RECOGNIZE_SPEECH)
                .putExtra(RecognizerIntent.EXTRA_LANGUAGE_MODEL, RecognizerIntent.LANGUAGE_MODEL_FREE_FORM)
                .putExtra(RecognizerIntent.EXTRA_LANGUAGE, tag)
                .putExtra(RecognizerIntent.EXTRA_PARTIAL_RESULTS, true)
                .putExtra(RecognizerIntent.EXTRA_SPEECH_INPUT_COMPLETE_SILENCE_LENGTH_MILLIS, 2500L)
                .putExtra(RecognizerIntent.EXTRA_SPEECH_INPUT_POSSIBLY_COMPLETE_SILENCE_LENGTH_MILLIS, 2500L))
        }
        on = true
    }

    /** The farmer has finished: what was said so far is read now. */
    fun finish() { ears?.stopListening() }

    fun stop() { on = false; level = 0f; ears?.let { it.setRecognitionListener(null); it.cancel(); it.destroy() }; ears = null }

    private fun best(b: Bundle?) = b?.getStringArrayList(SpeechRecognizer.RESULTS_RECOGNITION)?.firstOrNull().orEmpty().trim()

    override fun onPartialResults(b: Bundle?) { best(b).let { if (it.isNotEmpty()) words = it } }
    override fun onResults(b: Bundle?) {
        val said = best(b).ifEmpty { words }
        stop()
        if (said.isEmpty()) failed(speechProblem(SpeechRecognizer.ERROR_NO_MATCH, high - low > 4)) else heard(said)
    }
    override fun onError(error: Int) {
        val said = words; val loud = high - low > 4
        stop()
        when {
            said.isNotEmpty() -> heard(said) // cut off at the end: what was understood still counts
            tries == 0 && error in listOf(SpeechRecognizer.ERROR_CLIENT, SpeechRecognizer.ERROR_RECOGNIZER_BUSY, 11) -> { tries++; listen(false) }
            tries == 0 && error in listOf(SpeechRecognizer.ERROR_NETWORK, SpeechRecognizer.ERROR_NETWORK_TIMEOUT, SpeechRecognizer.ERROR_SERVER)
                && Build.VERSION.SDK_INT >= 31 && SpeechRecognizer.isOnDeviceRecognitionAvailable(context) -> { tries++; listen(true) }
            else -> failed(speechProblem(error, loud))
        }
    }
    override fun onRmsChanged(db: Float) { low = minOf(low, db); high = maxOf(high, db); level = ((db + 2) / 12).coerceIn(0f, 1f) }
    override fun onReadyForSpeech(b: Bundle?) {}
    override fun onBeginningOfSpeech() {}
    override fun onBufferReceived(b: ByteArray?) {}
    override fun onEndOfSpeech() {}
    override fun onEvent(type: Int, b: Bundle?) {}
}

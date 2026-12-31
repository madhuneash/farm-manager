package app.farmmanager

import android.content.Context
import android.content.Intent
import android.os.Build
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.os.SystemClock
import android.speech.RecognitionListener
import android.speech.RecognizerIntent
import android.speech.SpeechRecognizer
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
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

/** The microphone and what understands it. It ends each turn by itself at a pause; [Listener] opens the next one. */
internal interface Mic {
    fun open(language: String, onPhone: Boolean)
    /** No more is said: what was heard so far is read now. */
    fun end()
    fun close()
}

/**
 * Listens inside the app until the farmer presses the button. The phone's speech service stops at every pause, so its turns
 * are joined here, and a pause never ends the entry. Only [QUIET] ms without a new word does. Used from the main thread only.
 * [heard] gets all that was said; [failed] gets what went wrong, and the words understood before it.
 */
internal class Listener(private val heard: (String) -> Unit, private val failed: (String, String) -> Unit, private val clock: () -> Long,
    private val later: (Long, () -> Unit) -> Unit, private val phoneCan: () -> Boolean, mic: (Listener) -> Mic) {
    private val mic = mic(this)
    var on by mutableStateOf(false); private set
    var words by mutableStateOf(""); private set
    var level by mutableFloatStateOf(0f); private set
    /** Seconds until it finishes by itself. */
    var left by mutableIntStateOf(QUIET / 1000); private set
    private var before = "" // what the turns before this one heard
    private var language = ""
    private var turn = 0 // a new number for each start, so that nothing left over from an earlier one counts
    private var open = false
    private var onPhone = false
    private var tries = 0
    private var last = 0L // when a new word was last heard
    private var ended = 0L // when the farmer pressed the button, or 0
    private var low = 99f
    private var high = -99f

    /** Starts listening; what is said is added to [base]. */
    fun start(language: String, base: String = "") {
        stop()
        this.language = language; before = base.trim(); words = before; onPhone = false; tries = 0; ended = 0; low = 99f; high = -99f
        last = clock(); left = QUIET / 1000; on = true; turn++
        begin(); watch(turn)
    }

    private fun begin() { open = true; mic.open(language, onPhone) }

    private fun again() { open = false; val t = turn; later(100) { if (on && t == turn && !open) begin() } }

    private fun watch(t: Int): Unit = later(500) {
        if (on && t == turn) {
            val quiet = clock() - last
            left = ((QUIET - quiet + 999) / 1000).toInt().coerceAtLeast(0)
            if (ended > 0) { if (clock() - ended > 2500) hand() } // the service never answered
            else if (quiet >= QUIET) finish()
            watch(t)
        }
    }

    /** The farmer has finished: the last words are still waited for. */
    fun finish() {
        if (!on || ended > 0) return
        ended = maxOf(1, clock())
        if (open) mic.end() else hand()
    }

    fun stop() { on = false; open = false; level = 0f; mic.close() }

    private fun hand() {
        val said = words
        stop()
        if (said.isEmpty()) failed(speechProblem(SpeechRecognizer.ERROR_NO_MATCH, high - low > 4), "") else heard(said)
    }

    /** What this turn has understood so far. */
    fun partial(text: String) {
        val all = "$before ${text.trim()}".trim()
        if (!on || text.isBlank() || all == words) return
        words = all; last = clock(); tries = 0
    }

    /** The end of a turn, with its words. */
    fun result(text: String) {
        if (!on) return
        partial(text); before = words
        if (ended > 0) hand() else again()
    }

    fun problem(error: Int) {
        if (!on) return
        before = words
        when {
            ended > 0 -> hand()
            error == SpeechRecognizer.ERROR_NO_MATCH || error == SpeechRecognizer.ERROR_SPEECH_TIMEOUT -> again() // only a pause
            tries < 2 && error in listOf(SpeechRecognizer.ERROR_CLIENT, SpeechRecognizer.ERROR_RECOGNIZER_BUSY, 11) -> { tries++; mic.close(); again() }
            !onPhone && error in listOf(SpeechRecognizer.ERROR_NETWORK, SpeechRecognizer.ERROR_NETWORK_TIMEOUT, SpeechRecognizer.ERROR_SERVER) && phoneCan() -> { onPhone = true; mic.close(); again() }
            else -> { val said = words; stop(); failed(speechProblem(error, high - low > 4), said) }
        }
    }

    fun loudness(db: Float) { low = minOf(low, db); high = maxOf(high, db); level = ((db + 2) / 12).coerceIn(0f, 1f) }

    companion object {
        const val QUIET = 10_000
        /** Stands in for the microphone in tests. */
        var stand: ((Listener) -> Mic)? = null

        fun on(context: Context, heard: (String) -> Unit, failed: (String, String) -> Unit): Listener {
            val main = Handler(Looper.getMainLooper())
            return Listener(heard, failed, SystemClock::elapsedRealtime, { ms, what -> main.postDelayed(what, ms) },
                { Build.VERSION.SDK_INT >= 31 && SpeechRecognizer.isOnDeviceRecognitionAvailable(context) }, stand ?: { PhoneMic(context, it) })
        }
    }
}

/** The phone's own speech service. */
private class PhoneMic(private val context: Context, private val to: Listener) : Mic, RecognitionListener {
    private var ears: SpeechRecognizer? = null

    override fun open(language: String, onPhone: Boolean) {
        val e = ears ?: (if (onPhone && Build.VERSION.SDK_INT >= 31) SpeechRecognizer.createOnDeviceSpeechRecognizer(context) else SpeechRecognizer.createSpeechRecognizer(context)).also { it.setRecognitionListener(this); ears = it }
        // A service that heeds the two lengths waits through pauses itself; most don't, and are opened again.
        e.startListening(Intent(RecognizerIntent.ACTION_RECOGNIZE_SPEECH)
            .putExtra(RecognizerIntent.EXTRA_LANGUAGE_MODEL, RecognizerIntent.LANGUAGE_MODEL_FREE_FORM)
            .putExtra(RecognizerIntent.EXTRA_LANGUAGE, language)
            .putExtra(RecognizerIntent.EXTRA_PARTIAL_RESULTS, true)
            .putExtra(RecognizerIntent.EXTRA_SPEECH_INPUT_COMPLETE_SILENCE_LENGTH_MILLIS, Listener.QUIET.toLong())
            .putExtra(RecognizerIntent.EXTRA_SPEECH_INPUT_POSSIBLY_COMPLETE_SILENCE_LENGTH_MILLIS, Listener.QUIET.toLong()))
    }

    override fun end() { ears?.stopListening() }
    override fun close() { ears?.let { it.setRecognitionListener(null); it.cancel(); it.destroy() }; ears = null }

    private fun best(b: Bundle?) = b?.getStringArrayList(SpeechRecognizer.RESULTS_RECOGNITION)?.firstOrNull().orEmpty()

    override fun onPartialResults(b: Bundle?) = to.partial(best(b))
    override fun onResults(b: Bundle?) = to.result(best(b))
    override fun onError(error: Int) = to.problem(error)
    override fun onRmsChanged(db: Float) = to.loudness(db)
    override fun onReadyForSpeech(b: Bundle?) {}
    override fun onBeginningOfSpeech() {}
    override fun onBufferReceived(b: ByteArray?) {}
    override fun onEndOfSpeech() {}
    override fun onEvent(type: Int, b: Bundle?) {}
}

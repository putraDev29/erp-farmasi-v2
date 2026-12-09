package com.farmasi.erp.erp_farmasi_mobile

import android.media.AudioAttributes
import android.media.AudioManager
import android.media.Ringtone
import android.media.RingtoneManager
import android.media.ToneGenerator
import android.os.Build
import io.flutter.embedding.android.FlutterActivity
import io.flutter.embedding.engine.FlutterEngine
import io.flutter.plugin.common.MethodChannel

class MainActivity : FlutterActivity() {
    private var ringtone: Ringtone? = null
    private var tone: ToneGenerator? = null

    override fun configureFlutterEngine(flutterEngine: FlutterEngine) {
        super.configureFlutterEngine(flutterEngine)
        MethodChannel(flutterEngine.dartExecutor.binaryMessenger, "erp/alarm").setMethodCallHandler { call, result ->
            when (call.method) {
                "play" -> { play(); result.success(null) }
                "stop" -> { stop(); result.success(null) }
                "tone_ok" -> { beep(ToneGenerator.TONE_PROP_BEEP, 120); result.success(null) }
                "tone_complete" -> { beep(ToneGenerator.TONE_PROP_BEEP2, 400); result.success(null) }
                "tone_error" -> { beep(ToneGenerator.TONE_SUP_ERROR, 900); result.success(null) }
                else -> result.notImplemented()
            }
        }
    }

    // Bunyi hasil scan picker/checker (volume media).
    private fun beep(type: Int, ms: Int) {
        try {
            val t = tone ?: ToneGenerator(AudioManager.STREAM_MUSIC, 100).also { tone = it }
            t.stopTone()
            t.startTone(type, ms)
        } catch (_: RuntimeException) {
            tone = null // perangkat audio sedang tidak tersedia
        }
    }

    // Bunyi alarm pop-up item batal: volume ALARM, berulang sampai dihentikan.
    private fun play() {
        if (ringtone?.isPlaying == true) return
        val uri = RingtoneManager.getDefaultUri(RingtoneManager.TYPE_ALARM)
            ?: RingtoneManager.getDefaultUri(RingtoneManager.TYPE_NOTIFICATION)
        val r = ringtone ?: RingtoneManager.getRingtone(applicationContext, uri) ?: return
        r.audioAttributes = AudioAttributes.Builder()
            .setUsage(AudioAttributes.USAGE_ALARM)
            .setContentType(AudioAttributes.CONTENT_TYPE_SONIFICATION)
            .build()
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) r.isLooping = true
        ringtone = r
        r.play()
    }

    private fun stop() {
        ringtone?.stop()
    }

    override fun onDestroy() {
        stop()
        tone?.release()
        tone = null
        super.onDestroy()
    }
}

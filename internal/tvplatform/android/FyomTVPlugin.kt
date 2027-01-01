package dev.mygo

import android.app.UiModeManager
import android.content.Context
import android.content.pm.PackageManager
import android.content.res.Configuration
import android.media.MediaMetadata
import android.media.session.MediaSession
import android.media.session.PlaybackState
import org.json.JSONObject

/**
 * Tells Go whether the device is a television, and hands it the media keys
 * of its remote: the system gives those to the active MediaSession, not to
 * the window as the arrows and OK.
 */
class FyomTVPlugin : MyGoPlugin {
    private var session: MediaSession? = null

    override fun call(method: String, args: JSONObject, reply: PluginReply) {
        when (method) {
            "isTV" -> reply.success(JSONObject().put("tv", isTV(PluginHost.context)))
            "start" -> {
                start(args.optString("title"))
                reply.success(null)
            }
            "update" -> {
                update(args)
                reply.success(null)
            }
            "stop" -> {
                stop()
                reply.success(null)
            }
            else -> reply.failure(PluginFailure("NoMethod", method))
        }
    }

    private fun isTV(context: Context): Boolean {
        val mode = context.getSystemService(Context.UI_MODE_SERVICE) as UiModeManager
        if (mode.currentModeType == Configuration.UI_MODE_TYPE_TELEVISION) return true
        val pm = context.packageManager
        if (pm.hasSystemFeature(PackageManager.FEATURE_LEANBACK) || pm.hasSystemFeature("amazon.hardware.fire_tv")) return true
        // Set-top boxes built from plain Android declare neither: they have
        // no touchscreen, as no phone or tablet, but Chromebooks may too.
        return !pm.hasSystemFeature(PackageManager.FEATURE_TOUCHSCREEN) && !pm.hasSystemFeature("org.chromium.arc")
    }

    private fun start(title: String) {
        stop()
        session = MediaSession(PluginHost.context, "fyom").apply {
            setCallback(object : MediaSession.Callback() {
                override fun onPlay() = command("play")
                override fun onPause() = command("pause")
                override fun onStop() = command("stop")
                override fun onSkipToNext() = command("next")
                override fun onFastForward() = command("forward")
                override fun onRewind() = command("rewind")
            })
            setMetadata(MediaMetadata.Builder().putString(MediaMetadata.METADATA_KEY_TITLE, title).build())
            isActive = true
        }
    }

    private fun update(args: JSONObject) {
        val playing = args.optBoolean("playing")
        val state = PlaybackState.Builder()
            .setActions(
                PlaybackState.ACTION_PLAY or PlaybackState.ACTION_PAUSE or PlaybackState.ACTION_PLAY_PAUSE or
                    PlaybackState.ACTION_STOP or PlaybackState.ACTION_SKIP_TO_NEXT or
                    PlaybackState.ACTION_FAST_FORWARD or PlaybackState.ACTION_REWIND
            )
            .setState(
                if (playing) PlaybackState.STATE_PLAYING else PlaybackState.STATE_PAUSED,
                args.optLong("position"),
                if (playing) 1f else 0f
            )
            .build()
        session?.setPlaybackState(state)
    }

    private fun stop() {
        session?.let {
            it.isActive = false
            it.release()
        }
        session = null
    }

    private fun command(name: String) = PluginHost.emit("fyomtv", "command", JSONObject().put("name", name))
}

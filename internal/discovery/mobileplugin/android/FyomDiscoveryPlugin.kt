package dev.mygo

import android.content.Context
import android.net.wifi.WifiManager
import org.json.JSONObject

/** Holds the Wi-Fi multicast lock while Go browses local services. */
class FyomDiscoveryPlugin : MyGoPlugin {
    private var lock: WifiManager.MulticastLock? = null

    override fun call(method: String, args: JSONObject, reply: PluginReply) {
        when (method) {
            "acquire" -> {
                try {
                    if (lock == null) {
                        val wifi = PluginHost.context.applicationContext
                            .getSystemService(Context.WIFI_SERVICE) as WifiManager
                        lock = wifi.createMulticastLock("fyom-discovery").apply {
                            setReferenceCounted(false)
                            acquire()
                        }
                    }
                    reply.success(null)
                } catch (e: Exception) {
                    reply.failure(PluginFailure("MulticastLock", e.message ?: "cannot acquire Wi-Fi multicast lock"))
                }
            }
            "release" -> {
                try {
                    lock?.let { if (it.isHeld) it.release() }
                    lock = null
                    reply.success(null)
                } catch (e: Exception) {
                    reply.failure(PluginFailure("MulticastLock", e.message ?: "cannot release Wi-Fi multicast lock"))
                }
            }
            else -> reply.failure(PluginFailure("NoMethod", method))
        }
    }
}
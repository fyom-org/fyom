package dev.mygo

import android.content.Context
import android.net.nsd.NsdManager
import android.net.nsd.NsdServiceInfo
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.util.Log
import org.json.JSONArray
import org.json.JSONObject
import java.net.Inet6Address
import java.net.InetAddress
import java.util.concurrent.Executor

/**
 * Discovers _fyom._tcp through Android NSD. Using the system browser
 * avoids Go's raw multicast sockets, which cannot list interfaces on
 * Android 11+ because untrusted apps may not bind NETLINK_ROUTE.
 */
class FyomDiscoveryPlugin : MyGoPlugin {
    private val main = Handler(Looper.getMainLooper())
    private val executor = Executor { command -> main.post(command) }

    private var generation = 0
    private var discoveryListener: NsdManager.DiscoveryListener? = null
    private val results = linkedMapOf<String, Candidate>()
    private val pendingResolves = ArrayDeque<NsdServiceInfo>()
    private var resolving = false
    private var inflight = 0
    // Loaded only on API 34+, where NsdManager.ServiceInfoCallback exists.
    private var api34: Api34Resolver? = null

    private data class Candidate(
        var id: String,
        var name: String,
        val addresses: LinkedHashSet<String> = linkedSetOf(),
    )

    override fun call(method: String, args: JSONObject, reply: PluginReply) {
        when (method) {
            "acquire" -> reply.success(null)
            "browse" -> browse(args.optDouble("timeout", 4.0), reply)
            "release" -> {
                stop()
                reply.success(null)
            }
            else -> reply.failure(PluginFailure("NoMethod", method))
        }
    }

    private fun nsd(): NsdManager =
        PluginHost.context.applicationContext.getSystemService(Context.NSD_SERVICE) as NsdManager

    private fun browse(timeout: Double, reply: PluginReply) {
        stop()
        results.clear()
        pendingResolves.clear()
        resolving = false
        inflight = 0
        generation += 1
        val myGeneration = generation
        var answered = false
        var startError: String? = null
        var finished = false

        fun finish() {
            if (answered || myGeneration != generation) return
            if (inflight > 0 && !finished) {
                finished = true
                main.postDelayed({ finish() }, 350)
                return
            }
            answered = true
            val candidates = results.values.filter { it.addresses.isNotEmpty() }
            if (candidates.isEmpty() && startError != null) {
                reply.failure(PluginFailure("Nsd", startError ?: "cannot browse local services"))
                stop()
                return
            }
            val payload = JSONArray()
            for (candidate in candidates) {
                payload.put(
                    JSONObject()
                        .put("id", candidate.id)
                        .put("name", candidate.name)
                        .put("addresses", JSONArray(candidate.addresses.toList())),
                )
            }
            Log.i(TAG, "NSD browse finished with ${candidates.size} candidate(s)")
            reply.success(JSONObject().put("candidates", payload))
            stop()
        }

        val listener = object : NsdManager.DiscoveryListener {
            override fun onStartDiscoveryFailed(serviceType: String, errorCode: Int) {
                onMain {
                    if (myGeneration != generation) return@onMain
                    startError = "NSD discovery failed to start ($errorCode)"
                    Log.w(TAG, startError!!)
                    finish()
                }
            }

            override fun onStopDiscoveryFailed(serviceType: String, errorCode: Int) {
                Log.w(TAG, "NSD discovery failed to stop ($errorCode)")
            }

            override fun onDiscoveryStarted(serviceType: String) {
                Log.i(TAG, "NSD discovery started for $serviceType")
            }

            override fun onDiscoveryStopped(serviceType: String) {}

            override fun onServiceFound(serviceInfo: NsdServiceInfo) {
                onMain {
                    if (myGeneration != generation) return@onMain
                    remember(serviceInfo)
                    resolve(serviceInfo, myGeneration)
                }
            }

            override fun onServiceLost(serviceInfo: NsdServiceInfo) {
                onMain {
                    if (myGeneration != generation) return@onMain
                    results.remove(key(serviceInfo))
                }
            }
        }

        discoveryListener = listener
        try {
            nsd().discoverServices(SERVICE_TYPE, NsdManager.PROTOCOL_DNS_SD, listener)
        } catch (e: Exception) {
            startError = e.message ?: "cannot start NSD discovery"
            Log.w(TAG, startError!!, e)
            finish()
            return
        }
        main.postDelayed({ finish() }, (timeout.coerceAtLeast(0.1) * 1000).toLong())
    }

    private fun remember(serviceInfo: NsdServiceInfo) {
        val key = key(serviceInfo)
        val candidate = results.getOrPut(key) { Candidate(id = key, name = "") }
        txt(serviceInfo, "id")?.takeIf { it.isNotEmpty() }?.let { candidate.id = it }
        txt(serviceInfo, "name")?.let { candidate.name = it }
        addAddresses(candidate, serviceInfo)
    }

    private fun resolve(serviceInfo: NsdServiceInfo, myGeneration: Int) {
        inflight += 1
        if (Build.VERSION.SDK_INT >= 34) {
            resolver34().resolve(serviceInfo, myGeneration)
            return
        }
        pendingResolves.addLast(serviceInfo)
        pumpResolve(myGeneration)
    }

    private fun resolver34(): Api34Resolver {
        api34?.let { return it }
        val created = Api34Resolver(
            manager = nsd(),
            executor = executor,
            generation = { generation },
            onResolved = { remember(it) },
            onDone = { doneResolve() },
        )
        api34 = created
        return created
    }

    @Suppress("DEPRECATION")
    private fun pumpResolve(myGeneration: Int) {
        if (resolving || myGeneration != generation) return
        val next = pendingResolves.removeFirstOrNull() ?: return
        resolving = true
        try {
            nsd().resolveService(
                next,
                object : NsdManager.ResolveListener {
                    override fun onResolveFailed(serviceInfo: NsdServiceInfo, errorCode: Int) {
                        onMain {
                            resolving = false
                            if (myGeneration != generation) return@onMain
                            if (errorCode == NsdManager.FAILURE_ALREADY_ACTIVE) {
                                pendingResolves.addFirst(serviceInfo)
                                main.postDelayed({ pumpResolve(myGeneration) }, 150)
                                return@onMain
                            }
                            Log.w(TAG, "NSD resolve failed ($errorCode) for ${serviceInfo.serviceName}")
                            doneResolve()
                            pumpResolve(myGeneration)
                        }
                    }

                    override fun onServiceResolved(resolved: NsdServiceInfo) {
                        onMain {
                            resolving = false
                            if (myGeneration != generation) return@onMain
                            remember(resolved)
                            doneResolve()
                            pumpResolve(myGeneration)
                        }
                    }
                },
            )
        } catch (e: Exception) {
            resolving = false
            Log.w(TAG, "NSD resolve failed for ${next.serviceName}", e)
            doneResolve()
            pumpResolve(myGeneration)
        }
    }

    private fun doneResolve() {
        if (inflight > 0) inflight -= 1
    }

    private fun addAddresses(candidate: Candidate, serviceInfo: NsdServiceInfo) {
        val port = serviceInfo.port
        if (port !in 1..65535) return
        val hosts = linkedSetOf<InetAddress>()
        if (Build.VERSION.SDK_INT >= 34) {
            hosts.addAll(serviceInfo.hostAddresses)
        }
        @Suppress("DEPRECATION")
        serviceInfo.host?.let { hosts.add(it) }
        for (host in hosts) {
            address(host, port)?.let { candidate.addresses.add(it) }
        }
    }

    private fun address(host: InetAddress, port: Int): String? {
        if (host.isLoopbackAddress || host.isLinkLocalAddress || host.isAnyLocalAddress) {
            return null
        }
        val raw = host.hostAddress ?: return null
        val bare = raw.substringBefore('%')
        if (bare.isEmpty()) return null
        return if (host is Inet6Address) "http://[$bare]:$port" else "http://$bare:$port"
    }

    private fun txt(serviceInfo: NsdServiceInfo, key: String): String? {
        val attributes = serviceInfo.attributes ?: return null
        for ((name, value) in attributes) {
            if (name.equals(key, ignoreCase = true) && value != null) {
                return value.toString(Charsets.UTF_8)
            }
        }
        return null
    }

    private fun key(serviceInfo: NsdServiceInfo): String {
        val name = serviceInfo.serviceName?.trim().orEmpty()
        return name.ifEmpty { "fyom" }
    }

    private fun stop() {
        generation += 1
        discoveryListener?.let { listener ->
            try {
                nsd().stopServiceDiscovery(listener)
            } catch (_: Exception) {
            }
        }
        discoveryListener = null
        api34?.stop()
        api34 = null
        pendingResolves.clear()
        resolving = false
        inflight = 0
    }

    private fun onMain(block: () -> Unit) {
        if (Looper.myLooper() == Looper.getMainLooper()) block() else main.post(block)
    }

    companion object {
        private const val TAG = "fyomdiscovery"
        private const val SERVICE_TYPE = "_fyom._tcp."
    }
}

private class Api34Resolver(
    private val manager: NsdManager,
    private val executor: Executor,
    private val generation: () -> Int,
    private val onResolved: (NsdServiceInfo) -> Unit,
    private val onDone: () -> Unit,
) {
    private val callbacks = mutableListOf<NsdManager.ServiceInfoCallback>()

    fun resolve(serviceInfo: NsdServiceInfo, myGeneration: Int) {
        var completed = false
        val callback = object : NsdManager.ServiceInfoCallback {
            fun complete() {
                if (completed) return
                completed = true
                onDone()
                try {
                    manager.unregisterServiceInfoCallback(this)
                } catch (_: Exception) {
                }
                callbacks.remove(this)
            }

            override fun onServiceInfoCallbackRegistrationFailed(errorCode: Int) {
                if (myGeneration != generation()) return
                Log.w(TAG, "NSD resolve failed ($errorCode) for ${serviceInfo.serviceName}")
                complete()
            }

            override fun onServiceUpdated(updated: NsdServiceInfo) {
                if (myGeneration != generation()) return
                onResolved(updated)
                if (hasAddress(updated)) {
                    complete()
                }
            }

            override fun onServiceLost() {
                if (myGeneration != generation()) return
                complete()
            }

            override fun onServiceInfoCallbackUnregistered() {}
        }
        callbacks.add(callback)
        try {
            manager.registerServiceInfoCallback(serviceInfo, executor, callback)
        } catch (e: Exception) {
            Log.w(TAG, "NSD resolve failed for ${serviceInfo.serviceName}", e)
            callbacks.remove(callback)
            onDone()
        }
    }

    fun stop() {
        for (callback in callbacks.toList()) {
            try {
                manager.unregisterServiceInfoCallback(callback)
            } catch (_: Exception) {
            }
        }
        callbacks.clear()
    }

    private fun hasAddress(serviceInfo: NsdServiceInfo): Boolean {
        if (serviceInfo.port !in 1..65535) return false
        if (serviceInfo.hostAddresses.any { usable(it) }) return true
        @Suppress("DEPRECATION")
        return serviceInfo.host?.let { usable(it) } == true
    }

    private fun usable(host: InetAddress): Boolean =
        !host.isLoopbackAddress && !host.isLinkLocalAddress && !host.isAnyLocalAddress

    companion object {
        private const val TAG = "fyomdiscovery"
    }
}

// Finds fields on the network the phone is on, without being told an address.

package com.frcbom.fieldlink

import android.content.Context
import android.net.nsd.NsdManager
import android.net.nsd.NsdServiceInfo
import android.os.Build
import android.os.Handler
import android.os.Looper
import java.net.Inet4Address
import java.net.InetAddress

// Two computers may answer one after the other, so the first one does not end it at once.
private const val OTHERS_WITHIN_MS = 600L

// Looks for computers that announce this service, such as "_galaxia-fms._tcp", and tells host:port of each. All of it
// happens on one thread.
class Nearby(context: Context, private val type: String, private val done: (List<String>) -> Unit) {
  private val manager = context.getSystemService(Context.NSD_SERVICE) as NsdManager
  private val handler = Handler(Looper.getMainLooper())
  private val fields = LinkedHashSet<String>()
  // Android before 14 finds the address of only one at a time.
  private val waiting = ArrayDeque<NsdServiceInfo>()
  private var asking = false
  private var finished = false

  private val listener = object : NsdManager.DiscoveryListener {
    override fun onServiceFound(service: NsdServiceInfo) {
      handler.post {
        waiting += service
        askNext()
      }
    }
    override fun onStartDiscoveryFailed(serviceType: String, errorCode: Int) {
      handler.post { finish() }
    }
    override fun onStopDiscoveryFailed(serviceType: String, errorCode: Int) = Unit
    override fun onDiscoveryStarted(serviceType: String) = Unit
    override fun onDiscoveryStopped(serviceType: String) = Unit
    override fun onServiceLost(service: NsdServiceInfo) = Unit
  }

  fun start(timeoutMs: Long) {
    handler.post {
      try {
        manager.discoverServices(type, NsdManager.PROTOCOL_DNS_SD, listener)
      } catch (_: RuntimeException) { // Such as too many at once.
        finish()
      }
    }
    handler.postDelayed({ finish() }, timeoutMs)
  }

  @Suppress("DEPRECATION") // What replaces it is only in Android 14 and later.
  private fun askNext() {
    if (asking || finished) {
      return
    }
    val service = waiting.removeFirstOrNull() ?: return
    asking = true
    val answer = object : NsdManager.ResolveListener {
      override fun onServiceResolved(resolved: NsdServiceInfo) = next(resolved)
      override fun onResolveFailed(info: NsdServiceInfo, errorCode: Int) = next(null)
      private fun next(resolved: NsdServiceInfo?) {
        handler.post {
          asking = false
          resolved?.let(::note)
          askNext()
        }
      }
    }
    try {
      manager.resolveService(service, answer)
    } catch (_: RuntimeException) {
      asking = false
    }
  }

  private fun note(service: NsdServiceInfo) {
    val address = addresses(service).firstOrNull { it is Inet4Address }?.hostAddress ?: return
    if (!finished && fields.add("$address:${service.port}")) {
      handler.postDelayed({ finish() }, OTHERS_WITHIN_MS)
    }
  }

  @Suppress("DEPRECATION")
  private fun addresses(service: NsdServiceInfo): List<InetAddress> =
    if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) service.hostAddresses else listOfNotNull(service.host)

  private fun finish() {
    if (!finished) {
      finished = true
      try {
        manager.stopServiceDiscovery(listener)
      } catch (_: IllegalArgumentException) {
        // It never began.
      }
      done(fields.toList())
    }
  }
}

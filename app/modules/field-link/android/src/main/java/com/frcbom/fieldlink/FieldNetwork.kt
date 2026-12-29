// The networks the phone is on, and the way to the field through them.

package com.frcbom.fieldlink

import android.content.Context
import android.net.ConnectivityManager
import android.net.LinkProperties
import android.net.Network
import android.net.NetworkCapabilities
import android.net.NetworkRequest
import java.net.Inet4Address

class FieldNetwork(context: Context) {
  private val manager = context.getSystemService(Context.CONNECTIVITY_SERVICE) as ConnectivityManager
  private val wifis = LinkedHashSet<Network>()
  private var usual: NetworkCapabilities? = null
  private var usualNetwork: Network? = null
  private var bound: Network? = null

  private val wifiWatch = object : ConnectivityManager.NetworkCallback() {
    override fun onAvailable(network: Network) = change { wifis += network }
    override fun onLost(network: Network) = change { wifis -= network }
  }
  private val usualWatch = object : ConnectivityManager.NetworkCallback() {
    override fun onCapabilitiesChanged(network: Network, capabilities: NetworkCapabilities) = change {
      usualNetwork = network
      usual = capabilities
    }
    override fun onLost(network: Network) = change {
      if (usualNetwork == network) {
        usualNetwork = null
        usual = null
      }
    }
  }

  fun watch() {
    // A field's Wi-Fi often has no internet, so that is not asked for.
    val wifi = NetworkRequest.Builder().addTransportType(NetworkCapabilities.TRANSPORT_WIFI)
      .removeCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET).build()
    manager.registerNetworkCallback(wifi, wifiWatch)
    manager.registerDefaultNetworkCallback(usualWatch)
  }

  fun unwatch() {
    listOf(wifiWatch, usualWatch).forEach { runCatching { manager.unregisterNetworkCallback(it) } }
    synchronized(this) { bind(null) }
  }

  // Android sends everything over the mobile network when the Wi-Fi has no internet, and the field is not there. A VPN is
  // left alone, as the field may be behind it.
  private fun change(what: () -> Unit) = synchronized(this) {
    what()
    val now = usual
    val isElsewhere = now == null || now.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR) &&
      !now.hasTransport(NetworkCapabilities.TRANSPORT_VPN)
    bind(if (isElsewhere) wifis.lastOrNull() else null)
  }

  private fun bind(network: Network?) {
    if (network != bound) {
      // It holds for all of the app: requests, the pages, and names such as galaxiafms.local.
      bound = if (manager.bindProcessToNetwork(network)) network else null
    }
  }

  @Suppress("DEPRECATION") // What replaces it only tells of changes.
  private fun networks(): List<Pair<NetworkCapabilities, LinkProperties?>> = manager.allNetworks.mapNotNull { network ->
    manager.getNetworkCapabilities(network)?.let { it to manager.getLinkProperties(network) }
  }

  // The phone's address on its Wi-Fi (or cable), or "" when it is on none. Only IPv4, which a field's network has.
  fun ownAddress(): String = networks()
    .filter { (can, _) -> !can.hasTransport(NetworkCapabilities.TRANSPORT_VPN) }
    .filter { (can, _) ->
      can.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) || can.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET)
    }
    .sortedByDescending { (can, _) -> can.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) }
    .firstNotNullOfOrNull { (_, link) ->
      link?.linkAddresses?.map { it.address }?.firstOrNull { it is Inet4Address }?.hostAddress
    } ?: ""

  fun hasVpn(): Boolean = networks().any { (can, _) -> can.hasTransport(NetworkCapabilities.TRANSPORT_VPN) }
}

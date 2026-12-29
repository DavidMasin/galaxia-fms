package com.frcbom.fieldlink

import expo.modules.kotlin.Promise
import expo.modules.kotlin.exception.Exceptions
import expo.modules.kotlin.modules.Module
import expo.modules.kotlin.modules.ModuleDefinition
import java.util.Base64
import java.util.concurrent.ConcurrentHashMap

class FieldLinkModule : Module() {
  private val context get() = appContext.reactContext?.applicationContext ?: throw Exceptions.ReactContextLost()
  private val network by lazy { FieldNetwork(context) }
  private val agent by lazy {
    "GalaxiaFMS/" + (context.packageManager.getPackageInfo(context.packageName, 0).versionName ?: "0")
  }

  // By certificate, so that connections are used again.
  private val links = ConcurrentHashMap<String, PinnedLink>()
  private val linkOfSocket = ConcurrentHashMap<Int, PinnedLink>()

  private fun link(certificate: String) = links.getOrPut(certificate) { PinnedLink(certificate, agent) }

  private fun Promise.fail(failure: Throwable) {
    reject((failure as? LinkException)?.error?.code ?: LinkError.NO_ANSWER.code, "The request failed", null)
  }

  override fun definition() = ModuleDefinition {
    Name("FieldLink")

    Events("socket")

    OnCreate { network.watch() }

    OnDestroy {
      network.unwatch()
      links.values.forEach { it.close() }
      links.clear()
      linkOfSocket.clear()
    }

    AsyncFunction("askCertificate") { host: String, timeoutMs: Double, promise: Promise ->
      askCertificate(host, timeoutMs.toLong()) { answer -> answer.fold(promise::resolve) { promise.fail(it) } }
    }

    // Android asks nobody whether an app may look, so it is never denied.
    AsyncFunction("look") { type: String, timeoutMs: Double, promise: Promise ->
      Nearby(context, type) { promise.resolve(mapOf("fields" to it, "denied" to false)) }.start(timeoutMs.toLong())
    }

    Function("ownAddress") { network.ownAddress() }

    Function("hasVpn") { network.hasVpn() }

    AsyncFunction("request") { host: String, certificate: String, method: String, path: String,
      headers: Map<String, String>, body: String?, timeoutMs: Double, promise: Promise ->
      val url = fieldAddress(host, path)
      if (url == null) {
        promise.fail(LinkException(LinkError.BAD_ADDRESS))
        return@AsyncFunction
      }
      link(certificate).request(url, method, headers, body, timeoutMs.toLong()) { result ->
        result.fold({ answer ->
          // A picture is no text, and goes over as base64.
          val text = if (answer.type.startsWith("image/")) {
            Base64.getEncoder().encodeToString(answer.body)
          } else {
            String(answer.body, Charsets.UTF_8)
          }
          promise.resolve(mapOf("status" to answer.status, "type" to answer.type, "text" to text))
        }) { promise.fail(it) }
      }
    }

    Function("openSocket") { id: Int, host: String, certificate: String, path: String, headers: Map<String, String> ->
      val url = fieldAddress(host, path)
      if (url == null) {
        sendEvent("socket", mapOf("id" to id, "event" to "close"))
        return@Function
      }
      val link = link(certificate)
      linkOfSocket[id] = link
      link.openSocket(id, url, headers) { event ->
        when (event) {
          is SocketEvent.Open -> sendEvent("socket", mapOf("id" to id, "event" to "open"))
          is SocketEvent.Message -> sendEvent("socket", mapOf("id" to id, "event" to "message", "text" to event.text))
          is SocketEvent.Close -> {
            linkOfSocket.remove(id)
            sendEvent("socket", mapOf("id" to id, "event" to "close"))
          }
        }
      }
    }

    Function("send") { id: Int, text: String -> linkOfSocket[id]?.send(id, text) ?: Unit }

    Function("closeSocket") { id: Int -> linkOfSocket.remove(id)?.closeSocket(id) ?: Unit }

    // The pages have FieldPage, which is told the certificate itself.
    AsyncFunction("trustInPages") { _: String, _: String -> }

    View(FieldPage::class) {
      Events("onFailed")

      Prop("host") { view: FieldPage, host: String -> view.host = host }
      Prop("certificate") { view: FieldPage, certificate: String -> view.certificate = certificate }
      Prop("path") { view: FieldPage, path: String -> view.path = path }

      OnViewDidUpdateProps { view: FieldPage -> view.show() }

      OnViewDestroys { view: FieldPage -> view.close() }
    }
  }
}

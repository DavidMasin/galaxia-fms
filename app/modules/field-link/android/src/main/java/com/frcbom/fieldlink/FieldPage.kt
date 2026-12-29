// A page of the field's FMS. The app's usual web view asks Android who vouches for a certificate and cannot be told of the
// field's, so on Android the pages have this one, which takes the field's own certificate at the field's own address.

package com.frcbom.fieldlink

import android.annotation.SuppressLint
import android.content.ActivityNotFoundException
import android.content.Context
import android.content.Intent
import android.graphics.Color
import android.net.Uri
import android.net.http.SslCertificate
import android.net.http.SslError
import android.os.Build
import android.webkit.CookieManager
import android.webkit.SslErrorHandler
import android.webkit.WebChromeClient
import android.webkit.WebResourceError
import android.webkit.WebResourceRequest
import android.webkit.WebSettings
import android.webkit.WebStorage
import android.webkit.WebView
import android.webkit.WebViewClient
import androidx.activity.ComponentActivity
import androidx.activity.OnBackPressedCallback
import expo.modules.kotlin.AppContext
import expo.modules.kotlin.viewevent.EventDispatcher
import expo.modules.kotlin.views.ExpoView
import java.io.ByteArrayInputStream
import java.security.cert.CertificateFactory
import java.security.cert.X509Certificate

@SuppressLint("ViewConstructor")
class FieldPage(context: Context, appContext: AppContext) : ExpoView(context, appContext) {
  val onFailed by EventDispatcher()

  var host = ""
  // The hash of the field's certificate, or "" for a field without accounts, which is shown over HTTP.
  var certificate = ""
  var path = ""
  private var shown = ""

  private val activity = appContext.currentActivity
  // A question that a page asks needs the activity to appear in.
  private val web = WebView(activity ?: context)
  private val back = object : OnBackPressedCallback(false) {
    override fun handleOnBackPressed() = web.goBack()
  }

  private val origin get() = "${if (certificate == "") "http" else "https"}://$host"

  init {
    setUp()
    addView(web, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT))
  }

  @SuppressLint("SetJavaScriptEnabled") // They are the field's own pages.
  private fun setUp() {
    web.setBackgroundColor(Color.TRANSPARENT)
    web.settings.apply {
      javaScriptEnabled = true
      domStorageEnabled = true
      cacheMode = WebSettings.LOAD_NO_CACHE
      allowFileAccess = false
      allowContentAccess = false
      mixedContentMode = WebSettings.MIXED_CONTENT_NEVER_ALLOW
      useWideViewPort = true
      loadWithOverviewMode = true
      builtInZoomControls = true
      displayZoomControls = false
    }
    web.webChromeClient = WebChromeClient()
    web.webViewClient = Client()
  }

  // Called when all of host, certificate and path are there.
  fun show() {
    val url = origin + path
    if (host == "" || !path.startsWith("/") || url == shown) {
      return
    }
    shown = url
    // Nothing of a page before is there, whoever was signed in to it.
    forget { web.loadUrl(url) }
  }

  // The page's sign-in and what it kept are not left on the phone.
  private fun forget(then: () -> Unit = {}) {
    WebStorage.getInstance().deleteAllData()
    CookieManager.getInstance().removeAllCookies { then() }
  }

  fun close() {
    back.remove()
    web.stopLoading()
    web.clearSslPreferences()
    web.clearHistory()
    web.clearCache(true)
    web.destroy()
    forget()
  }

  override fun onAttachedToWindow() {
    super.onAttachedToWindow()
    (activity as? ComponentActivity)?.onBackPressedDispatcher?.addCallback(back)
  }

  override fun onDetachedFromWindow() {
    back.remove()
    super.onDetachedFromWindow()
  }

  private fun isField(uri: Uri): Boolean {
    val own = Uri.parse(origin)
    return uri.scheme == own.scheme && uri.host.equals(own.host, ignoreCase = true) && portOf(uri) == portOf(own) &&
      uri.userInfo == null
  }

  private fun portOf(uri: Uri) = if (uri.port != -1) uri.port else if (uri.scheme == "https" || uri.scheme == "wss") 443 else 80

  private inner class Client : WebViewClient() {
    override fun onReceivedSslError(view: WebView, handler: SslErrorHandler, error: SslError) {
      val from = Uri.parse(error.url)
      // A live connection of the page comes as wss.
      val asPage = if (from.scheme == "wss") from.buildUpon().scheme("https").build() else from
      val hash = certificateOf(error.certificate)?.let(::certificateHash)
      if (certificate != "" && hash == certificate && isField(asPage)) {
        handler.proceed()
      } else {
        handler.cancel()
        if (view.url == null || view.url == error.url) {
          onFailed(mapOf())
        }
      }
    }

    // The app trusts no authority (plugins/with-android-field.js), so the question above comes for every certificate. This
    // is for the day that it does not.
    override fun onPageCommitVisible(view: WebView, url: String) {
      if (certificate != "" && isField(Uri.parse(url)) && view.certificate?.let(::certificateOf)?.let(::certificateHash) != certificate) {
        view.stopLoading()
        view.loadUrl("about:blank")
        onFailed(mapOf())
      }
    }

    override fun onReceivedError(view: WebView, request: WebResourceRequest, error: WebResourceError) {
      if (request.isForMainFrame) {
        onFailed(mapOf())
      }
    }

    override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest): Boolean {
      if (isField(request.url) || !request.isForMainFrame) {
        return false
      }
      if (request.url.scheme == "https") {
        try {
          context.startActivity(Intent(Intent.ACTION_VIEW, request.url).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
        } catch (_: ActivityNotFoundException) {
          // No browser on this phone.
        }
      }
      return true
    }

    override fun doUpdateVisitedHistory(view: WebView, url: String, isReload: Boolean) {
      back.isEnabled = view.canGoBack()
    }
  }

  private fun certificateOf(shown: SslCertificate): X509Certificate? {
    if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
      return shown.x509Certificate
    }
    // Older ones give it only this way.
    val bytes = SslCertificate.saveState(shown)?.getByteArray("x509-certificate") ?: return null
    return CertificateFactory.getInstance("X.509").generateCertificate(ByteArrayInputStream(bytes)) as? X509Certificate
  }
}

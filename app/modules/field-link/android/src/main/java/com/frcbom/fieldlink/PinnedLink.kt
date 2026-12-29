// HTTPS requests and websockets to one computer that proves itself with one certificate, whoever else vouches for it or
// not. Nothing here knows of Android or Expo, so that it is tried by itself (../test). ios/PinnedLink.swift is the same
// for iPhone, and what it says about idle connections holds here.

package com.frcbom.fieldlink

import java.io.IOException
import java.net.InetSocketAddress
import java.net.Proxy
import java.net.Socket
import java.security.MessageDigest
import java.security.SecureRandom
import java.security.cert.CertificateException
import java.security.cert.X509Certificate
import java.util.Base64
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.Executors
import java.util.concurrent.ScheduledExecutorService
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import javax.net.ssl.HostnameVerifier
import javax.net.ssl.SSLContext
import javax.net.ssl.SSLPeerUnverifiedException
import javax.net.ssl.SSLSocket
import javax.net.ssl.X509TrustManager
import okhttp3.Call
import okhttp3.Callback
import okhttp3.Connection
import okhttp3.ConnectionPool
import okhttp3.ConnectionSpec
import okhttp3.Dispatcher
import okhttp3.EventListener
import okhttp3.HttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import okhttp3.OkHttpClient
import okhttp3.Protocol
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response
import okhttp3.TlsVersion
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import okio.Buffer

enum class LinkError(val code: String) {
  // Something else than the expected certificate was shown. Nothing was sent there.
  OTHER_CERTIFICATE("ERR_OTHER_CERTIFICATE"),
  NO_ANSWER("ERR_NO_ANSWER"),
  BAD_ADDRESS("ERR_BAD_ADDRESS"),
}

class LinkException(val error: LinkError) : IOException(error.code)

class LinkAnswer(val status: Int, val type: String, val body: ByteArray)

// The SHA-256 of a certificate as the field's QR code has it: base64url without padding.
fun certificateHash(certificate: X509Certificate): String =
  Base64.getUrlEncoder().withoutPadding().encodeToString(
    MessageDigest.getInstance("SHA-256").digest(certificate.encoded)
  )

fun fieldAddress(host: String, path: String): HttpUrl? {
  if (!path.startsWith("/")) {
    return null
  }
  return "https://$host$path".toHttpUrlOrNull()?.takeIf { it.username.isEmpty() && it.password.isEmpty() }
}

private class OtherCertificate : CertificateException("Not the field's certificate")

// Takes one certificate and no other, whoever signed it. TLS itself has the computer prove that it holds the key to it.
private class OnlyThis(private val expected: String) : X509TrustManager {
  override fun checkServerTrusted(chain: Array<X509Certificate>, authType: String) {
    if (chain.isEmpty() || certificateHash(chain[0]) != expected) {
      throw OtherCertificate()
    }
  }

  override fun checkClientTrusted(chain: Array<X509Certificate>, authType: String) = throw OtherCertificate()

  override fun getAcceptedIssuers(): Array<X509Certificate> = emptyArray()
}

// Takes none, and only notes which one was shown.
private class OnlyLooking : X509TrustManager {
  @Volatile var shown: X509Certificate? = null

  override fun checkServerTrusted(chain: Array<X509Certificate>, authType: String) {
    shown = chain.firstOrNull()
    throw OtherCertificate()
  }

  override fun checkClientTrusted(chain: Array<X509Certificate>, authType: String) = throw OtherCertificate()

  override fun getAcceptedIssuers(): Array<X509Certificate> = emptyArray()
}

private fun contextWith(trust: X509TrustManager): SSLContext =
  SSLContext.getInstance("TLS").apply { init(null, arrayOf(trust), SecureRandom()) }

private val timer: ScheduledExecutorService = Executors.newScheduledThreadPool(1) { work ->
  Thread(work, "field-link timer").apply { isDaemon = true }
}
private val workers = Executors.newCachedThreadPool { work ->
  Thread(work, "field-link").apply { isDaemon = true }
}

private fun after(ms: Long, work: () -> Unit) {
  timer.schedule(work, ms, TimeUnit.MILLISECONDS)
}

// Asks a computer for its certificate, trusting nothing: the connection ends as soon as it has been shown.
fun askCertificate(host: String, timeoutMs: Long, done: (Result<String>) -> Unit) {
  val url = fieldAddress(host, "/")
  if (url == null) {
    done(Result.failure(LinkException(LinkError.BAD_ADDRESS)))
    return
  }
  val finished = AtomicBoolean()
  val finish = { result: Result<String> ->
    if (finished.compareAndSet(false, true)) {
      done(result)
    }
  }
  val noAnswer = Result.failure<String>(LinkException(LinkError.NO_ANSWER))
  val plain = Socket(Proxy.NO_PROXY)
  after(timeoutMs) {
    finish(noAnswer)
    workers.execute { closeQuietly(plain) }
  }
  workers.execute {
    val looking = OnlyLooking()
    try {
      plain.connect(InetSocketAddress(url.host, url.port), timeoutMs.toInt())
      val secure = contextWith(looking).socketFactory.createSocket(plain, url.host, url.port, true) as SSLSocket
      secure.startHandshake()
    } catch (_: IOException) {
      // Always, as no certificate is taken.
    } catch (_: SecurityException) {
      // Android may refuse the network.
    } finally {
      closeQuietly(plain)
    }
    finish(looking.shown?.let { Result.success(certificateHash(it)) } ?: noAnswer)
  }
}

private fun closeQuietly(socket: Socket) {
  try {
    socket.close()
  } catch (_: IOException) {
    // It is gone either way.
  }
}

sealed class SocketEvent {
  object Open : SocketEvent()
  class Message(val text: String) : SocketEvent()
  object Close : SocketEvent()
}

// Everything that goes to the computer with one certificate.
class PinnedLink(private val expected: String, private val agent: String) {
  companion object {
    // A connection that was idle for longer may have been dropped somewhere without a word.
    private const val LONGEST_IDLE_MS = 40_000L
    // After this long without an answer on a connection that was idle before, the other idle ones are given up too.
    // Shorter than the 2.3 seconds between two tries of a stop (app/src/lib/stop.ts).
    private const val SILENT_FOR_MS = 1_500L
    private const val SOCKET_OPENS_WITHIN_MS = 10_000L
    private const val LONGEST_BODY = 64L shl 20
  }

  private val pool = ConnectionPool(20, LONGEST_IDLE_MS, TimeUnit.MILLISECONDS)
  private val sockets = ConcurrentHashMap<Int, WebSocket>()

  private val client: OkHttpClient = run {
    val trust = OnlyThis(expected)
    OkHttpClient.Builder()
      .sslSocketFactory(contextWith(trust).socketFactory, trust)
      // The certificate says nothing about addresses, so the name does not matter. This looks at the certificate once
      // more, also when TLS took up an earlier connection and showed none.
      .hostnameVerifier(HostnameVerifier { _, session ->
        try {
          (session.peerCertificates.firstOrNull() as? X509Certificate)?.let(::certificateHash) == expected
        } catch (_: SSLPeerUnverifiedException) {
          false
        }
      })
      .connectionSpecs(listOf(
        ConnectionSpec.Builder(ConnectionSpec.MODERN_TLS).tlsVersions(TlsVersion.TLS_1_3, TlsVersion.TLS_1_2).build()
      ))
      .protocols(listOf(Protocol.HTTP_1_1))
      .proxy(Proxy.NO_PROXY)
      .followRedirects(false)
      .followSslRedirects(false)
      // OkHttp would send a command a second time when a connection breaks. request() says what goes out again.
      .retryOnConnectionFailure(false)
      .connectionPool(pool)
      // Nothing waits in a line behind something slow, a stop least of all.
      .dispatcher(Dispatcher().apply { maxRequests = 64; maxRequestsPerHost = 64 })
      // Each call has a time of its own for all of it.
      .connectTimeout(0, TimeUnit.MILLISECONDS)
      .readTimeout(0, TimeUnit.MILLISECONDS)
      .writeTimeout(0, TimeUnit.MILLISECONDS)
      .build()
  }

  fun close() {
    sockets.keys.toList().forEach { closeSocket(it) }
    client.dispatcher.cancelAll()
    pool.evictAll()
  }

  // done is called once, on a thread of its own.
  fun request(
    url: HttpUrl, method: String, headers: Map<String, String>, body: String?, timeoutMs: Long,
    done: (Result<LinkAnswer>) -> Unit,
  ) {
    val message = try {
      build(url, headers).method(method, if (body == null && method == "GET") null else (body ?: "").toRequestBody()).build()
    } catch (_: IllegalArgumentException) { // Something in it could pass for more than it is.
      done(Result.failure(LinkException(LinkError.BAD_ADDRESS)))
      return
    }
    attempt(message, System.nanoTime() + timeoutMs * 1_000_000, done)
  }

  private fun build(url: HttpUrl, headers: Map<String, String>): Request.Builder {
    // Not packed, so that the length of an answer says whether all of it came.
    val builder = Request.Builder().url(url).header("User-Agent", agent).header("Accept-Encoding", "identity")
    headers.forEach { (name, value) -> builder.header(name, value) }
    return builder
  }

  // What became of one try, as far as it matters for the next.
  private class Course : EventListener() {
    @Volatile var isNew = false
    @Volatile var heard = false

    override fun connectStart(call: Call, inetSocketAddress: InetSocketAddress, proxy: Proxy) {
      isNew = true
    }

    override fun responseHeadersEnd(call: Call, response: Response) {
      heard = true
    }

    @Volatile var hasConnection = false

    override fun connectionAcquired(call: Call, connection: Connection) {
      hasConnection = true
    }

    val wasIdle get() = hasConnection && !isNew
  }

  private fun attempt(message: Request, deadline: Long, done: (Result<LinkAnswer>) -> Unit) {
    val leftMs = (deadline - System.nanoTime()) / 1_000_000
    if (leftMs <= 0) {
      done(Result.failure(LinkException(LinkError.NO_ANSWER)))
      return
    }
    val course = Course()
    val finished = AtomicBoolean()
    val call = client.newBuilder().callTimeout(leftMs, TimeUnit.MILLISECONDS).eventListener(course).build().newCall(message)
    call.enqueue(object : Callback {
      override fun onResponse(call: Call, response: Response) {
        val answer = try {
          Result.success(response.use(::read))
        } catch (_: IOException) {
          Result.failure(LinkException(LinkError.NO_ANSWER))
        }
        finished.set(true)
        done(answer)
      }

      override fun onFailure(call: Call, e: IOException) {
        finished.set(true)
        if (course.wasIdle && !course.heard && message.method == "GET") {
          // The computer closed the idle connection as the request went out. Only what changes nothing is sent again.
          attempt(message, deadline, done)
        } else {
          done(Result.failure(LinkException(if (isOther(e)) LinkError.OTHER_CERTIFICATE else LinkError.NO_ANSWER)))
        }
      }
    })
    after(SILENT_FOR_MS) {
      // When the phone changes to another access point all connections die at once and still look alive, and each try of a
      // stop would take the next dead one.
      if (!finished.get() && !course.heard && course.wasIdle) {
        workers.execute { pool.evictAll() }
      }
    }
  }

  private fun read(response: Response): LinkAnswer {
    val body = response.body!!
    val length = body.contentLength()
    val saysItsEnd = length >= 0 || response.header("Transfer-Encoding").equals("chunked", ignoreCase = true) ||
      response.code == 204 || response.code == 304 || response.protocol == Protocol.HTTP_1_0
    // Its end could not be told from a connection that was cut. The FMS always says how long an answer is.
    if (!saysItsEnd || length > LONGEST_BODY) {
      throw LinkException(LinkError.NO_ANSWER)
    }
    val whole = Buffer()
    while (body.source().read(whole, 64L shl 10) != -1L) {
      if (whole.size > LONGEST_BODY) {
        throw LinkException(LinkError.NO_ANSWER)
      }
    }
    return LinkAnswer(response.code, response.header("Content-Type") ?: "", whole.readByteArray())
  }

  private fun isOther(failure: Throwable): Boolean =
    generateSequence(failure) { it.cause }.take(10).any { it is OtherCertificate || it is SSLPeerUnverifiedException }

  fun openSocket(id: Int, url: HttpUrl, headers: Map<String, String>, on: (SocketEvent) -> Unit) {
    val message = try {
      build(url, headers).build()
    } catch (_: IllegalArgumentException) {
      on(SocketEvent.Close)
      return
    }
    val opening = client.newBuilder().callTimeout(SOCKET_OPENS_WITHIN_MS, TimeUnit.MILLISECONDS).build()
    // The listener may run before newWebSocket has returned, so it waits for the socket to be noted.
    synchronized(sockets) {
      sockets[id] = opening.newWebSocket(message, object : WebSocketListener() {
        private fun isMine(socket: WebSocket) = synchronized(sockets) { sockets[id] === socket }

        override fun onOpen(webSocket: WebSocket, response: Response) {
          if (isMine(webSocket)) {
            on(SocketEvent.Open)
          }
        }

        override fun onMessage(webSocket: WebSocket, text: String) {
          if (isMine(webSocket)) {
            on(SocketEvent.Message(text))
          }
        }

        override fun onClosing(webSocket: WebSocket, code: Int, reason: String) {
          webSocket.close(1000, null)
          ended(webSocket)
        }

        override fun onFailure(webSocket: WebSocket, t: Throwable, response: Response?) = ended(webSocket)

        private fun ended(socket: WebSocket) {
          if (synchronized(sockets) { sockets.remove(id, socket) }) {
            on(SocketEvent.Close)
          }
        }
      })
    }
  }

  fun send(id: Int, text: String) {
    sockets[id]?.send(text)
  }

  // Closes a websocket at the app's wish, which hears no more of it.
  fun closeSocket(id: Int) {
    val socket = synchronized(sockets) { sockets.remove(id) } ?: return
    socket.close(1000, null)
    // On a dead connection nobody answers the goodbye.
    after(1_000) { workers.execute { socket.cancel() } }
  }
}

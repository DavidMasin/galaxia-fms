// Tries PinnedLink.kt on a computer, against servers with certificates of their own, as ../../../../../test does for iPhone.

package com.frcbom.fieldlink

import java.io.InputStream
import java.net.InetAddress
import java.net.ServerSocket
import java.net.Socket
import java.util.Collections
import java.util.concurrent.CompletableFuture
import java.util.concurrent.LinkedBlockingQueue
import java.util.concurrent.TimeUnit
import kotlin.concurrent.thread
import okhttp3.tls.HandshakeCertificates
import okhttp3.tls.HeldCertificate
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

// A computer that takes connections and has each request answered by answer(number of the connection, request). Null: it
// says nothing. "": it closes.
private class Computer(certificate: HeldCertificate?, val answer: (Int, String) -> String?) {
  private val server: ServerSocket = if (certificate == null) {
    ServerSocket(0, 50, InetAddress.getByName("127.0.0.1"))
  } else {
    HandshakeCertificates.Builder().heldCertificate(certificate).build().sslContext().serverSocketFactory
      .createServerSocket(0, 50, InetAddress.getByName("127.0.0.1"))
  }
  val host = "127.0.0.1:${server.localPort}"
  // All that was heard of requests, by anybody.
  val heard: MutableList<String> = Collections.synchronizedList(mutableListOf())
  private val open = Collections.synchronizedList(mutableListOf<Socket>())

  init {
    thread(isDaemon = true) {
      var number = 0
      while (true) {
        val socket = try { server.accept() } catch (_: Exception) { return@thread }
        open += socket
        val mine = ++number
        thread(isDaemon = true) { runCatching { serve(socket, mine) }; runCatching { socket.close() } }
      }
    }
  }

  private fun serve(socket: Socket, number: Int) {
    val input = socket.getInputStream()
    while (true) {
      val request = readRequest(input) ?: return
      heard += request
      val text = answer(number, request) ?: continue
      if (text == "") {
        return
      }
      socket.getOutputStream().apply { write(text.toByteArray()); flush() }
    }
  }

  private fun readRequest(input: InputStream): String? {
    val head = StringBuilder()
    while (!head.endsWith("\r\n\r\n")) {
      val next = input.read()
      if (next == -1) {
        return null
      }
      head.append(next.toChar())
    }
    val length = Regex("content-length: (\\d+)", RegexOption.IGNORE_CASE).find(head)?.groupValues?.get(1)?.toInt() ?: 0
    return head.toString() + String(input.readNBytes(length), Charsets.UTF_8)
  }

  fun stop() {
    server.close()
    synchronized(open) { open.forEach { runCatching { it.close() } } }
  }
}

private fun ok(text: String, type: String = "text/plain") =
  "HTTP/1.1 200 OK\r\nContent-Type: $type\r\nContent-Length: ${text.toByteArray().size}\r\n\r\n$text"

class PinnedLinkTest {
  // As the FMS makes it: signed by itself, with a name that is no address.
  private val fields = HeldCertificate.Builder().commonName("Galaxia field").build()
  private val others = HeldCertificate.Builder().commonName("Galaxia field").build()
  private val hash = certificateHash(fields.certificate)
  private val link = PinnedLink(hash, "GalaxiaFMS/test")
  private val computers = mutableListOf<Computer>()

  private fun computer(certificate: HeldCertificate? = fields, answer: (Int, String) -> String?) =
    Computer(certificate, answer).also { computers += it }

  @After fun stop() {
    link.close()
    computers.forEach { it.stop() }
  }

  private fun later(
    host: String, method: String = "GET", path: String = "/", headers: Map<String, String> = emptyMap(),
    body: String? = null, timeoutMs: Long = 4000, by: PinnedLink = link,
  ): CompletableFuture<Result<LinkAnswer>> {
    val done = CompletableFuture<Result<LinkAnswer>>()
    by.request(fieldAddress(host, path)!!, method, headers, body, timeoutMs) { done.complete(it) }
    return done
  }

  private fun textOf(result: Result<LinkAnswer>) =
    result.fold({ String(it.body, Charsets.UTF_8) }, { (it as LinkException).error.code })

  private fun ask(
    host: String, method: String = "GET", path: String = "/", headers: Map<String, String> = emptyMap(),
    body: String? = null, timeoutMs: Long = 4000, by: PinnedLink = link,
  ) = textOf(later(host, method, path, headers, body, timeoutMs, by).get(10, TimeUnit.SECONDS))

  private fun certificateOf(host: String, timeoutMs: Long = 4000): String {
    val done = CompletableFuture<Result<String>>()
    askCertificate(host, timeoutMs) { done.complete(it) }
    return done.get(10, TimeUnit.SECONDS).fold({ it }, { (it as LinkException).error.code })
  }

  private fun ms(work: () -> Unit): Long {
    val start = System.nanoTime()
    work()
    return (System.nanoTime() - start) / 1_000_000
  }

  @Test fun aComputerShowsItsCertificate() {
    val field = computer { _, _ -> ok("a") }
    repeat(20) { assertEquals(hash, certificateOf(field.host)) }
    assertEquals(43, hash.length)
    assertTrue("nothing was sent", field.heard.isEmpty())
  }

  @Test fun whatShowsNoCertificateHasNone() {
    val plain = computer(null) { _, _ -> ok("a") }
    val silent = ServerSocket(0, 5, InetAddress.getByName("127.0.0.1"))
    assertTrue(ms { assertEquals("ERR_NO_ANSWER", certificateOf(plain.host, 1000)) } < 2000)
    assertTrue(ms { assertEquals("ERR_NO_ANSWER", certificateOf("127.0.0.1:${silent.localPort}", 500)) } < 2000)
    assertEquals("ERR_NO_ANSWER", certificateOf("127.0.0.1:9"))
    assertEquals("ERR_BAD_ADDRESS", certificateOf("not an address"))
    silent.close()
  }

  @Test fun anotherCertificateGetsNoTokenAndNoPassword() {
    val stranger = computer(others) { _, _ -> ok("welcome") }
    // Having been asked for its certificate must not make it be taken.
    assertEquals(certificateHash(others.certificate), certificateOf(stranger.host))
    val token = mapOf("Authorization" to "Bearer secret")
    repeat(3) {
      assertEquals("ERR_OTHER_CERTIFICATE", ask(stranger.host, headers = token))
      assertEquals("ERR_OTHER_CERTIFICATE", ask(stranger.host, "POST", "/api/v1/auth/login", body = "{\"password\":\"p\"}"))
    }
    val events = LinkedBlockingQueue<SocketEvent>()
    link.openSocket(1, fieldAddress(stranger.host, "/live")!!, token) { events += it }
    assertTrue(events.poll(5, TimeUnit.SECONDS) is SocketEvent.Close)
    assertNull(events.poll(200, TimeUnit.MILLISECONDS))
    assertTrue("it heard ${stranger.heard}", stranger.heard.isEmpty())
  }

  @Test fun theFieldsAddressTakenByAnotherGetsNothing() {
    // The field answers, goes away, and somebody else has its address, all with the same link.
    val field = computer { _, _ -> ok("field") }
    assertEquals("field", ask(field.host))
    field.stop()
    val port = field.host.substringAfter(':').toInt()
    val heard = Collections.synchronizedList(mutableListOf<Int>())
    val server = HandshakeCertificates.Builder().heldCertificate(others).build().sslContext().serverSocketFactory
      .createServerSocket(port, 50, InetAddress.getByName("127.0.0.1"))
    thread(isDaemon = true) {
      while (true) {
        val socket = try { server.accept() } catch (_: Exception) { return@thread }
        thread(isDaemon = true) { runCatching { heard += socket.getInputStream().read() } }
      }
    }
    assertEquals("ERR_OTHER_CERTIFICATE", ask("127.0.0.1:$port", headers = mapOf("Authorization" to "Bearer secret")))
    Thread.sleep(200)
    assertTrue(heard.none { it >= 0 })
    server.close()
  }

  @Test fun aCertificateThatOthersVouchForIsNoneOfTheFields() {
    // Signed by an authority, for the right address: still not the field's.
    val authority = HeldCertificate.Builder().certificateAuthority(0).build()
    val signed = HeldCertificate.Builder().signedBy(authority).addSubjectAlternativeName("127.0.0.1").build()
    val stranger = computer(signed) { _, _ -> ok("welcome") }
    assertEquals("ERR_OTHER_CERTIFICATE", ask(stranger.host))
    assertTrue(stranger.heard.isEmpty())
  }

  @Test fun aRequestArrivesAsItWasMeant() {
    val field = computer { _, _ -> ok("{\"ä\":1}", "application/json") }
    val headers = mapOf("Content-Type" to "application/json", "Authorization" to "Bearer t")
    assertEquals("{\"ä\":1}", ask(field.host, "POST", "/a%20b?c=d%2Fe", headers, "{\"password\":\"ü\"}"))
    val request = field.heard.single()
    assertTrue(request, request.startsWith("POST /a%20b?c=d%2Fe HTTP/1.1\r\n"))
    assertTrue(request, "Authorization: Bearer t\r\n" in request && "Content-Type: application/json\r\n" in request)
    assertTrue(request, request.endsWith("{\"password\":\"ü\"}"))
    assertEquals("ERR_BAD_ADDRESS", ask(field.host, headers = mapOf("A" to "b\r\nC: d")))
    assertNull(fieldAddress("somebody@${field.host}", "/"))
    assertNull(fieldAddress(field.host, "path"))
  }

  @Test fun theAppIsNotSentElsewhere() {
    val elsewhere = computer { _, _ -> ok("elsewhere") }
    val field = computer { _, _ -> "HTTP/1.1 302 Found\r\nLocation: https://${elsewhere.host}/\r\nContent-Length: 0\r\n\r\n" }
    assertEquals(302, later(field.host).get(5, TimeUnit.SECONDS).getOrThrow().status)
    assertTrue(elsewhere.heard.isEmpty())
  }

  @Test fun anAnswerThatWasCutIsNone() {
    for (half in listOf(
      "HTTP/1.1 200 OK\r\nContent-Length: 10\r\n\r\nhalf", "HTTP/1.1 200 OK\r\n\r\nno length",
      "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n5\r\nhello\r\n",
    )) {
      val field = computer { _, _ -> half }
      val answer = later(field.host, timeoutMs = 700)
      Thread.sleep(200)
      field.stop()
      assertEquals(half, "ERR_NO_ANSWER", textOf(answer.get(5, TimeUnit.SECONDS)))
    }
    val chunks = computer { _, _ -> "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n5\r\nhello\r\n0\r\n\r\n" }
    assertEquals("hello", ask(chunks.host))
  }

  @Test fun onlyAQuestionGoesOutAgain() {
    // Drops each connection at its second request.
    val seen = Collections.synchronizedMap(mutableMapOf<Int, Int>())
    val field = computer { number, _ -> if (seen.merge(number, 1, Int::plus) == 1) ok("$number") else "" }
    assertEquals("1", ask(field.host))
    assertEquals("2", ask(field.host))
    assertEquals("ERR_NO_ANSWER", ask(field.host, "POST", body = "{}"))
    assertEquals("a command arrives once", 1, field.heard.count { it.startsWith("POST") })
    assertEquals("3", ask(field.host))
  }

  @Test fun aSecondTryTakesNoOtherDeadConnection() {
    val seen = Collections.synchronizedMap(mutableMapOf<Int, Int>())
    val field = computer { number, _ ->
      if (seen.merge(number, 1, Int::plus) == 1) { Thread.sleep(200); ok("$number") } else null
    }
    val first = List(3) { later(field.host) }.map { textOf(it.get(5, TimeUnit.SECONDS)) }
    assertEquals(setOf("1", "2", "3"), first.toSet())
    val stop = later(field.host, "POST", body = "{}", timeoutMs = 3000)
    Thread.sleep(2300)
    assertEquals("4", ask(field.host, "POST", body = "{}", timeoutMs = 3000))
    assertEquals("ERR_NO_ANSWER", textOf(stop.get(5, TimeUnit.SECONDS)))
  }

  @Test fun aStopDoesNotWaitBehindWhatIsSlow() {
    val field = computer { _, request -> if (request.startsWith("GET")) null else ok("stopped") }
    val slow = List(30) { later(field.host, timeoutMs = 3000) }
    assertTrue(ms { assertEquals("stopped", ask(field.host, "POST", "/api/v1/stop", body = "{}")) } < 1500)
    slow.forEach { assertEquals("ERR_NO_ANSWER", textOf(it.get(10, TimeUnit.SECONDS))) }
  }

  @Test fun aRequestEndsWhenItsTimeIsUp() {
    val silent = computer { _, _ -> null }
    assertTrue(ms { assertEquals("ERR_NO_ANSWER", ask(silent.host, timeoutMs = 700)) } in 600..2000)
  }
}

// HTTPS requests and websockets to one computer that proves itself with one certificate, whoever else vouches for it or
// not. Nothing here knows of Expo, so that it can be tried on a Mac by itself (test/).
//
// All of it is made of Network.framework's connections and not of URLSession, which is why the HTTP is written out here.
// URLSession asks iOS's certificate service about each server, whatever its delegate says, and while that service brings
// its lists up to date every new connection stood still: for minutes on simulators that were just made, stops included.

import CryptoKit
import Foundation
import Network
import Security

enum LinkError: String, Error {
  // Something else than the expected certificate was shown. Nothing was sent there.
  case otherCertificate = "ERR_OTHER_CERTIFICATE"
  case noAnswer = "ERR_NO_ANSWER"
  case badAddress = "ERR_BAD_ADDRESS"
}

// The SHA-256 of a certificate as the field's QR code has it: base64url without padding.
func certificateHash(_ certificate: SecCertificate) -> String {
  Data(SHA256.hash(data: SecCertificateCopyData(certificate) as Data)).base64EncodedString()
    .replacingOccurrences(of: "+", with: "-").replacingOccurrences(of: "/", with: "_")
    .replacingOccurrences(of: "=", with: "")
}

// The certificate the computer itself showed. The newer SecTrustCopyCertificateChain first has iOS judge the certificate,
// which nobody needs here and which can take many seconds on a phone that was just started. Asking for the first one does
// not (SecTrust.c in Apple's published Security sources).
private func ownCertificate(of trust: SecTrust) -> SecCertificate? {
  SecTrustGetCertificateAtIndex(trust, 0)
}

func fieldAddress(_ scheme: String, _ host: String, _ path: String) -> URL? {
  guard path.hasPrefix("/"), let url = URL(string: "\(scheme)://\(host)\(path)"), url.host != nil, url.user == nil else {
    return nil
  }
  return url
}

private func portOf(_ url: URL) -> NWEndpoint.Port? {
  UInt16(exactly: url.port ?? 443).flatMap(NWEndpoint.Port.init(rawValue:))
}

// The way to a computer. judge gets the certificate it shows, and says whether the connection may go on.
// Until judge has said so nothing is sent, so nil, for no answer at all, is as good as a no.
private func parameters(_ queue: DispatchQueue, judge: @escaping (SecCertificate?) -> Bool?) -> NWParameters {
  let tls = NWProtocolTLS.Options()
  let options = tls.securityProtocolOptions
  sec_protocol_options_set_min_tls_protocol_version(options, .TLSv12)
  sec_protocol_options_add_tls_application_protocol(options, "http/1.1")
  // A connection that takes an earlier one up again shows no certificate, and would not be judged.
  sec_protocol_options_set_tls_resumption_enabled(options, false)
  sec_protocol_options_set_verify_block(options, { _, trust, complete in
    if let right = judge(ownCertificate(of: sec_trust_copy_ref(trust).takeRetainedValue())) {
      complete(right)
    }
  }, queue)
  let tcp = NWProtocolTCP.Options()
  tcp.noDelay = true
  let parameters = NWParameters(tls: tls, tcp: tcp)
  parameters.preferNoProxies = true
  return parameters
}

// Asks a computer for its certificate, trusting nothing: the connection is dropped as soon as it has been shown.
func askCertificate(host: String, timeout: TimeInterval, done: @escaping (Result<String, LinkError>) -> Void) {
  guard let url = fieldAddress("https", host, "/"), let name = url.host, let port = portOf(url) else {
    done(.failure(.badAddress))
    return
  }
  let queue = DispatchQueue(label: "galaxia.certificate")
  var connection: NWConnection?
  var finished = false
  let finish = { (result: Result<String, LinkError>) in
    if !finished {
      finished = true
      connection?.cancel()
      connection = nil
      done(result)
    }
  }
  let asking = NWConnection(host: NWEndpoint.Host(name), port: port, using: parameters(queue) { shown in
    // Dropped without a no: on a phone that was just started, iOS once took 6 seconds to deal with one, and the
    // connection to the field that comes next waited for it.
    finish(shown.map { .success(certificateHash($0)) } ?? .failure(.noAnswer))
    return nil
  })
  connection = asking
  asking.stateUpdateHandler = { state in
    // "Waiting" is not an end: iOS may still be asking the person whether the app may use the local network. But a
    // refused connection or a computer that speaks no TLS will not get better.
    switch state {
    case .failed, .cancelled:
      finish(.failure(.noAnswer))
    case .waiting(.posix(.ECONNREFUSED)), .waiting(.tls):
      finish(.failure(.noAnswer))
    default:
      break
    }
  }
  queue.asyncAfter(deadline: .now() + timeout) { finish(.failure(.noAnswer)) }
  asking.start(queue: queue)
}

enum SocketEvent {
  case open
  case message(String)
  case close
}

// One connection for requests, one after another. Everything happens on the link's queue.
private final class Wire {
  let connection: NWConnection
  // Set by whoever uses it now. onEnd is called once.
  var onReady: () -> Void = {}
  var onData: (Data) -> Void = { _ in }
  var onEnd: (LinkError) -> Void = { _ in }
  var refused = false
  var answers = 0
  var idleSince = DispatchTime.now()
  private(set) var ended = false

  init(_ connection: NWConnection) {
    self.connection = connection
  }

  func start(_ queue: DispatchQueue) {
    connection.stateUpdateHandler = { [weak self] state in
      guard let self else {
        return
      }
      switch state {
      case .ready:
        self.listen()
        self.onReady()
      case .waiting, .failed, .cancelled:
        // Waiting is for a network that is not there. Whoever asked tries again, and is not to wait without knowing.
        self.end()
      default:
        break
      }
    }
    connection.start(queue: queue)
  }

  func send(_ data: Data) {
    connection.send(content: data, completion: .contentProcessed { [weak self] error in
      if error != nil {
        self?.end()
      }
    })
  }

  func end() {
    if !ended {
      ended = true
      connection.stateUpdateHandler = nil
      connection.cancel()
      let tell = onEnd
      // They hold on to what holds on to this.
      onReady = {}
      onData = { _ in }
      onEnd = { _ in }
      tell(refused ? .otherCertificate : .noAnswer)
    }
  }

  private func listen() {
    connection.receive(minimumIncompleteLength: 1, maximumLength: 64 << 10) { [weak self] data, _, isComplete, error in
      guard let self, !self.ended else {
        return
      }
      if let data, !data.isEmpty {
        self.onData(data)
      }
      if isComplete || error != nil {
        self.end()
      } else if !self.ended {
        self.listen()
      }
    }
  }
}

// Everything that goes to the computer with one certificate.
final class PinnedLink {
  // The certificate itself, once it has been shown.
  private(set) var certificate: SecCertificate?

  private let expected: String
  private let queue: DispatchQueue
  private var sockets: [Int: (NWConnection, (SocketEvent) -> Void)] = [:]
  // All connections for requests, and those that wait for the next one, by address.
  private var wires: [ObjectIdentifier: Wire] = [:]
  private var idle: [String: [Wire]] = [:]

  // A connection that was idle for longer may have been dropped somewhere without a word. The app sends something every 15
  // seconds.
  private static let longestIdle = 40.0
  // After this long without an answer on a connection that was idle before, the other idle ones are given up too. When the
  // phone changes to another access point they all die at once and still look alive, and each try of a stop would take the
  // next dead one. Shorter than the 2.3 seconds between two tries (app/src/lib/stop.ts).
  private static let silentFor = 1.5
  private static let socketOpensWithin = 10.0
  private static let agent = "GalaxiaFMS/"
    + (Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? "0")

  // Everything is called and answered on the queue.
  init(certificateHash: String, queue: DispatchQueue) {
    expected = certificateHash
    self.queue = queue
  }

  func close() {
    wires.values.forEach { $0.end() }
    sockets.keys.forEach { closeSocket(id: $0) }
  }

  private func judge(_ shown: SecCertificate?) -> Bool {
    guard let shown, certificateHash(shown) == expected else {
      return false
    }
    certificate = shown
    return true
  }

  func request(
    url: URL, method: String, headers: [String: String], body: String?, timeout: TimeInterval,
    done: @escaping (Result<LinkAnswer, LinkError>) -> Void
  ) {
    guard let message = Self.message(url: url, method: method, headers: headers, body: body), let name = url.host,
      let port = portOf(url) else {
      done(.failure(.badAddress))
      return
    }
    let address = "\(name) \(port)"
    var finished = false
    var current: Wire?
    let finish = { (result: Result<LinkAnswer, LinkError>) in
      if !finished {
        finished = true
        done(result)
      }
    }
    func attempt() {
      let wire = takeIdle(address) ?? makeWire(NWEndpoint.Host(name), port)
      let isNew = wire.answers == 0
      var reader = AnswerReader()
      var heard = false
      current = wire
      wire.onData = { [weak self, unowned wire] data in
        heard = true
        do {
          if let answer = try reader.add(data) {
            wire.answers += 1
            self?.giveBack(wire, address, staysOpen: reader.staysOpen)
            finish(.success(answer))
          }
        } catch {
          wire.end()
        }
      }
      wire.onEnd = { error in
        if finished {
          return
        }
        if let answer = reader.atEnd() {
          finish(.success(answer))
        } else if !isNew && !heard && method == "GET" {
          // The computer closed the idle connection as the request went out. Only what changes nothing is sent again.
          attempt()
        } else {
          finish(.failure(error))
        }
      }
      if isNew {
        wire.onReady = { [unowned wire] in wire.send(message) }
        wire.start(queue)
      } else {
        wire.send(message)
        queue.asyncAfter(deadline: .now() + Self.silentFor) { [weak self] in
          if !finished && !heard {
            self?.idle.removeValue(forKey: address)?.forEach { $0.end() }
          }
        }
      }
    }
    attempt()
    queue.asyncAfter(deadline: .now() + timeout) {
      if !finished {
        finish(.failure(.noAnswer))
        current?.end()
      }
    }
  }

  // A request as it goes over the wire, or nil if something in it could pass for more than it is.
  private static func message(url: URL, method: String, headers: [String: String], body: String?) -> Data? {
    let parts = URLComponents(url: url, resolvingAgainstBaseURL: false)
    guard let parts, let name = parts.percentEncodedHost else {
      return nil
    }
    let target = (parts.percentEncodedPath.isEmpty ? "/" : parts.percentEncodedPath)
      + (parts.percentEncodedQuery.map { "?" + $0 } ?? "")
    var lines = [
      "\(method) \(target) HTTP/1.1", "Host: \(name)\(parts.port.map { ":\($0)" } ?? "")", "User-Agent: \(agent)",
    ]
    lines += headers.map { "\($0): \($1)" }
    let content = Data((body ?? "").utf8)
    if body != nil || method != "GET" {
      lines.append("Content-Length: \(content.count)")
    }
    guard !lines.contains(where: { $0.unicodeScalars.contains { $0.value < 32 || $0.value == 127 } }) else {
      return nil
    }
    return Data((lines.joined(separator: "\r\n") + "\r\n\r\n").utf8) + content
  }

  private func makeWire(_ host: NWEndpoint.Host, _ port: NWEndpoint.Port) -> Wire {
    wires = wires.filter { !$0.value.ended }
    weak var made: Wire?
    let connection = NWConnection(host: host, port: port, using: parameters(queue) { [weak self] shown in
      let right = self?.judge(shown) ?? false
      made?.refused = !right // The connection ends by itself then.
      return right
    })
    let wire = Wire(connection)
    made = wire
    wires[ObjectIdentifier(wire)] = wire
    return wire
  }

  private func takeIdle(_ address: String) -> Wire? {
    while let wire = idle[address]?.popLast() {
      if !wire.ended && DispatchTime.now() < wire.idleSince + Self.longestIdle {
        return wire
      }
      wire.end()
    }
    return nil
  }

  private func giveBack(_ wire: Wire, _ address: String, staysOpen: Bool) {
    wire.onEnd = { _ in }
    // Nobody asked for anything now, so nothing may come.
    wire.onData = { [unowned wire] _ in wire.end() }
    if staysOpen {
      wire.idleSince = .now()
      idle[address, default: []].append(wire)
    } else {
      wire.end()
    }
    wires = wires.filter { !$0.value.ended }
  }

  func openSocket(id: Int, url: URL, headers: [String: String], on: @escaping (SocketEvent) -> Void) {
    let way = parameters(queue) { [weak self] shown in self?.judge(shown) ?? false }
    let options = NWProtocolWebSocket.Options()
    options.autoReplyPing = true
    options.maximumMessageSize = 16 << 20
    options.setAdditionalHeaders(headers.map { (name: $0, value: $1) } + [(name: "User-Agent", value: Self.agent)])
    way.defaultProtocolStack.applicationProtocols.insert(options, at: 0)
    let connection = NWConnection(to: .url(url), using: way)
    sockets[id] = (connection, on)
    var isOpen = false
    connection.stateUpdateHandler = { [weak self] state in
      switch state {
      case .ready:
        isOpen = true
        on(.open)
        self?.listen(id, connection)
      case .waiting, .failed, .cancelled:
        self?.ended(id)
      default:
        break
      }
    }
    queue.asyncAfter(deadline: .now() + Self.socketOpensWithin) { [weak self] in
      if !isOpen {
        self?.ended(id)
      }
    }
    connection.start(queue: queue)
  }

  func send(id: Int, text: String) {
    let context = NWConnection.ContentContext(identifier: "text", metadata: [NWProtocolWebSocket.Metadata(opcode: .text)])
    sockets[id]?.0.send(
      content: Data(text.utf8), contentContext: context, isComplete: true,
      completion: .contentProcessed { [weak self] error in
        if error != nil {
          self?.ended(id)
        }
      })
  }

  // Closes a websocket at the app's wish, which hears no more of it.
  func closeSocket(id: Int) {
    if let (connection, _) = sockets.removeValue(forKey: id) {
      connection.stateUpdateHandler = nil
      let goodbye = NWProtocolWebSocket.Metadata(opcode: .close)
      goodbye.closeCode = .protocolCode(.normalClosure)
      connection.send(
        content: nil, contentContext: NWConnection.ContentContext(identifier: "close", metadata: [goodbye]),
        isComplete: true, completion: .contentProcessed { _ in connection.cancel() })
      // On a dead connection that is never processed.
      queue.asyncAfter(deadline: .now() + 1) { connection.cancel() }
    }
  }

  private func listen(_ id: Int, _ connection: NWConnection) {
    connection.receiveMessage { [weak self] data, context, _, error in
      guard let self, let (_, on) = self.sockets[id] else {
        return
      }
      let message = context?.protocolMetadata(definition: NWProtocolWebSocket.definition) as? NWProtocolWebSocket.Metadata
      guard error == nil, let message, message.opcode != .close else {
        self.ended(id)
        return
      }
      if message.opcode == .text {
        on(.message(String(decoding: data ?? Data(), as: UTF8.self)))
      }
      self.listen(id, connection)
    }
  }

  private func ended(_ id: Int) {
    if let (connection, on) = sockets.removeValue(forKey: id) {
      connection.stateUpdateHandler = nil
      connection.cancel()
      on(.close)
    }
  }
}

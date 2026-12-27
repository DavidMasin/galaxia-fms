// HTTPS requests and websockets to one computer that proves itself with one certificate, whoever else vouches for it or
// not. Nothing here knows of Expo, so that it can be tried on a Mac by itself (test/).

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

// Asks a computer for its certificate, trusting nothing: the connection is dropped as soon as it has been shown. It does
// not use URLSession on purpose. iOS remembers TLS sessions for the whole app, and a connection that takes one up again
// shows no certificate; so nothing that accepts any certificate may ever finish a handshake.
func askCertificate(host: String, timeout: TimeInterval, done: @escaping (Result<String, LinkError>) -> Void) {
  guard let url = fieldAddress("https", host, "/"), let name = url.host,
    let port = NWEndpoint.Port(rawValue: UInt16(exactly: url.port ?? 443) ?? 0) else {
    done(.failure(.badAddress))
    return
  }
  let queue = DispatchQueue(label: "galaxia.certificate")
  let options = NWProtocolTLS.Options()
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
  sec_protocol_options_set_tls_resumption_enabled(options.securityProtocolOptions, false)
  sec_protocol_options_set_verify_block(options.securityProtocolOptions, { _, secTrust, complete in
    let certificate = ownCertificate(of: sec_trust_copy_ref(secTrust).takeRetainedValue())
    complete(false)
    finish(certificate.map { .success(certificateHash($0)) } ?? .failure(.noAnswer))
  }, queue)
  let asking = NWConnection(host: NWEndpoint.Host(name), port: port, using: NWParameters(tls: options))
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

struct LinkAnswer {
  let status: Int
  let type: String
  let body: Data
}

enum SocketEvent {
  case open
  case message(String)
  case close
}

// Everything that goes to the computer with one certificate.
final class PinnedLink: NSObject, URLSessionWebSocketDelegate {
  // The certificate itself, once it has been shown.
  private(set) var certificate: SecCertificate?

  private let expected: String
  private let queue: DispatchQueue
  private var sockets: [Int: (URLSessionWebSocketTask, (SocketEvent) -> Void)] = [:]
  private var session: URLSession!

  // The certificate and the sockets are only touched on the queue.
  init(certificateHash: String, queue: DispatchQueue) {
    expected = certificateHash
    self.queue = queue
    super.init()
    let configuration = URLSessionConfiguration.ephemeral
    configuration.httpCookieStorage = nil
    configuration.httpShouldSetCookies = false
    configuration.urlCache = nil
    configuration.urlCredentialStorage = nil
    configuration.requestCachePolicy = .reloadIgnoringLocalCacheData
    // More than the usual few, so that a stop does not queue behind requests that got stuck on a bad Wi-Fi.
    configuration.httpMaximumConnectionsPerHost = 24
    let operations = OperationQueue()
    operations.maxConcurrentOperationCount = 1
    operations.underlyingQueue = queue
    session = URLSession(configuration: configuration, delegate: self, delegateQueue: operations)
  }

  func close() {
    session.invalidateAndCancel()
  }

  func request(
    url: URL, method: String, headers: [String: String], body: String?, timeout: TimeInterval,
    done: @escaping (Result<LinkAnswer, LinkError>) -> Void
  ) {
    var request = URLRequest(url: url, timeoutInterval: timeout)
    request.httpMethod = method
    request.httpBody = body?.data(using: .utf8)
    headers.forEach { request.setValue($1, forHTTPHeaderField: $0) }
    var tooLate = false
    let task = session.dataTask(with: request) { data, response, error in
      if let response = response as? HTTPURLResponse, error == nil {
        done(.success(LinkAnswer(
          status: response.statusCode, type: response.value(forHTTPHeaderField: "Content-Type") ?? "", body: data ?? Data()
        )))
      } else {
        done(.failure(tooLate ? .noAnswer : Self.reason(error)))
      }
    }
    // The timeout of a request starts again with every byte; this one does not.
    queue.asyncAfter(deadline: .now() + timeout) { [weak task] in
      if let task, task.state != .completed {
        tooLate = true
        task.cancel()
      }
    }
    task.resume()
  }

  func openSocket(id: Int, url: URL, headers: [String: String], on: @escaping (SocketEvent) -> Void) {
    var request = URLRequest(url: url, timeoutInterval: 10)
    headers.forEach { request.setValue($1, forHTTPHeaderField: $0) }
    let task = session.webSocketTask(with: request)
    // The usual limit is 1 MB, and a message above it ends the connection.
    task.maximumMessageSize = 16 << 20
    task.taskDescription = String(id)
    sockets[id] = (task, on)
    task.resume()
    listen(id, task)
  }

  func send(id: Int, text: String) {
    sockets[id]?.0.send(.string(text)) { [weak self] error in
      if error != nil {
        self?.queue.async { self?.ended(id) }
      }
    }
  }

  // Closes a websocket at the app's wish, which hears no more of it.
  func closeSocket(id: Int) {
    if let (task, _) = sockets.removeValue(forKey: id) {
      task.cancel(with: .normalClosure, reason: nil)
    }
  }

  private func listen(_ id: Int, _ task: URLSessionWebSocketTask) {
    task.receive { [weak self] result in
      self?.queue.async {
        guard let self, let (_, on) = self.sockets[id] else {
          return
        }
        switch result {
        case .success(.string(let text)):
          on(.message(text))
          self.listen(id, task)
        case .success:
          self.listen(id, task)
        case .failure:
          self.ended(id)
        }
      }
    }
  }

  private func ended(_ id: Int) {
    if let (task, on) = sockets.removeValue(forKey: id) {
      task.cancel()
      on(.close)
    }
  }

  private static func reason(_ error: Error?) -> LinkError {
    // Refusing a certificate cancels the request, and nothing else here does. Code that comes to cancel requests for
    // another reason must tell the two apart, or people are warned of a false field.
    (error as? URLError)?.code == .cancelled ? .otherCertificate : .noAnswer
  }

  func urlSession(
    _ session: URLSession, didReceive challenge: URLAuthenticationChallenge,
    completionHandler: @escaping (URLSession.AuthChallengeDisposition, URLCredential?) -> Void
  ) {
    guard challenge.protectionSpace.authenticationMethod == NSURLAuthenticationMethodServerTrust,
      let trust = challenge.protectionSpace.serverTrust, let shown = ownCertificate(of: trust),
      certificateHash(shown) == expected else {
      completionHandler(.cancelAuthenticationChallenge, nil)
      return
    }
    certificate = shown
    completionHandler(.useCredential, URLCredential(trust: trust))
  }

  // The account's token goes along to where a request is sent on to, so it may only be the same computer.
  func urlSession(
    _ session: URLSession, task: URLSessionTask, willPerformHTTPRedirection response: HTTPURLResponse,
    newRequest request: URLRequest, completionHandler: @escaping (URLRequest?) -> Void
  ) {
    let from = task.originalRequest?.url
    let same = request.url?.scheme == "https" && request.url?.host == from?.host && request.url?.port == from?.port
    completionHandler(same ? request : nil)
  }

  func urlSession(
    _ session: URLSession, webSocketTask: URLSessionWebSocketTask, didOpenWithProtocol protocol: String?
  ) {
    if let id = webSocketTask.taskDescription.flatMap(Int.init), let (_, on) = sockets[id] {
      on(.open)
    }
  }

  func urlSession(
    _ session: URLSession, webSocketTask: URLSessionWebSocketTask,
    didCloseWith closeCode: URLSessionWebSocketTask.CloseCode, reason: Data?
  ) {
    if let id = webSocketTask.taskDescription.flatMap(Int.init) {
      ended(id)
    }
  }

  func urlSession(_ session: URLSession, task: URLSessionTask, didCompleteWithError error: Error?) {
    if task is URLSessionWebSocketTask, let id = task.taskDescription.flatMap(Int.init) {
      ended(id)
    }
  }
}

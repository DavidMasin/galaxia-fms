import ExpoModulesCore

public final class FieldLinkModule: Module {
  private let queue = DispatchQueue(label: "galaxia.field-link")
  // By certificate, so that connections are used again. Touched on the queue only.
  private var links: [String: PinnedLink] = [:]
  private var linkOfSocket: [Int: PinnedLink] = [:]

  private func link(_ certificateHash: String) -> PinnedLink {
    if let link = links[certificateHash] {
      return link
    }
    let link = PinnedLink(certificateHash: certificateHash, queue: queue)
    links[certificateHash] = link
    return link
  }

  public func definition() -> ModuleDefinition {
    Name("FieldLink")

    Events("socket")

    OnDestroy {
      self.queue.async {
        self.links.values.forEach { $0.close() }
        self.links = [:]
        self.linkOfSocket = [:]
      }
    }

    AsyncFunction("askCertificate") { (host: String, timeoutMs: Double, promise: Promise) in
      askCertificate(host: host, timeout: timeoutMs / 1000) { result in
        switch result {
        case .success(let hash):
          promise.resolve(hash)
        case .failure(let error):
          promise.reject(error.rawValue, "No certificate")
        }
      }
    }

    AsyncFunction("look") { (type: String, timeoutMs: Double, promise: Promise) in
      lookForFields(type: type, timeout: timeoutMs / 1000) { nearby in
        promise.resolve(["fields": nearby.fields, "denied": nearby.denied])
      }
    }

    Function("ownAddress") { ownAddress() }

    Function("hasVpn") { hasVpn() }

    AsyncFunction("request") {
      (host: String, certificate: String, method: String, path: String, headers: [String: String], body: String?,
        timeoutMs: Double, promise: Promise) in
      guard let url = fieldAddress("https", host, path) else {
        promise.reject(LinkError.badAddress.rawValue, "Not an address")
        return
      }
      self.queue.async {
        self.link(certificate).request(
          url: url, method: method, headers: headers, body: body, timeout: timeoutMs / 1000
        ) { result in
          switch result {
          case .success(let answer):
            // A picture is no text, and goes over as base64.
            let text = answer.type.hasPrefix("image/") ? nil : String(decoding: answer.body, as: UTF8.self)
            promise.resolve([
              "status": answer.status, "type": answer.type, "text": text ?? answer.body.base64EncodedString(),
            ])
          case .failure(let error):
            promise.reject(error.rawValue, "The request failed")
          }
        }
      }
    }

    Function("openSocket") { (id: Int, host: String, certificate: String, path: String, headers: [String: String]) in
      self.queue.async {
        guard let url = fieldAddress("wss", host, path) else {
          self.sendEvent("socket", ["id": id, "event": "close"])
          return
        }
        let link = self.link(certificate)
        self.linkOfSocket[id] = link
        link.openSocket(id: id, url: url, headers: headers) { [weak self] event in
          switch event {
          case .open:
            self?.sendEvent("socket", ["id": id, "event": "open"])
          case .message(let text):
            self?.sendEvent("socket", ["id": id, "event": "message", "text": text])
          case .close:
            self?.linkOfSocket[id] = nil
            self?.sendEvent("socket", ["id": id, "event": "close"])
          }
        }
      }
    }

    Function("send") { (id: Int, text: String) in
      self.queue.async { self.linkOfSocket[id]?.send(id: id, text: text) }
    }

    Function("closeSocket") { (id: Int) in
      self.queue.async { self.linkOfSocket.removeValue(forKey: id)?.closeSocket(id: id) }
    }

    // Lets the app's web views show this field's pages. react-native-webview compares the whole certificate, which the
    // field has shown by now; it has the setting but does not offer it to JavaScript.
    AsyncFunction("trustInPages") { (host: String, certificate: String, promise: Promise) in
      self.queue.async {
        let shown = self.links[certificate]?.certificate
        DispatchQueue.main.async {
          let selector = NSSelectorFromString("setCustomCertificatesForHost:")
          guard let shown, let name = fieldAddress("https", host, "/")?.host,
            let views = NSClassFromString("RNCWebViewImpl") as? NSObject.Type, views.responds(to: selector) else {
            promise.reject(LinkError.noAnswer.rawValue, "The pages cannot be shown")
            return
          }
          views.perform(selector, with: [name: shown] as NSDictionary)
          promise.resolve(nil)
        }
      }
    }
  }
}

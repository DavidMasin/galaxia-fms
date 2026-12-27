// Finds fields on the network the phone is on, without being told an address, and says what kept it from looking.
// Nothing here knows of Expo, so that it can be tried on a Mac by itself (test/).

import Foundation
import Network

struct Nearby {
  // host:port of each computer that says it is a field.
  var fields: [String] = []
  // The person does not let the app use the local network. iOS then answers as if there was nobody there.
  var denied = false
}

// What iOS says when the app may not look (kDNSServiceErr_PolicyDenied).
private let policyDenied: Int32 = -65570
// Two computers may answer one after the other, so the first one does not end it at once.
private let othersWithin = 0.6

// Looks for computers that announce this service (Bonjour), such as "_galaxia-fms._tcp".
func lookForFields(type: String, timeout: TimeInterval, done: @escaping (Nearby) -> Void) {
  let queue = DispatchQueue(label: "galaxia.nearby")
  let browser = NWBrowser(for: .bonjour(type: type, domain: nil), using: NWParameters())
  var asked: Set<NWEndpoint> = []
  var connections: [NWConnection] = []
  var nearby = Nearby()
  var finished = false
  let finish = {
    if !finished {
      finished = true
      browser.stateUpdateHandler = nil
      browser.browseResultsChangedHandler = nil
      browser.cancel()
      connections.forEach {
        $0.stateUpdateHandler = nil
        $0.cancel()
      }
      done(nearby)
    }
  }
  browser.stateUpdateHandler = { state in
    switch state {
    case .waiting(let error), .failed(let error):
      if case .dns(let code) = error, code == policyDenied {
        nearby.denied = true
      }
      finish()
    default:
      break
    }
  }
  browser.browseResultsChangedHandler = { results, _ in
    for result in results where asked.insert(result.endpoint).inserted {
      // Only connecting turns the name of a service into an address. Nothing is sent.
      let parameters = NWParameters.tcp
      parameters.preferNoProxies = true
      (parameters.defaultProtocolStack.internetProtocol as? NWProtocolIP.Options)?.version = .v4
      let connection = NWConnection(to: result.endpoint, using: parameters)
      connections.append(connection)
      connection.stateUpdateHandler = { [weak connection] state in
        guard case .ready = state, let connection else {
          return
        }
        if case .hostPort(.ipv4(let address), let port)? = connection.currentPath?.remoteEndpoint {
          // An address may name the network card it is behind, as in 10.0.100.5%en0.
          let number = String(describing: address).split(separator: "%")[0]
          let field = "\(number):\(port.rawValue)"
          if !nearby.fields.contains(field) {
            nearby.fields.append(field)
          }
          queue.asyncAfter(deadline: .now() + othersWithin, execute: finish)
        }
        connection.cancel()
      }
      connection.start(queue: queue)
    }
  }
  queue.asyncAfter(deadline: .now() + timeout, execute: finish)
  browser.start(queue: queue)
}

// The phone's own addresses by network card, such as en0. Only IPv4, which a field's network has.
private func ownAddresses() -> [String: String] {
  var first: UnsafeMutablePointer<ifaddrs>?
  guard getifaddrs(&first) == 0 else {
    return [:]
  }
  defer { freeifaddrs(first) }
  var found: [String: String] = [:]
  var next = first
  while let card = next?.pointee {
    next = card.ifa_next
    guard let address = card.ifa_addr, address.pointee.sa_family == UInt8(AF_INET) else {
      continue
    }
    var text = [CChar](repeating: 0, count: Int(NI_MAXHOST))
    if getnameinfo(
      address, socklen_t(address.pointee.sa_len), &text, socklen_t(text.count), nil, 0, NI_NUMERICHOST) == 0 {
      found[String(cString: card.ifa_name)] = String(cString: text)
    }
  }
  return found
}

// The phone's address on its Wi-Fi (or cable), or "" when it is on none.
func ownAddress() -> String {
  let cards = ownAddresses().filter { $0.key.hasPrefix("en") }
  // The Wi-Fi of an iPhone is en0.
  return cards["en0"] ?? cards.sorted { $0.key < $1.key }.first?.value ?? ""
}

// Whether a VPN is on. iOS has cards of these names without one too, but they have no such address.
func hasVpn() -> Bool {
  ownAddresses().keys.contains { name in ["utun", "ipsec", "ppp"].contains { name.hasPrefix($0) } }
}

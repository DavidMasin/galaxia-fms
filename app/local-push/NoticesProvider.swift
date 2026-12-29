// Listens to the field's computer while the phone is on the field's Wi-Fi and the app is not open, also when the phone is
// locked. iOS starts it, on the networks that LocalPushModule.swift named, and ends it when the phone leaves them.
//
// It asks for nothing, changes nothing and stops no robot: it shows what is new and tells the field up to where it did.

import Foundation
import NetworkExtension
import Security
import UserNotifications

final class NoticesProvider: NEAppPushProvider {
  private let queue = DispatchQueue(label: "galaxia.notices")
  // All of these on the queue only.
  private var link: PinnedLink?
  private var socket = 0
  private var isOpen = false
  private var heardAt = Date.distantPast
  private var tries = 0

  // The field says something every 10 seconds. A connection that is dead can look alive for much longer.
  private static let silentFor: TimeInterval = 40
  private static let longestPause = 60.0

  override func start() {
    queue.async { self.connect() }
  }

  override func stop(with reason: NEProviderStopReason, completionHandler: @escaping () -> Void) {
    queue.async {
      self.drop()
      self.link?.close()
      self.link = nil
      completionHandler()
    }
  }

  // Every 60 seconds.
  override func handleTimerEvent() {
    queue.async {
      if self.isOpen && Date().timeIntervalSince(self.heardAt) > Self.silentFor {
        self.drop()
        self.connect()
      }
    }
  }

  private func drop() {
    link?.closeSocket(id: socket)
    socket += 1 // What was planned for the one before finds another number.
    isOpen = false
  }

  private func connect() {
    guard let settings = providerConfiguration, let host = settings["host"] as? String,
      let certificate = settings["certificate"] as? String, let token = Self.token(),
      let url = fieldAddress("wss", host, "/api/v1/notices/ws") else {
      return // Not set up any more.
    }
    let link = self.link ?? PinnedLink(certificateHash: certificate, queue: queue)
    self.link = link
    socket += 1
    let mine = socket
    link.openSocket(id: mine, url: url, headers: ["Authorization": "Bearer \(token)"]) { [weak self] event in
      guard let self, mine == self.socket else {
        return
      }
      switch event {
      case .open:
        self.isOpen = true
        self.heardAt = Date()
      case .message(let text):
        self.heardAt = Date()
        self.tries = 0
        self.show(text, mine)
      case .close:
        self.isOpen = false
        self.again(mine)
      }
    }
  }

  // A field that is switched off, or that signed the phone out, is asked ever more seldom.
  private func again(_ mine: Int) {
    tries += 1
    let pause = min(pow(2, Double(min(tries, 6))), Self.longestPause)
    queue.asyncAfter(deadline: .now() + pause) { [weak self] in
      if let self, mine == self.socket {
        self.connect()
      }
    }
  }

  private func show(_ message: String, _ mine: Int) {
    let settings = providerConfiguration ?? [:]
    let news = NoticesNews(titles: settings["titles"] as? [String: String] ?? [:], text: settings["text"] as? String ?? "")
    let toldKey = "told.\(settings["certificate"] as? String ?? "")"
    let told = (UserDefaults.standard.object(forKey: toldKey) as? NSNumber)?.int64Value ?? 0
    guard let (items, newest) = news.read(message, told: told, timeOf: Self.time) else {
      return
    }
    let shown = DispatchGroup()
    var failed = false
    for item in items {
      let content = UNMutableNotificationContent()
      content.title = item.title
      content.body = item.body
      content.sound = .default
      content.userInfo = ["kind": item.kind]
      shown.enter()
      UNUserNotificationCenter.current().add(
        UNNotificationRequest(identifier: item.id, content: content, trigger: nil)
      ) { [queue] error in
        queue.async {
          failed = failed || error != nil
          shown.leave()
        }
      }
    }
    if newest > told {
      UserDefaults.standard.set(NSNumber(value: newest), forKey: toldKey)
    }
    shown.notify(queue: queue) { [weak self] in
      // The field asks Apple to tell this phone if it does not hear this.
      if let self, !failed, mine == self.socket, newest > 0 {
        self.link?.send(id: mine, text: "{\"type\":\"told\",\"data\":{\"id\":\(newest)}}")
      }
    }
  }

  private static func time(_ date: Date) -> String {
    let parts = Calendar.current.dateComponents([.hour, .minute], from: date)
    return String(format: "%d:%02d", parts.hour ?? 0, parts.minute ?? 0)
  }

  // The same item as in modules/local-push/ios/LocalPushModule.swift.
  private static func token() -> String? {
    guard let group = Bundle.main.object(forInfoDictionaryKey: "GalaxiaNoticesGroup") as? String else {
      return nil
    }
    let item: [CFString: Any] = [
      kSecClass: kSecClassGenericPassword, kSecAttrService: "galaxia.notices", kSecAttrAccount: "token",
      kSecAttrAccessGroup: group, kSecReturnData: true,
    ]
    var found: CFTypeRef?
    guard SecItemCopyMatching(item as CFDictionary, &found) == errSecSuccess, let data = found as? Data else {
      return nil
    }
    return String(decoding: data, as: UTF8.self)
  }
}

// Tells iOS on which Wi-Fi networks it starts the part of the app that listens for notices (local-push/), and gives that
// part its token. Nothing here knows of Expo, so that local-push/test/run.sh can compile it by itself.

import Foundation
import NetworkExtension
import Security

enum FieldWifiError: Error {
  // A build without the extension.
  case notBuilt
  case keychain(OSStatus)
}

struct FieldWifi {
  // The keychain group that the extension shares.
  private let group: String
  private let extensionId: String

  // Only a build with the extension has the group in its Info.plist (plugins/with-local-push.js).
  init() throws {
    guard let group = Bundle.main.object(forInfoDictionaryKey: "GalaxiaNoticesGroup") as? String,
      let app = Bundle.main.bundleIdentifier else {
      throw FieldWifiError.notBuilt
    }
    self.group = group
    extensionId = app + ".notices"
  }

  func listen(on wifi: [String], token: String, settings: [String: Any]) async throws {
    try keep(token)
    let managers = try await NEAppPushManager.loadAllFromPreferences()
    let manager = managers.first ?? NEAppPushManager()
    manager.localizedDescription = "Notices on the field's Wi-Fi"
    manager.providerBundleIdentifier = extensionId
    manager.matchSSIDs = wifi
    manager.providerConfiguration = settings
    manager.isEnabled = true
    try await manager.saveToPreferences()
  }

  func settings() async throws -> [String: Any]? {
    let managers = try await NEAppPushManager.loadAllFromPreferences()
    return managers.first.flatMap { $0.isEnabled ? $0.providerConfiguration : nil }
  }

  func stop() async throws {
    SecItemDelete(item as CFDictionary)
    for manager in try await NEAppPushManager.loadAllFromPreferences() {
      try await manager.removeFromPreferences()
    }
  }

  // The same item as in local-push/NoticesProvider.swift.
  private var item: [CFString: Any] {
    [
      kSecClass: kSecClassGenericPassword, kSecAttrService: "galaxia.notices", kSecAttrAccount: "token",
      kSecAttrAccessGroup: group,
    ]
  }

  // Readable while the phone is locked, which is what it is for, and never on another phone.
  private func keep(_ token: String) throws {
    SecItemDelete(item as CFDictionary)
    var new = item
    new[kSecValueData] = Data(token.utf8)
    new[kSecAttrAccessible] = kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly
    let status = SecItemAdd(new as CFDictionary, nil)
    if status != errSecSuccess {
      throw FieldWifiError.keychain(status)
    }
  }
}

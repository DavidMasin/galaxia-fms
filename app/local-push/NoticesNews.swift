// What the phone says of the notices that the field's computer sends. The same rule as phoneNews in src/lib/notices.ts.
// Foundation only, so that test/run.sh can try it by itself.

import Foundation

struct NoticesNews {
  struct Item: Equatable {
    // The same thing again takes the place of what the phone said about it before.
    let id: String
    let title: String
    let body: String
    let kind: String
  }

  let titles: [String: String]
  // With {time} in it.
  let text: String

  private static let longest: TimeInterval = 30 * 60
  private static let most = 3

  // What is new after the notice told, and the newest one there is. Nil for a message that is something else.
  func read(_ message: String, told: Int64, timeOf: (Date) -> String) -> (items: [Item], newest: Int64)? {
    guard let whole = try? JSONSerialization.jsonObject(with: Data(message.utf8)) as? [String: Any],
      whole["type"] as? String == "notices", let data = whole["data"] as? [String: Any],
      let notices = data["notices"] as? [[String: Any]], let now = Self.date(data["now"]) else {
      return nil
    }
    let after = max(told, Self.number(data["seen"]))
    let newest = notices.map { Self.number($0["id"]) }.max() ?? 0
    let items = notices.compactMap { notice -> Item? in
      guard Self.number(notice["id"]) > after, !(notice["overAt"] is String),
        notice["level"] as? String != "info", let at = Self.date(notice["at"]), now.timeIntervalSince(at) < Self.longest,
        let key = notice["key"] as? String, let kind = notice["kind"] as? String else {
        return nil
      }
      return Item(
        id: "notice.\(key)", title: titles[kind] ?? titles["other"] ?? "Galaxia",
        body: text.replacingOccurrences(of: "{time}", with: timeOf(at)), kind: kind)
    }
    return (Array(items.prefix(Self.most)), newest)
  }

  private static func number(_ value: Any?) -> Int64 {
    (value as? NSNumber)?.int64Value ?? 0
  }

  // Go writes as many digits after the second as there are, which the formatter does not take.
  private static func date(_ value: Any?) -> Date? {
    guard let text = value as? String else {
      return nil
    }
    let whole = text.replacingOccurrences(of: "\\.[0-9]+", with: "", options: .regularExpression)
    return ISO8601DateFormatter().date(from: whole)
  }
}

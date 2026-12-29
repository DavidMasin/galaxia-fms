// Tries what the phone says of the field's notices: app/local-push/test/run.sh

import Foundation

var failed = 0
func check(_ right: Bool, _ what: String) {
  print(right ? "ok    " : "WRONG ", what)
  failed += right ? 0 : 1
}

let news = NoticesNews(titles: ["battery": "Battery", "other": "Something"], text: "Since {time}.")
func notice(_ id: Int, kind: String = "battery", level: String = "warning", over: String = "null") -> String {
  "{\"id\":\(id),\"key\":\"key.\(id)\",\"kind\":\"\(kind)\",\"level\":\"\(level)\",\"title\":\"Dana\",\"text\":\"1234\","
    + "\"at\":\"2026-12-29T17:00:00.123456789+02:00\",\"overAt\":\(over)}"
}
func read(_ notices: [String], now: String = "2026-12-29T15:01:00Z", seen: Int = 0, told: Int64 = 0) -> [NoticesNews.Item]? {
  let list = notices.joined(separator: ",")
  let message = "{\"type\":\"notices\",\"data\":{\"now\":\"\(now)\",\"seen\":\(seen),\"notices\":[\(list)]}}"
  return news.read(message, told: told) { _ in "17:00" }?.items
}

let one = NoticesNews.Item(id: "notice.key.3", title: "Battery", body: "Since 17:00.", kind: "battery")
check(read([notice(3)]) == [one], "a new notice, without the names in it")
check(read([notice(3, kind: "later")])?.first?.title == "Something", "a kind that this app does not know")
check(read([notice(3)], seen: 3) == [], "one that this person has looked at")
check(read([notice(3)], told: 3) == [], "one that the phone has told")
check(read([notice(3)], now: "2026-12-29T15:31:00Z") == [], "one of half an hour ago")
check(read([notice(3, level: "info")]) == [], "what is only information")
check(read([notice(3, over: "\"2026-12-29T15:00:30Z\"")]) == [], "what is over")
check(read([5, 4, 3, 2].map { notice($0) })?.count == 3, "no more than three at once")
check(news.read("{\"type\":\"ping\",\"data\":null}", told: 0) { _ in "" } == nil, "a message that is something else")
check(news.read("no JSON", told: 0) { _ in "" } == nil, "no message at all")
let big = news.read(
  "{\"type\":\"notices\",\"data\":{\"now\":\"2026-12-29T15:01:00Z\",\"seen\":0,\"notices\":[\(notice(1_798_563_204_882))]}}", told: 0
) { _ in "" }
check(big?.newest == 1_798_563_204_882, "a number as the field makes them")
exit(failed == 0 ? 0 : 1)

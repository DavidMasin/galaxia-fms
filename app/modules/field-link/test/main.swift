// Tries PinnedLink.swift on a Mac against a running Galaxia: run.sh builds and starts both.

import Foundation

let host = CommandLine.arguments[1] // Galaxia, with HTTPS.
let hash = CommandLine.arguments[2]
let plainHost = CommandLine.arguments[3] // Something that only speaks HTTP.
let silentHost = CommandLine.arguments[4] // Something that takes connections and says nothing.
let forgetfulHost = CommandLine.arguments[5] // Has the field's certificate, and drops a connection at its second request.
let deadHost = CommandLine.arguments[6] // The same, but says nothing at the second request and stays.
let wrongHash = String(repeating: "A", count: 43)
let queue = DispatchQueue(label: "test")
var failed = 0

func check(_ what: String, _ right: Bool, _ detail: Any = "") {
  print(right ? "ok    " : "WRONG ", what, detail)
  failed += right ? 0 : 1
}

func wait<T>(_ start: (@escaping (T) -> Void) -> Void) -> T? {
  let done = DispatchSemaphore(value: 0)
  var result: T?
  start { result = $0; done.signal() }
  return done.wait(timeout: .now() + 20) == .success ? result : nil
}

// How many TCP connections this program has now.
func openConnections() -> Int {
  let lsof = Process()
  let output = Pipe()
  lsof.executableURL = URL(fileURLWithPath: "/usr/sbin/lsof")
  lsof.arguments = ["-a", "-nP", "-p", "\(getpid())", "-iTCP", "-Fn"]
  lsof.standardOutput = output
  guard (try? lsof.run()) != nil else {
    return -1
  }
  let text = String(decoding: output.fileHandleForReading.readDataToEndOfFile(), as: UTF8.self)
  return text.split(separator: "\n").filter { $0.hasPrefix("n") }.count
}

func ask(_ host: String, _ timeout: TimeInterval = 4) -> Result<String, LinkError>? {
  wait { askCertificate(host: host, timeout: timeout, done: $0) }
}

func request(
  _ link: PinnedLink, _ host: String, _ method: String, _ path: String, headers: [String: String] = [:],
  body: String? = nil, timeout: TimeInterval = 4
) -> Result<LinkAnswer, LinkError>? {
  wait { done in
    queue.async {
      link.request(
        url: fieldAddress("https", host, path)!, method: method, headers: headers, body: body, timeout: timeout, done: done)
    }
  }
}

func get(_ link: PinnedLink, _ host: String, _ path: String = "/api/v1/field", timeout: TimeInterval = 4)
  -> Result<LinkAnswer, LinkError>? {
  request(link, host, "GET", path, timeout: timeout)
}

func text(_ result: Result<LinkAnswer, LinkError>?) -> String {
  switch result {
  case .success(let answer)?: return String(decoding: answer.body, as: UTF8.self)
  case .failure(let error)?: return error.rawValue
  case nil: return "nothing"
  }
}

func seconds(_ work: () -> Void) -> Double {
  let start = Date()
  work()
  return Date().timeIntervalSince(start)
}

checkReader()
check("a computer shows its certificate", ask(host) == .success(hash))
let shownAgain = seconds { check("and 50 times more", (0..<50).allSatisfy { _ in ask(host) == .success(hash) }) }
check("without waiting", shownAgain < 5, shownAgain)
Thread.sleep(forTimeInterval: 0.5)
check("and keeps no connection open", openConnections() == 0, openConnections())
var answer: Result<String, LinkError>?
var took = seconds { answer = ask(plainHost) }
check("plain HTTP has none, said soon", answer == .failure(.noAnswer) && took < 3, took)
took = seconds { answer = ask(silentHost, 1) }
check("nobody waits for a silent computer", answer == .failure(.noAnswer) && took < 3, took)
check("nor for one that is not there", ask("127.0.0.1:9") == .failure(.noAnswer))

// Having been asked for its certificate must not make any other be taken.
let wrong = PinnedLink(certificateHash: wrongHash, queue: queue)
if case .failure(.otherCertificate)? = get(wrong, host) {
  check("another certificate is refused", true)
} else {
  check("another certificate is refused", false)
}
let right = PinnedLink(certificateHash: hash, queue: queue)
for turn in 1...2 {
  if case .success(let answer)? = get(right, host) {
    check("the right one is taken, time \(turn)", answer.status == 200 && answer.type.contains("json"))
  } else {
    check("the right one is taken, time \(turn)", false)
  }
}
check("a connection stays open for the next request", openConnections() > 0, openConnections())
check("the certificate is kept for the web views", queue.sync { right.certificate.map(certificateHash) } == hash)
if case .failure(.otherCertificate)? = get(wrong, host) {
  check("the wrong one is still refused after that", true)
} else {
  check("the wrong one is still refused after that", false)
}
let page = text(get(right, host, "/api/v1/openapi.yaml"))
check("a long answer comes whole", page.count > 50000 && page.hasPrefix("openapi"), page.count)
let json = ["Content-Type": "application/json"]
let login = request(right, host, "POST", "/api/v1/auth/login", headers: json, body: #"{"username": "nobody", "password": "ä"}"#)
if case .success(let answer)? = login {
  check("a body is sent", (400..<500).contains(answer.status) && text(login).contains("error"), text(login))
} else {
  check("a body is sent", false, text(login))
}
check("a header cannot hold another", text(request(right, host, "GET", "/", headers: ["A": "b\r\nC: d"])) == "ERR_BAD_ADDRESS")
check("a first connection", text(get(right, forgetfulHost)) == "1")
check("a question goes out again if an idle connection was dropped", text(get(right, forgetfulHost)) == "2")
check("a command does not", text(request(right, forgetfulHost, "POST", "/", body: "{}")) == "ERR_NO_ANSWER")
check("and the next request has a new connection", text(get(right, forgetfulHost)) == "3")
// Three connections idle, and all of them dead. A stop goes out, and again when it had no answer.
var deadAnswers: [String] = []
let stopped: [String]? = wait { done in
  queue.async {
    let url = fieldAddress("https", deadHost, "/")!
    for _ in 0..<3 {
      right.request(url: url, method: "GET", headers: [:], body: nil, timeout: 4) { deadAnswers.append(text($0)) }
    }
    for start in [2.0, 4.3] {
      queue.asyncAfter(deadline: .now() + start) {
        right.request(url: url, method: "POST", headers: [:], body: "{}", timeout: 3) {
          deadAnswers.append(text($0))
          if deadAnswers.count == 5 {
            done(deadAnswers)
          }
        }
      }
    }
  }
}
check("a second try does not take another dead connection",
  stopped.map { Set($0.prefix(3)) == ["1", "2", "3"] && $0.suffix(2) == ["4", "ERR_NO_ANSWER"] } ?? false, stopped ?? [])
let many = DispatchGroup()
var good = 0
queue.async {
  for _ in 0..<12 {
    many.enter()
    right.request(
      url: fieldAddress("https", host, "/api/v1/field")!, method: "GET", headers: [:], body: nil, timeout: 8
    ) { result in
      good += text(result).contains("id") ? 1 : 0
      many.leave()
    }
  }
}
queue.sync {}
_ = many.wait(timeout: .now() + 10)
check("many requests at once", queue.sync { good } == 12)
var silent: Result<LinkAnswer, LinkError>?
took = seconds { silent = get(right, silentHost, timeout: 1) }
if case .failure(.noAnswer)? = silent {
  check("a request ends when its time is up", took < 2, took)
} else {
  check("a request ends when its time is up", false, took)
}

func socket(_ link: PinnedLink, id: Int, until: @escaping (SocketEvent) -> Bool) -> [String] {
  let done = DispatchSemaphore(value: 0)
  var seen: [String] = []
  queue.async {
    link.openSocket(id: id, url: fieldAddress("wss", host, "/api/arena/websocket")!, headers: [:]) { event in
      switch event {
      case .open: seen.append("open")
      case .message: seen.append("message")
      case .close: seen.append("close")
      }
      if until(event) {
        done.signal()
      }
    }
  }
  _ = done.wait(timeout: .now() + 10)
  return queue.sync { seen }
}

let seen = socket(right, id: 1) { if case .message = $0 { return true } else { return false } }
check("a websocket opens and hears the field", seen.starts(with: ["open", "message"]), seen)
queue.async { right.closeSocket(id: 1) }
let refused = socket(wrong, id: 2) { if case .close = $0 { return true } else { return false } }
check("a websocket with another certificate only closes", refused == ["close"], refused)

// Finding fields.
let around: Nearby? = wait { lookForFields(type: "_galaxia-fms._tcp", timeout: 8, done: $0) }
check("a field that announces itself is found, by its address",
  around.map { $0.fields.contains { $0.hasSuffix(":18090") && $0.split(separator: ".").count == 4 } } ?? false, around as Any)
took = seconds {
  let nobody: Nearby? = wait { lookForFields(type: "_galaxia-none._tcp", timeout: 1, done: $0) }
  check("nobody is found where nobody is", nobody?.fields == [] && nobody?.denied == false, nobody as Any)
}
check("and the look ends in time", took < 2, took)
check("this computer has an address", ownAddress().split(separator: ".").count == 4, ownAddress())

exit(failed == 0 ? 0 : 1)

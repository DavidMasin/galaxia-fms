import Foundation

struct LinkAnswer {
  let status: Int
  let type: String
  let body: Data
}

// Puts one answer of HTTP/1.1 together from the pieces in which it arrives.
struct AnswerReader {
  struct Broken: Error {}

  private enum Length {
    case exactly(Int)
    case chunks
    case untilTheEnd
  }

  // Whether the connection can take another request after this answer.
  private(set) var staysOpen = true

  private var rest = Data()
  private var status = 0
  private var type = ""
  private var length: Length?
  private var body = Data()
  // In an answer in chunks: the last one was read, and only headers may still follow.
  private var lastChunkRead = false

  private static let longestHead = 64 << 10
  private static let longestBody = 64 << 20

  // Returns the answer once all of it is there.
  mutating func add(_ data: Data) throws -> LinkAnswer? {
    rest.append(data)
    while length == nil {
      guard try readHead() else {
        return nil
      }
    }
    switch length! {
    case .exactly(let count):
      guard rest.count >= count else {
        return nil
      }
      body = Data(rest.prefix(count))
      drop(count)
    case .chunks:
      guard try readChunks() else {
        return nil
      }
    case .untilTheEnd:
      if rest.count > Self.longestBody {
        throw Broken()
      }
      return nil
    }
    // More than was asked for: whatever that is, it must not be taken for the next answer.
    if !rest.isEmpty {
      staysOpen = false
    }
    return LinkAnswer(status: status, type: type, body: body)
  }

  // The computer has closed the connection. For an answer of HTTP/1.0 without a length that is its end.
  func atEnd() -> LinkAnswer? {
    if case .untilTheEnd = length {
      return LinkAnswer(status: status, type: type, body: rest)
    }
    return nil
  }

  // Leaves rest starting at 0 again, unlike a slice.
  private mutating func drop(_ count: Int) {
    rest = Data(rest.dropFirst(count))
  }

  // Returns the next line without its end, or nil if it is not whole yet.
  private mutating func readLine() throws -> String? {
    guard let end = rest.range(of: Data("\r\n".utf8)) else {
      if rest.count > Self.longestHead {
        throw Broken()
      }
      return nil
    }
    let line = String(decoding: rest[..<end.lowerBound], as: UTF8.self)
    drop(end.upperBound)
    return line
  }

  private mutating func readHead() throws -> Bool {
    guard let end = rest.range(of: Data("\r\n\r\n".utf8)) else {
      if rest.count > Self.longestHead {
        throw Broken()
      }
      return false
    }
    let lines = String(decoding: rest[..<end.lowerBound], as: UTF8.self).components(separatedBy: "\r\n")
    drop(end.upperBound)
    let first = lines[0].split(separator: " ", maxSplits: 2)
    guard first.count >= 2, first[0] == "HTTP/1.1" || first[0] == "HTTP/1.0", first[1].count == 3,
      let status = Int(first[1]), status >= 100 else {
      throw Broken()
    }
    if status < 200 {
      return true // Such as 100 Continue. The answer itself comes after it.
    }
    var headers: [String: String] = [:]
    for line in lines.dropFirst() {
      guard let colon = line.firstIndex(of: ":") else {
        throw Broken()
      }
      let name = line[..<colon].lowercased()
      let value = line[line.index(after: colon)...].trimmingCharacters(in: .whitespaces)
      headers[name] = headers[name].map { "\($0), \(value)" } ?? value
    }
    self.status = status
    type = headers["content-type"] ?? ""
    let connection = (headers["connection"] ?? "").lowercased()
    staysOpen = first[0] == "HTTP/1.1" && !connection.contains("close")
    if status == 204 || status == 304 {
      length = .exactly(0)
    } else if let coding = headers["transfer-encoding"] {
      guard coding.lowercased() == "chunked" else {
        throw Broken()
      }
      length = .chunks
    } else if let text = headers["content-length"] {
      guard let count = Int(text), count >= 0, count <= Self.longestBody else {
        throw Broken()
      }
      length = .exactly(count)
    } else if first[0] == "HTTP/1.1" {
      // Its end could not be told from a connection that was cut. The FMS always says how long an answer is.
      throw Broken()
    } else {
      length = .untilTheEnd
    }
    return true
  }

  // Returns whether the last chunk and what follows it are there.
  private mutating func readChunks() throws -> Bool {
    while !lastChunkRead {
      guard let end = rest.range(of: Data("\r\n".utf8)) else {
        if rest.count > Self.longestHead {
          throw Broken()
        }
        return false
      }
      let line = String(decoding: rest[..<end.lowerBound], as: UTF8.self)
      let digits = line.prefix { $0 != ";" }.trimmingCharacters(in: .whitespaces)
      guard let size = Int(digits, radix: 16), size >= 0, size <= Self.longestBody - body.count else {
        throw Broken()
      }
      if size == 0 {
        drop(end.upperBound)
        lastChunkRead = true
        break
      }
      // Only taken once all of it is there, with the end of line after it.
      guard rest.count >= end.upperBound + size + 2 else {
        return false
      }
      body.append(rest[end.upperBound..<end.upperBound + size])
      guard rest[(end.upperBound + size)..<(end.upperBound + size + 2)].elementsEqual("\r\n".utf8) else {
        throw Broken()
      }
      drop(end.upperBound + size + 2)
    }
    while let line = try readLine() {
      if line.isEmpty {
        return true
      }
    }
    return false
  }
}

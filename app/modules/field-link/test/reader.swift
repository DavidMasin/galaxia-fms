// Tries AnswerReader.swift by itself, with each answer in one piece and byte by byte.

import Foundation

private func read(_ text: String, bytes: Bool) -> (String, Bool) {
  var reader = AnswerReader()
  let data = Data(text.utf8)
  do {
    for piece in bytes ? data.map({ Data([$0]) }) : [data] {
      if let answer = try reader.add(piece) {
        return ("\(answer.status) \(answer.type) \(String(decoding: answer.body, as: UTF8.self))", reader.staysOpen)
      }
    }
  } catch {
    return ("broken", false)
  }
  return (reader.atEnd().map { "at the end \($0.status) \(String(decoding: $0.body, as: UTF8.self))" } ?? "unfinished", false)
}

func checkReader() {
  let long = String(repeating: "x", count: 70000)
  for (what, text, expected, staysOpen) in [
    ("a length", "HTTP/1.1 200 OK\r\nContent-Type: a/b\r\ncontent-LENGTH: 5\r\n\r\nhello", "200 a/b hello", true),
    ("no reason", "HTTP/1.1 404\r\nContent-Length: 0\r\n\r\n", "404  ", true),
    ("nothing to read", "HTTP/1.1 204 No Content\r\n\r\n", "204  ", true),
    ("its close", "HTTP/1.1 200 OK\r\nConnection: Close\r\nContent-Length: 1\r\n\r\na", "200  a", false),
    ("an old server", "HTTP/1.0 200 OK\r\nContent-Length: 1\r\n\r\na", "200  a", false),
    ("chunks", "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n5\r\nhe\r\nl\r\nA;x=y\r\n0123456789\r\n0\r\n\r\n",
      "200  he\r\nl0123456789", true),
    ("headers after the chunks", "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n1\r\na\r\n0\r\nX: y\r\n\r\n", "200  a", true),
    ("a long chunk", "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n11170\r\n\(long)\r\n0\r\n\r\n", "200  \(long)", true),
    ("no length", "HTTP/1.1 200 OK\r\n\r\nall of it", "broken", false),
    ("no length from an old server", "HTTP/1.0 200 OK\r\n\r\nall of it", "at the end 200 all of it", false),
    ("a word before it", "HTTP/1.1 100 Continue\r\n\r\nHTTP/1.1 200 OK\r\nContent-Length: 1\r\n\r\na", "200  a", true),
    ("too little", "HTTP/1.1 200 OK\r\nContent-Length: 5\r\n\r\nhell", "unfinished", false),
    ("too few chunks", "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n5\r\nhello\r\n", "unfinished", false),
    ("no HTTP", "SSH-2.0-OpenSSH\r\n\r\n", "broken", false),
    ("a negative length", "HTTP/1.1 200 OK\r\nContent-Length: -1\r\n\r\n", "broken", false),
    ("two lengths", "HTTP/1.1 200 OK\r\nContent-Length: 1\r\nContent-Length: 2\r\n\r\nab", "broken", false),
    ("a negative chunk", "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n-1\r\na\r\n", "broken", false),
    ("a huge chunk", "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n7fffffffffffffff\r\na\r\n", "broken", false),
    ("a huge second chunk",
      "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n1\r\na\r\n7fffffffffffffff\r\na\r\n", "broken", false),
    ("a wrong chunk", "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n1\r\nabc\r\n", "broken", false),
  ] as [(String, String, String, Bool)] {
    for bytes in [false, true] {
      let (answer, open) = read(text, bytes: bytes)
      check("an answer with \(what)\(bytes ? ", byte by byte" : "")", answer == expected && open == staysOpen, answer.prefix(60))
    }
  }
  let (answer, open) = read("HTTP/1.1 200 OK\r\nContent-Length: 1\r\n\r\nabc", bytes: false)
  check("more than an answer is not kept for the next", answer == "200  a" && !open)
}

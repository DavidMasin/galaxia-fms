// Run with: node --test static/js/websocket_test.js
// A page may have two connections, as Match Play has: one must not take over what the other one listens to.
const assert = require("node:assert");
const fs = require("node:fs");
const path = require("node:path");
const test = require("node:test");
const vm = require("node:vm");

test("two connections on one page each keep their own handlers", () => {
  const jQuery = (target) => ({
    bind(name, handler) { (target.handlers[name] ||= []).push(handler); return this; },
    on() { return this; },
  });
  jQuery.extend = (...parts) => {
    const deep = parts[0] === true;
    const all = deep ? parts.slice(1) : parts;
    return all.length === 1 ? Object.assign(jQuery, all[0]) : Object.assign(...all);
  };
  jQuery.evalJSON = JSON.parse;
  jQuery.toJSON = JSON.stringify;
  class WebSocket {
    constructor() { this.handlers = {}; }
    receive(message) {
      this.handlers.message.forEach((handler) => handler.call(this, {originalEvent: {data: JSON.stringify(message)}}));
    }
  }
  vm.runInNewContext(fs.readFileSync(path.join(__dirname, "lib/jquery.websocket-0.0.1.js"), "utf8"),
    {jQuery, WebSocket, window: {}});

  const heard = [];
  const first = jQuery.websocket("a", {events: {arenaStatus: () => heard.push("first")}});
  const second = jQuery.websocket("b", {events: {status: () => heard.push("second")}});
  first.receive({type: "arenaStatus"});
  second.receive({type: "status"});
  second.receive({type: "arenaStatus"});
  assert.deepStrictEqual(heard, ["first", "second"]);
});

// A page with a pretended browser: time passes when the test says so.
const openPage = (connectionEvents) => {
  const page = {sockets: [], timers: [], banner: null, heard: []};
  const add = (run, ms, every) => page.timers.push({run, at: page.now + ms, every: every ? ms : 0}) && page.timers.at(-1);
  page.now = 0;
  page.pass = (sec) => {
    for (const until = page.now + sec * 1000; page.now < until;) {
      page.now += 100;
      page.timers.filter((timer) => timer.at <= page.now).forEach((timer) => {
        timer.at = timer.every ? timer.at + timer.every : Infinity;
        timer.run();
      });
    }
  };
  const drop = (timer) => { page.timers = page.timers.filter((other) => other !== timer); };
  const context = {
    window: {location: {protocol: "http:", hostname: "fms", port: "8080", search: "?hr=false", pathname: "/"}},
    document: {
      getElementById: () => page.banner,
      createElement: () => ({style: {}, setAttribute() {}, remove() { page.banner = null; }}),
      body: {appendChild: (banner) => { page.banner = banner; }},
    },
    $: {websocket: (url, settings) => {
      const socket = {url, settings, readyState: 0, sent: [], send: (...sent) => socket.sent.push(sent), close() {}};
      socket.open = () => { socket.readyState = 1; settings.open(); };
      socket.receive = (type) => {
        settings.message({originalEvent: {data: `{"type":"${type}","data":null}`}});
        if (settings.events[type]) {
          settings.events[type]({type});
        }
      };
      page.sockets.push(socket);
      return socket;
    }},
    WebSocket: {OPEN: 1}, URLSearchParams, console: {log() {}},
    fetch: () => new Promise(() => {}),
    setTimeout: (run, ms) => add(run, ms, false), clearTimeout: drop,
    setInterval: (run, ms) => add(run, ms, true), clearInterval: drop,
  };
  vm.runInNewContext(fs.readFileSync(path.join(__dirname, "cheesy-websocket.js"), "utf8"), context);
  page.websocket = new context.CheesyWebsocket("/panel?page=x", {score: () => page.heard.push("score")}, connectionEvents);
  return page;
};

test("a connection that has gone silent is given up, and what it still says is not heard", () => {
  const page = openPage({quietLimitSec: () => 4});
  assert.strictEqual(page.sockets[0].url, "ws://fms:8080/panel?page=x&hr=false");
  page.sockets[0].open();
  page.pass(3);
  page.sockets[0].receive("score");
  page.pass(3);
  assert.strictEqual(page.sockets.length, 1);
  page.pass(3);
  assert.strictEqual(page.sockets.length, 2);
  page.sockets[0].receive("score");
  assert.deepStrictEqual(page.heard, ["score"]);
  assert.strictEqual(page.websocket.send("score", 1), false);
  page.pass(1);
  assert.match(page.banner.textContent, /Lost the connection/);
  page.sockets[1].open();
  assert.strictEqual(page.banner, null);
  assert.strictEqual(page.websocket.send("score", 1), true);
});

test("a page without a limit of its own waits for the server's ping", () => {
  const page = openPage();
  page.sockets[0].open();
  page.pass(60);
  assert.strictEqual(page.sockets.length, 1);
  page.sockets[0].receive("ping");
  page.pass(30);
  assert.strictEqual(page.sockets.length, 2);
});

test("a connection that does not come about is tried again", () => {
  const page = openPage();
  page.pass(8);
  assert.strictEqual(page.sockets.length, 2);
});

test("pressing on does not keep the banner away", () => {
  const page = openPage({lostText: () => "kept"});
  page.sockets[0].open();
  page.sockets[0].readyState = 3;
  page.sockets[0].settings.close();
  for (let i = 0; i < 4; i++) {
    page.pass(0.5);
    page.websocket.send("score", 1);
  }
  assert.strictEqual(page.banner.textContent, "kept");
});

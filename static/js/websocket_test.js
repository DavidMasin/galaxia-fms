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

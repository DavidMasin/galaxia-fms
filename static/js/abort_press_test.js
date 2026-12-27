// Run with: node --test static/js/abort_press_test.js
const assert = require("node:assert");
const fs = require("node:fs");
const path = require("node:path");
const test = require("node:test");
const vm = require("node:vm");

const context = {};
vm.runInNewContext(fs.readFileSync(path.join(__dirname, "abort_press.js"), "utf8") +
  "\nthis.AbortPress = AbortPress;", context);

test("an abort is sent again on a new connection until the match has ended", () => {
  let sent = 0;
  let time = 0;
  const abort = context.AbortPress.create(() => sent++, () => time);
  abort.status(true, true);
  assert.strictEqual(sent, 0, "nothing is aborted that nobody pressed");
  abort.press();
  abort.status(true, false);
  assert.strictEqual(sent, 1);
  abort.status(true, true);
  assert.strictEqual(sent, 2);
  assert.ok(abort.isWaiting());
  abort.status(false, false);
  assert.ok(!abort.isWaiting());
  abort.status(true, true);
  assert.strictEqual(sent, 2, "the next match is left alone");
});

test("an old abort is not sent", () => {
  let sent = 0;
  let time = 0;
  const abort = context.AbortPress.create(() => sent++, () => time);
  abort.press();
  time = context.AbortPress.maxAgeMs + 1;
  abort.status(true, true);
  assert.strictEqual(sent, 1);
});

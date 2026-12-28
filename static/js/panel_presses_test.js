// Run with: node --test static/js/panel_presses_test.js
const assert = require("node:assert");
const fs = require("node:fs");
const path = require("node:path");
const test = require("node:test");
const vm = require("node:vm");

const context = {};
vm.runInNewContext(fs.readFileSync(path.join(__dirname, "panel_presses.js"), "utf8") +
  "\nthis.PanelPresses = PanelPresses;", context);
const PanelPresses = context.PanelPresses;

const inMatch = 2;
const setUp = () => {
  const panel = {sent: [], time: 0, connected: true};
  panel.presses = PanelPresses.create((type, data) => {
    if (panel.connected) {
      panel.sent.push([type, data.press, data.op]);
    }
    return panel.connected;
  }, () => panel.time);
  panel.presses.setClock(7, inMatch, 0);
  panel.plus = () => panel.presses.press("score", {op: "increment"}, "Red Fuel +1");
  panel.resume = (lastPress, changed) => {
    panel.connected = true;
    panel.sent = [];
    const result = panel.presses.resume(
      Object.assign({LastPress: lastPress, MatchId: 7, MatchState: inMatch, PhaseIndex: 0}, changed));
    return [result.sent, Array.from(result.lost)];
  };
  return panel;
};

test("only what did not arrive is sent again, with the same numbers", () => {
  const panel = setUp();
  panel.plus();
  panel.plus();
  panel.presses.arrived(1);
  assert.strictEqual(panel.presses.count(), 1);
  panel.connected = false;
  assert.strictEqual(panel.plus(), false);
  // The second one had arrived, but its answer was lost.
  assert.deepStrictEqual(panel.resume(2), [1, []]);
  assert.deepStrictEqual(panel.sent, [["score", 3, "increment"]]);
  panel.presses.arrived(3);
  assert.deepStrictEqual(panel.resume(3), [0, []]);
});

test("what would count for something else is named and not sent", () => {
  for (const changed of [{PhaseIndex: 1}, {MatchState: 3, PhaseIndex: -1}, {MatchId: 8}]) {
    const panel = setUp();
    panel.connected = false;
    panel.plus();
    assert.deepStrictEqual(panel.resume(0, changed), [0, ["Red Fuel +1"]]);
    assert.deepStrictEqual(panel.sent, []);
    assert.strictEqual(panel.presses.count(), 0);
  }
});

test("old presses and timers are not sent late", () => {
  const panel = setUp();
  panel.connected = false;
  panel.plus();
  panel.time = PanelPresses.maxAgeMs + 1;
  panel.presses.press("score", {op: "timer_start"}, "Red Climb started");
  panel.plus();
  assert.deepStrictEqual(panel.resume(0), [1, ["Red Fuel +1", "Red Climb started"]]);
  assert.deepStrictEqual(panel.sent, [["score", 3, "increment"]]);
});

test("equal presses are counted in the list", () => {
  assert.strictEqual(PanelPresses.list(["A", "B", "A"]), "A (2 times), B");
});

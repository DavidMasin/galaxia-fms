// Run with: node --test static/js/workshop_tiles_test.js
const assert = require("node:assert");
const fs = require("node:fs");
const path = require("node:path");
const test = require("node:test");
const vm = require("node:vm");

const context = {};
vm.runInNewContext(fs.readFileSync(path.join(__dirname, "workshop_tiles.js"), "utf8") +
  "\nthis.WorkshopTiles = WorkshopTiles;", context);

const robot = (more) => ({team: 5987, connected: true, age: 0.1, enabled: false, mode: "teleop", eStop: false,
  resting: false, problem: "", battery: 12.6, low: false, alerts: 0, ...more});
const practice = (more) => ({state: "ready", robotsHeld: true, part: "Driving only", phase: "", remainingSec: 135,
  startsAt: null, marks: 0, waitingFor: [], last: null, ...more});
const message = (more) => ({now: "2026-12-29T16:00:00Z", clock: "18:00", use: "programming", robot: robot(), code: null,
  battery: null, check: null, practice: null, match: "", devices: null, computers: null, join: null, ...more});
const draw = (more, passed = 0, lost = false) =>
  JSON.parse(JSON.stringify(context.WorkshopTiles.tiles(message(more), passed, lost)));
const ids = (tiles) => tiles.map((tile) => tile.id);

test("the first tile goes by what the field is used for", () => {
  assert.deepStrictEqual(ids(draw({}).main), ["robot", "battery"]);
  assert.deepStrictEqual(ids(draw({practice: practice()}).main), ["robot", "practice", "battery"]);
  assert.deepStrictEqual(ids(draw({use: "practice", practice: practice()}).main), ["practice", "robot", "battery"]);
  assert.deepStrictEqual(ids(draw({use: "event", match: "Qualification 3"}).main), ["match"]);
});

test("what this Galaxia does not have is not there", () => {
  assert.deepStrictEqual(draw({}).other, []);
});

test("enabled is said only while the robot just said it", () => {
  const first = (more, passed, lost) => draw(more, passed, lost).main[0];
  assert.strictEqual(first({robot: robot({enabled: true})}).big, "Enabled");
  assert.strictEqual(first({robot: robot({enabled: true})}).tone, "care");
  assert.strictEqual(first({}).big, "Disabled");
  assert.strictEqual(first({}, 1800).big, "Disabled");
  for (const old of [first({}, 2500), first({robot: robot({age: 2.2})}), first({robot: robot({enabled: null})}),
    first({}, 0, true), first({robot: robot({resting: true})})]) {
    assert.strictEqual(old.big, "Not known");
    assert.strictEqual(old.tone, "unknown");
  }
  assert.strictEqual(draw({}, 2500).main[1].big, "Not known");
  assert.strictEqual(first({robot: robot({connected: false, battery: null})}).big, "Not connected");
});

test("the practice clock goes on between messages", () => {
  const clock = (more, passed) => draw({use: "practice", practice: practice(more)}, passed).main[0].big;
  assert.strictEqual(clock({}, 5000), "2:15");
  assert.strictEqual(clock({state: "running", remainingSec: 65}, 5000), "1:00");
  assert.strictEqual(clock({state: "running", remainingSec: 1}, 5000), "0:00");
  assert.strictEqual(clock({state: "countdown", startsAt: "2026-12-29T16:00:03Z"}, 1000), "0:02");
  assert.strictEqual(clock({state: "over", remainingSec: 9}, 0), "0:00");
});

test("a run in normal mode says that it is only a clock", () => {
  const lines = draw({use: "practice", practice: practice({robotsHeld: false})}).main[0].lines;
  assert.ok(lines.some((line) => line.text.startsWith("Only a clock")));
});

test("a drill says how far it is and where to drive to", () => {
  const tile = (drill, state = "running") =>
    draw({use: "practice", practice: practice({state, marks: 3, phase: "Drill", drill})}).main[0];
  const lines = (drill, state) => tile(drill, state).lines.map((line) => line.text);
  assert.deepStrictEqual(lines({count: 3, goal: 10, target: "Left loader", problem: ""}),
    ["Drive to Left loader", "3 of 10 done"]);
  assert.deepStrictEqual(lines({count: 3, goal: 0, target: "", problem: ""}), ["3 done"]);
  assert.deepStrictEqual(lines({count: 0, goal: 10, target: "", problem: "The sensor is quiet"}, "ready").slice(1),
    ["The sensor is quiet"]);
  assert.strictEqual(tile({count: 0, goal: 10, target: "", problem: "The sensor is quiet"}).tone, "look");
  const last = {endedAt: "2026-12-29T15:58:00Z", part: "Cycles", seconds: 120, stopped: false, marks: 14, minBattery: 0,
    scores: [{name: "Red", score: 4}], result: "14 cycles"};
  const drawn = draw({use: "practice", practice: practice({last})}).other[0];
  assert.strictEqual(drawn.big, "14 cycles");
  assert.ok(!drawn.lines.some((line) => line.text.includes("mark")));
});

test("what needs somebody is marked", () => {
  const other = draw({
    check: {lines: [{state: "bad", words: "Battery: 11.1 V"}], total: 9, wrong: 3, notKnown: 1},
    devices: {total: 6, quiet: ["Lamp"], more: 1}, computers: {letIn: 1, here: 1, waiting: 2},
  }).other;
  assert.deepStrictEqual(other.map((tile) => tile.tone), ["bad", "look", "look"]);
  assert.deepStrictEqual(other[0].lines.map((line) => line.text),
    ["Battery: 11.1 V", "and 2 more", "1 thing is not known"]);
  assert.strictEqual(other[1].big, "2 of 6 quiet");
  assert.strictEqual(other[2].lines[0].text, "2 computers wait to be let in");
});

test("a lost connection leaves nothing that looks like now", () => {
  const drawn = draw({practice: practice({state: "running"}), devices: {total: 1, quiet: [], more: 0}}, 9000, true);
  assert.deepStrictEqual(drawn.main.map((tile) => tile.big), ["Not known", "Not known", "Not known"]);
  assert.deepStrictEqual(drawn.other, []);
});

test("the cameras say whether they record, and which is in trouble", () => {
  const tile = (more) => draw({cameras: {state: "ready", records: false, cameras: 3, expected: 3, lines: [], more: 0,
    ...more}}).other[0];
  assert.strictEqual(tile({}).big, "Ready to record");
  assert.strictEqual(tile({}).tone, "");
  assert.strictEqual(tile({state: "recording", records: true}).big, "Recording");
  const wrong = tile({state: "wrong", records: true, cameras: 2, lines: [{state: "warn", words: "left is frozen"}]});
  assert.strictEqual(wrong.big, "Recording");
  assert.strictEqual(wrong.tone, "look");
  assert.deepStrictEqual(wrong.lines.map((line) => line.text), ["2 of 3 cameras", "left is frozen"]);
  assert.strictEqual(tile({state: "wrong"}).big, "Look at them");
  assert.strictEqual(tile({state: "silent"}).big, "Not recording");
  assert.deepStrictEqual(draw({cameras: null}).other, []);
});

// Run with: node --test static/js/practice_recordings_test.js
const assert = require("node:assert");
const fs = require("node:fs");
const path = require("node:path");
const test = require("node:test");
const vm = require("node:vm");

const context = {};
vm.runInNewContext(fs.readFileSync(path.join(__dirname, "practice_recordings.js"), "utf8") +
  "\nthis.PracticeRecordings = PracticeRecordings;", context);
const {during, text} = context.PracticeRecordings;

const run = {startedAt: "2026-12-29T10:00:00Z", seconds: 60, teams: {R1: 5987}, robotsHeld: false};
const recording = (id, started, seconds, more) =>
  ({id, team: 5987, started: "2026-12-29T" + started + "Z", seconds, goingOn: false, end: "disabled", batteryLow: 10.24, ...more});

test("a run has the recordings of its robots that were made while it ran", () => {
  const found = during(run, [
    recording("after", "10:01:00", 5),
    recording("second", "10:00:40", 90),
    recording("other team", "10:00:10", 5, {team: 254}),
    recording("enabled before the clock", "09:59:50", 20),
    recording("before", "09:59:00", 60),
  ]);
  assert.deepStrictEqual(Array.from(found, one => one.id), ["enabled before the clock", "second"]);
  assert.strictEqual(during(run, [recording("now", "09:50:00", 0, {goingOn: true})]).length, 1);
});

test("a recording speaks for the robot only where the field did not hear it", () => {
  assert.strictEqual(text(run, recording("a", "10:00:00", 30)), "Recording, lowest 10.2 V");
  assert.strictEqual(text(run, recording("a", "10:00:00", 30, {end: "lost", batteryLow: null})), "Recording, connection lost");
  assert.strictEqual(text(run, recording("a", "10:00:00", 90, {end: "lost"})), "Recording, lowest 10.2 V",
    "lost after the run");
  assert.strictEqual(text({...run, robotsHeld: true}, recording("a", "10:00:00", 30, {end: "lost"})), "Recording");
});

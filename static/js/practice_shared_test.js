// Run with: node --test static/js/practice_shared_test.js
const assert = require("node:assert");
const fs = require("node:fs");
const path = require("node:path");
const test = require("node:test");
const vm = require("node:vm");

const load = function (file, names) {
  const context = {moment: at => ({format: () => at.slice(0, 10)})};
  vm.runInNewContext(fs.readFileSync(path.join(__dirname, file), "utf8") + "\nthis.found = {" + names + "};", context);
  return context.found;
};
const {practiceClockText} = load("practice_shared.js", "practiceClockText");
const {PracticeChart} = load("practice_chart.js", "PracticeChart");
const message = more => ({state: "ready", drill: null, lastRun: null, remainingSec: 120, elapsedSec: 0, ...more});

test("the clock counts a part of the match down", () => {
  assert.strictEqual(practiceClockText(message({}), 5), "2:00");
  assert.strictEqual(practiceClockText(message({state: "running"}), 5), "1:55");
  assert.strictEqual(practiceClockText(message({state: "over"}), 5), "0:00");
});

test("the clock of a drill with a goal counts up and stays at the time it took", () => {
  const drill = {goal: 10};
  assert.strictEqual(practiceClockText(message({drill}), 5), "0:00");
  assert.strictEqual(practiceClockText(message({drill, state: "running", elapsedSec: 60}), 5.9), "1:05");
  assert.strictEqual(practiceClockText(message({drill, state: "over", lastRun: {seconds: 71, drill}}), 9), "1:11");
});

test("the last three seconds before the start are counted large", () => {
  const at = passed => practiceClockText(message({state: "countdown", startsInSec: 5}), passed);
  assert.deepStrictEqual([at(0), at(2), at(3.5), at(4.5), at(6)], ["2:00", "3", "2", "1", "1"]);
});

test("the chart's axis has few round numbers that take in every value", () => {
  for (const values of [[14, 9, 11], [3.27, 5.2], [7], [0], [0.64, 0.68], [100, 2]]) {
    const ticks = PracticeChart.ticks(values);
    assert.ok(ticks[0] <= Math.min(...values) && ticks.at(-1) >= Math.max(...values), values + ": " + ticks);
    assert.ok(ticks.length >= 2 && ticks.length <= 5, values + ": " + ticks);
  }
});

test("the chart names each day once and leaves out days without room", () => {
  const points = ["2026-12-01", "2026-12-01", "2026-12-02", "2026-12-05"].map(at => ({at}));
  const texts = room => Array.from(PracticeChart.days(points, index => index * 30, room), day => day.index);
  assert.deepStrictEqual(texts(20), [0, 2, 3]);
  assert.deepStrictEqual(texts(50), [0, 2]);
});

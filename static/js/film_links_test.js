// Run with: node --test static/js/film_links_test.js
const assert = require("node:assert");
const fs = require("node:fs");
const path = require("node:path");
const test = require("node:test");
const vm = require("node:vm");

const context = {};
vm.runInNewContext(fs.readFileSync(path.join(__dirname, "film_links.js"), "utf8") + "\nthis.FilmLinks = FilmLinks;", context);
const {doglog, filmAddress, find} = context.FilmLinks;

const recording = (id, more) => ({id, kind: "enable", cameras: ["left"], goingOn: false, robotData: true, ...more});
const view = {receivers: [
  {here: false, live: true, recordings: [recording("far", {robots: ["r1"]})]},
  {here: true, live: true, recordings: [recording("clip", {robots: ["r1"], kind: "clip"}),
    recording("near 1", {robots: ["r1", "r2"]}), recording("run", {run: 7})]},
]};

test("a film is found by the robot's recording and by the practice run", () => {
  assert.strictEqual(find(view, "robot", "r1").recording.id, "near 1", "here before elsewhere, whole before a clip");
  assert.strictEqual(find(view, "robot", "r2").recording.id, "near 1");
  assert.strictEqual(find(view, "run", 7).recording.id, "run");
  assert.strictEqual(find(view, "run", 0), null, "a recording of no run is not the film of one");
  assert.strictEqual(find(view, "robot", "r3"), null);
  assert.strictEqual(find(null, "robot", "r1"), null, "nothing was asked yet");
});

test("a film opens only on the computer that has it, and when it is finished", () => {
  const here = {here: true, live: true};
  const address = (receiver, more) => filmAddress({receiver, recording: recording("a b", more)});
  assert.strictEqual(address(here), "http://localhost:8791/recordings/review?id=a%20b");
  assert.strictEqual(address(here, {robotData: false}), "http://localhost:8791/#recording=a%20b");
  assert.strictEqual(address({here: false, live: true}), "");
  assert.strictEqual(address({here: true, live: false}), "");
  assert.strictEqual(address(here, {goingOn: true}), "");
  assert.strictEqual(address(here, {cameras: []}), "", "only the robot's values");
  assert.strictEqual(filmAddress(null), "");
});

test("what is said of DogLog", () => {
  const said = (run) => JSON.stringify(doglog({doglog: run}));
  assert.strictEqual(said(undefined), "null", "an older camera program");
  assert.strictEqual(said({state: "off"}), "null");
  assert.strictEqual(said({state: "of a newer program"}), "null");
  assert.strictEqual(said({state: "registered", link: "https://doglog.studio/runs/x"}),
    '{"link":"https://doglog.studio/runs/x"}');
  assert.match(said({state: "registered", run: "galaxia-a"}), /"In DogLog as galaxia-a"/);
  assert.match(said({state: "problem", problem: "The storage is full."}), /DogLog problem.*The storage is full/);
});

// Run with: node --test static/js/alliance_station_display_test.js
const assert = require("node:assert");
const fs = require("node:fs");
const path = require("node:path");
const test = require("node:test");
const vm = require("node:vm");

const context = {$: () => {}};
["match_timing.js", "alliance_station_display.js"].forEach((name) => {
  vm.runInNewContext(fs.readFileSync(path.join(__dirname, name), "utf8")
    .replace("const matchStates =", "var matchStates ="), context);
});

const green = {Light: "green", Items: []};
const red = (Name, Detail) => ({Light: "red", Items: [{Name, Ok: false, Detail}]});
const off = {Light: "off", Items: []};

// Builds a status with teams 101 in R1, 102 in R2 and so on where there is a check.
const message = (checks, changes = {}, conditions = []) => {
  const status = {MatchState: changes.MatchState || 0, StationChecks: checks, StartMatchConditions: conditions,
    AllianceStations: {}};
  Object.keys(checks).forEach((id, i) => { status.AllianceStations[id] = {Team: {Id: 101 + i}}; });
  Object.assign(status.AllianceStations.R1, changes.R1);
  const result = context.stationMessage(status, "R1");
  return [result.text, result.ready];
};

test("the station screen says what the drive team waits for", () => {
  assert.deepStrictEqual(message({R1: green, B1: green}), ["Ready. The match can start", true]);
  assert.deepStrictEqual(message({R1: green, B1: green}, {}, ["the start button was not pressed"]),
    ["Ready. Waiting for the field", true]);
  assert.deepStrictEqual(message({R1: green, R2: red("Robot", "not linked"), B1: green}),
    ["Ready. Waiting for 102", true]);
  assert.deepStrictEqual(message({R1: green, R2: red("Robot", ""), B1: red("Robot", ""), B2: red("Robot", "")}),
    ["Ready. Waiting for 102, 103 and 104", true]);
});

test("the station screen says what the drive team can do", () => {
  assert.deepStrictEqual(message({R1: red("Driver station", "not connected")}), ["Connect the driver station", false]);
  assert.deepStrictEqual(message({R1: red("Battery", "11.2 V, needs 12.0 V")}),
    ["Change the battery: 11.2 V, needs 12.0 V", false]);
  assert.match(message({R1: green}, {R1: {EStop: true}})[0], /Emergency stop is on/);
  assert.match(message({R1: off}, {R1: {Bypass: true}})[0], /Not in this match/);
  assert.strictEqual(message({R1: off}, {R1: {Team: null}})[0], "No team in this station");
  assert.match(message({R1: green}, {MatchState: 3})[0], /Match over/);
  assert.strictEqual(message({R1: green}, {MatchState: 2})[0], "");
});

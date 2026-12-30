// A recording's films, what the FMS logged of the robots, and what the robot told of itself, on one time line; and a
// second recording beside it. A click on a graph brings the films to that moment.
//
// The page's time is in seconds since the start of the first recording. The second one has its own, which is the page's and
// what lines the two up. robots.json and robot.json say where each log begins in its recording.

import { evening } from "/recordings/timeline.js";
import { getJSON, leaveDriverStationKeys, noFilm, send } from "/static/common.js";
import { showTiming } from "/static/timing.js";

const $ = id => document.getElementById(id);
const minutes = at => `${at < 0 ? "-" : ""}${Math.floor(Math.abs(at) / 60)}:${String(Math.floor(Math.abs(at) % 60)).padStart(2, "0")}`;
const exact = at => `${minutes(at)}.${Math.floor(Math.abs(at) * 10 % 10)}`;

// Everything given as a child is text or an element, never markup: names come from other computers.
function make(tag, properties = {}, ...children) {
  const element = document.createElement(tag);
  for (const [key, value] of Object.entries(properties)) {
    if (key in element) element[key] = value; else element.setAttribute(key, value);
  }
  element.append(...children);
  return element;
}

function draw(tag, attributes = {}, text = "") {
  const element = document.createElementNS("http://www.w3.org/2000/svg", tag);
  for (const [key, value] of Object.entries(attributes)) element.setAttribute(key, value);
  element.textContent = text;
  return element;
}

const STATES = {
  estop: { name: "Emergency stop", fill: "var(--red)" },
  astop: { name: "Autonomous stop", fill: "var(--amber)" },
  gone: { name: "Not connected", fill: "url(#gone)", key: "repeating-linear-gradient(45deg, #a3b4bc 0 2px, #0b1013 2px 5px)" },
  enabled: { name: "Enabled", fill: "var(--green)" },
  ds: { name: "Disabled at the driver station", fill: "#b79cf0" },
  off: { name: "Disabled", fill: "#3d4f58" },
};

function stateOf({ connected, enabled, dsEnabled, eStop, aStop }, i) {
  if (eStop[i]) return "estop";
  if (aStop[i]) return "astop";
  if (!connected[i]) return "gone";
  if (!enabled[i]) return "off";
  return dsEnabled[i] === false ? "ds" : "enabled";
}

const MODES = { auto: "Autonomous", teleop: "Driving", test: "Test", disabled: "Disabled" };
const SAMPLE = 0.5;       // Seconds between two samples of a match log.
const HOLE = 3 * SAMPLE;  // With more than this between two samples there is no line from one to the other.
const BEFORE = 2;         // A moment is shown from a little earlier, to see how it came to it.
const PICTURE = 1 / 30;
const MOST_SENSOR_MOMENTS = 60;
const MOST_ROWS = 14;
const SHORTEST_VIEW = 2;
const LONGEST_CLIP = 600;

// What the FMS logs of every robot in a match.
const GRAPHS = [
  { id: "battery", name: "Battery", unit: "V", digits: 1, range: (low, high) => [Math.min(5, Math.floor(low)), Math.max(13, Math.ceil(high))] },
  { id: "tripMs", name: "Trip time", unit: "ms", digits: 0, range: (low, high) => [0, Math.max(20, Math.ceil(high / 10) * 10)] },
  { id: "lost", name: "Lost packets", unit: "", digits: 0, bars: true, range: (low, high) => [0, Math.max(5, high)] },
];

const isBattery = name => name === "/sys/battery" || /(^|\/)batteryvoltage$/i.test(name);

let list = [], listed = {}, first = null, second = null, chosen = null;
let at = 0, last = 0, playing = false, speed = 1, opening = 0, moments = [];
let logShift = 0;        // By how much somebody slid an opened log against the films.
let view = [0, 1];       // What the time line shows.
let clip = [null, null];
let cells = [];          // What has to be written again as the time goes: functions.
let shownNames = kept(); // The robot's values that somebody chose to see; null for the usual ones.

function kept() {
  try { return JSON.parse(localStorage.getItem("replay.values")); } catch { return null; }
}

function keepNames(names) {
  shownNames = names;
  try { localStorage.setItem("replay.values", JSON.stringify(names)); } catch { }
}

const x = time => (time - view[0]) / (view[1] - view[0]) * 100;
const wide = seconds => seconds / (view[1] - view[0]) * 100;
const sides = () => second ? [first, second] : [first];

function say(...lines) {
  const text = lines.filter(Boolean).join(" ");
  $("message").textContent = text;
  $("message").hidden = !text;
}

// ---- Choosing a recording

const title = one => [one.match, one.run?.part, one.run?.driver].filter(Boolean).join(", ") +
  `, ${new Date(one.started).toLocaleString([], { dateStyle: "short", timeStyle: one.kind === "enable" ? "medium" : "short" })}`;

// One recording with all that belongs to it. shift is what to add to its own time for the page's.
class Side {
  constructor(recording, values = "") {
    this.recording = recording;
    this.values = values; // Where the robot's values are, when they are from a log file that somebody opened.
    this.robots = [];  // From the FMS's match logs.
    this.kept = [];    // From the robot itself.
    this.films = [];
    this.places = [];
    this.shift = 0;
    this.risk = 0;
    this.notes = [];
  }

  async read() {
    const get = async file => {
      try { return await getJSON(`/recordings/${encodeURIComponent(this.recording.id)}/${file}`, 20000); } catch { return null; }
    };
    const { robot_log: hasLog, alliances } = this.recording, hasData = this.values || this.recording.robot_data;
    const [logs, values] = await Promise.all([hasLog ? get("robots.json") : null,
      this.values ? getJSON(this.values, 20000).catch(() => null) : hasData ? get("robot.json") : null]);
    this.notes = [];
    if (hasLog && !logs || hasData && !values) this.notes.push("The robots' data of this recording could not be read.");
    if (logs?.clock_unknown || values?.clock_unknown) this.notes.push("The clocks of the FMS's computer and this one were compared only after this was recorded. If one was set in between, the graphs are off by as much against the film.");
    this.risk = logs?.brownout_risk_volts || 0;
    // A long recording can have several matches, and a robot can be in more than one.
    const byTeam = new Map();
    for (const { team, starts_at, samples, report, station } of logs?.robots || []) {
      if (!byTeam.has(team)) byTeam.set(team, { team, station, plays: [] });
      byTeam.get(team).plays.push({ start: starts_at, samples, report, times: samples.time.map(time => time + starts_at) });
    }
    this.robots = [...byTeam.values()];
    const allianceOf = robot => alliances.findIndex(({ teams }) => teams.includes(robot.team));
    for (const robot of this.robots) robot.color = alliances[allianceOf(robot)]?.color || "";
    this.robots.sort((a, b) => allianceOf(a) - allianceOf(b));
    this.kept = values?.recordings || [];
    if (this.values) {
      for (const one of this.kept) one.starts_at += logShift;
      // A log has everything, so what somebody chose another time is likely to be in it.
      const names = this.names();
      await Promise.all((shownNames || []).slice(0, MOST_ROWS).filter(name => names.has(name)).map(name => this.fetch(name).catch(() => {})));
    }
    // In normal mode the driver stations are not linked to the FMS, and its log knows less than the robot itself.
    const told = this.kept.length || this.recording.run;
    if (told && !this.robots.some(({ plays }) => plays.some(({ samples }) => samples.connected.some(Boolean)))) this.robots = [];
    this.nameSensors();
  }

  // The field's sensors tell 0 and 1 where the robot has true and false.
  nameSensors() {
    for (const [name, kind] of this.names()) {
      if (kind !== "number" || !name.startsWith("/Field/")) continue;
      const own = this.kept.flatMap(({ series }) => series.filter(series => series.name === name));
      if (!own.length || !own.every(({ values }) => values.every(value => value === 0 || value === 1))) continue;
      for (const one of own) Object.assign(one, { kind: "flag", values: one.values.map(Boolean) });
      for (const { names } of this.kept) for (const one of names) if (one.name === name) one.kind = "flag";
    }
  }

  // The FMS's log of a robot in this recording: the same team's, or the only one's.
  robot(team) {
    return this.robots.find(robot => robot.team === team) || (this.robots.length === 1 ? this.robots[0] : null);
  }

  names() {
    const found = new Map();
    for (const { names } of this.kept) for (const { name, kind } of names) found.set(name, kind);
    return found;
  }

  // One of the robot's values as [{ times, values, until }], one for each time it was enabled, in this recording's time.
  parts(name) {
    return this.kept.flatMap(({ starts_at: starts, about, series }) => {
      const one = series.find(series => series.name === name);
      return one ? [{ times: one.times.map(time => time + starts), values: one.values, until: starts + about.seconds, cut: one.cut }] : [];
    });
  }

  // Gets a value that is not beside the film yet. The FMS has it, as long as it keeps the robot's recording.
  async fetch(name) {
    for (const robot of this.kept) {
      if (robot.series.some(series => series.name === name) || !robot.names.some(one => one.name === name)) continue;
      const query = new URLSearchParams({ robot: robot.id, name });
      const from = this.values ? this.values.replace(/robot\.json$/, "") : `/recordings/${encodeURIComponent(this.recording.id)}/`;
      robot.series.push(await getJSON(`${from}value?${query}`, 40000));
    }
    this.nameSensors();
  }

  // Moments by which two recordings can be lined up.
  anchors() {
    const found = new Map();
    const add = (name, time) => { if (!found.has(name)) found.set(name, time); };
    for (const { kind, text, at } of this.recording.marks) if (kind === "phase") add(text, at);
    for (const { starts_at: starts, about } of this.kept) {
      for (const { mode, at } of about.modes || []) if (mode !== "disabled") add(MODES[mode] || mode, starts + at);
    }
    add("the start of the film", 0);
    return found;
  }

  moments() {
    const found = this.recording.marks.map(({ at, kind, text }) => ({ at, kind, text }));
    const { run } = this.recording;
    for (const [i, mark] of (run?.marks || []).entries()) found.push({ at: run.starts_at + mark, kind: "marked", text: `Mark ${i + 1} of the run` });
    let sensors = 0;
    for (const { starts_at: starts, about, series } of this.kept) {
      for (const { at, text, by } of about.marks || []) found.push({ at: starts + at, kind: "marked", text: (text || "Marked") + (by ? `, ${by}` : "") });
      for (const { at, text, level } of about.alerts || []) found.push({ at: starts + at, kind: level === "error" ? "foul" : "marked", text });
      for (const { at, name } of about.limits || []) found.push({ at: starts + at, kind: "marked", text: `Limit: ${name}` });
      for (const { name, kind, times, values } of series) {
        if (!name.startsWith("/Field/")) continue;
        const device = name.slice(0, name.lastIndexOf("/") + 1);
        // A counter that only goes up, unless the same device has a sensor that tells the same moments.
        const counts = kind === "number" && values.every((value, i) => Number.isInteger(value) && (!i || value >= values[i - 1])) &&
          !series.some(other => other.kind === "flag" && other.name.startsWith(device));
        if (kind !== "flag" && !counts) continue;
        for (let i = 1; i < values.length && sensors < MOST_SENSOR_MOMENTS; i++) {
          if (!(values[i] > values[i - 1])) continue;
          found.push({ at: starts + times[i], kind: "own", text: name.slice(7) + (counts ? `: ${values[i]}` : "") });
          sensors++;
        }
      }
    }
    return found.filter(({ at }) => at >= -1 && at <= this.recording.seconds + 1);
  }
}

const same = (a, b) => a.id === b.id && a.robot_log === b.robot_log && a.robot_data === b.robot_data &&
  JSON.stringify(a.marks) === JSON.stringify(b.marks);

async function refresh() {
  try {
    listed = await getJSON("/recordings.json", 5000);
  } catch {
    if (!first) say("The camera program on this computer does not answer.");
    return;
  }
  list = listed.recordings;
  const done = list.filter(one => !one.going_on);
  const told = JSON.stringify(done.map(one => [title(one), one.id, one.kept]));
  if (told !== refresh.told) {
    refresh.told = told;
    const options = () => done.map(one => make("option", { value: one.id }, (one.kept ? "★ " : "") + title(one)));
    $("which").replaceChildren(...options());
    $("with").replaceChildren(make("option", { value: "" }, "no other"), ...options());
    $("which").value = first?.recording.id ?? "";
    $("with").value = second?.recording.id ?? "";
  }
  if (!first) return openAsked(done);
  // The robots' data comes some seconds after the end. The films go on meanwhile.
  for (const side of sides()) {
    const now = done.find(one => one.id === side.recording.id);
    if (!now) continue;
    if (side === first) showKept(now);
    if (same(now, side.recording)) continue;
    const mine = opening;
    side.recording = now;
    await side.read();
    if (mine !== opening) return;
    if (second) { showAnchors(); lineUp(); }
    prepare();
  }
}

// Opens what the address asks for: ?id=, or ?run= (a practice run) or ?robot= (a recording of the FMS's robot page).
async function openAsked(done) {
  const asked = new URLSearchParams(location.search), id = asked.get("id"), run = asked.get("run"), robot = asked.get("robot");
  const fits = one => id ? one.id === id : run ? String(one.run?.id) === run : (one.robots || []).includes(robot);
  const wanted = id || run || robot;
  const values = asked.get("values") || "";
  if (values.startsWith("/recordings/open/")) return openLog(done.find(one => one.id === id), values, asked);
  const one = wanted ? done.find(one => fits(one) && one.kind !== "clip") || done.find(fits) :
    done.find(one => one.robot_data || one.robot_log) || done[0];
  if (one) {
    const beside = asked.get("with"); // Like the first one: its id, or the number of a practice run.
    await open(one, beside && done.find(other => other.id === beside || String(other.run?.id) === beside && other.kind !== "clip"));
    if (asked.has("at") && Number.isFinite(Number(asked.get("at")))) seek(Number(asked.get("at")));
    return;
  }
  say(!wanted ? "Nothing has been recorded yet." : list.some(one => one.going_on) ?
    "This one is still being recorded. It opens here when it has ended." :
    "There is no such recording on this computer. Choose another one.");
  if (wanted) $("which").value = "";
}

// The values of a log file beside a recording, or alone. The page /recordings/open has this one in a frame.
async function openLog(one, values, asked) {
  logShift = Number(asked.get("shift")) || 0;
  $("which").hidden = $("with").parentElement.hidden = true;
  if (!one) {
    const log = await getJSON(values, 20000).catch(() => null);
    if (!log) return say("This log is not open any more. Choose the file again.");
    one = { id: "", kind: "hand", match: log.title, started: Date.now(), seconds: log.seconds, cameras: [], marks: [], alliances: [] };
  }
  await open(one, null, values);
  if (Number.isFinite(Number(asked.get("at")))) seek(Number(asked.get("at")));
}

addEventListener("log-moved", ({ detail }) => {
  if (!first?.values) return;
  for (const one of first.kept) one.starts_at += detail.shift - logShift;
  logShift = detail.shift;
  show();
});

async function open(one, other = null, values = "") {
  const mine = ++opening;
  pause();
  for (const side of first ? sides() : []) for (const { video } of side.films) { video.removeAttribute("src"); video.load(); }
  first = new Side(one, values);
  second = other && other.id !== one.id ? new Side(other) : null;
  chosen = null;
  clip = [null, null];
  $("which").value = one.id;
  $("with").value = second?.recording.id ?? "";
  const address = new URLSearchParams({ id: one.id });
  if (second) address.set("with", other.id);
  if (!values) history.replaceState(null, "", "?" + address);
  document.title = `${one.match}: replay`;
  $("main").hidden = $("line").hidden = false;
  showKept(one);
  at = 0;
  await Promise.all(sides().map(side => side.read()));
  if (mine !== opening) return; // Another recording was chosen in the meantime.
  showAnchors();
  lineUp();
  showFilms();
  prepare();
  // The cameras' films can begin a little later than the recording, and each at its own time. One that came much later is not waited for.
  const begins = Math.max(0, ...first.films.map(film => film.starts).filter(starts => starts < 3));
  at = begins && begins + 0.01;
  settle();
}

function showKept({ id, kept, kind, robots }) {
  $("keep").setAttribute("aria-pressed", !!kept);
  $("keep").textContent = kept ? "★ Kept" : "Keep";
  $("keep").hidden = kind === "clip" || kind === "hand"; // These stay anyway.
  $("save-log").hidden = !robots?.length || !!first.values;
  $("show-folder").hidden = !id;
}

// ---- Two recordings on one time line

function showAnchors() {
  $("align-label").hidden = $("camera-label").hidden = !second;
  if (!second) return;
  const own = first.anchors(), other = second.anchors(), before = $("align").value;
  const common = [...own.keys()].filter(name => other.has(name));
  $("align").replaceChildren(...common.map(name => make("option", { value: name }, name)));
  if (common.includes(before)) $("align").value = before;
}

function lineUp() {
  if (second) second.shift = first.anchors().get($("align").value) - second.anchors().get($("align").value);
  const from = Math.min(0, ...sides().map(side => side.shift));
  view = [from, Math.max(...sides().map(side => side.shift + side.recording.seconds), from + 1)];
}

const whole = () => [Math.min(...sides().map(side => side.shift)), Math.max(...sides().map(side => side.shift + side.recording.seconds))];

// ---- What is measured

// The place of the last of some times that is not after a moment; -1 before the first.
function placeAt(times, time) {
  let low = -1, high = times.length - 1;
  while (low < high) {
    const middle = (low + high + 1) >> 1;
    if (times[middle] <= time) low = middle; else high = middle - 1;
  }
  return low;
}

// The sample of a robot at a moment: its play and its place there, or null when no match ran.
function sampleAt(robot, time) {
  for (const play of robot?.plays || []) {
    const { times } = play;
    if (!times.length || time < times[0] - SAMPLE || time > times.at(-1) + SAMPLE) continue;
    return { play, i: Math.max(placeAt(times, time), 0) };
  }
  return null;
}

const stateAt = (robot, time) => {
  const found = sampleAt(robot, time);
  return found ? STATES[stateOf(found.play.samples, found.i)].name : "No match";
};

function loggedAt(robot, graph, time) {
  const found = sampleAt(robot, time), value = found?.play.samples[graph.id][found.i];
  return value == null ? "–" : `${value.toFixed(graph.digits)}${graph.unit && " " + graph.unit}`;
}

function numberText(value) {
  if (typeof value === "boolean") return value ? "On" : "Off";
  if (typeof value !== "number") return "–";
  const size = Math.abs(value);
  return Number.isInteger(value) && size < 1e6 ? String(value) : value.toFixed(size >= 100 ? 1 : size >= 1 ? 2 : 3);
}

// A value holds until the robot says another one, and no longer than the robot's recording.
function valueAt(side, name, time) {
  for (const { times, values, until } of side.parts(name)) {
    if (time > until) continue;
    const i = placeAt(times, time);
    if (i >= 0) return values[i];
  }
  return null;
}

function modeAt(side, time) {
  for (const { starts_at: starts, about } of side.kept) {
    if (time < starts || time > starts + about.seconds) continue;
    const now = (about.modes || []).findLast(({ at }) => starts + at <= time);
    if (now) return MODES[now.mode] || now.mode;
  }
  return "Not known";
}

function extreme(robot, id, better) {
  let best = null;
  for (const { samples, times } of robot.plays) {
    samples[id].forEach((value, i) => {
      if (value != null && (!best || better(value, best.value))) best = { value, at: times[i] };
    });
  }
  return best;
}

// The names of the robot's values that have a row.
function rowNames() {
  const all = first.names();
  for (const [name, kind] of second?.names() || []) if (!all.has(name)) all.set(name, kind);
  if (shownNames) {
    const wanted = shownNames.filter(name => all.has(name));
    if (wanted.length || !shownNames.length) return wanted.map(name => [name, all.get(name)]);
  }
  const has = new Set(sides().flatMap(side => side.kept.flatMap(({ series }) => series.map(one => one.name))));
  const there = [...all].filter(([name]) => has.has(name));
  const changes = name => sides().some(side => side.parts(name).some(({ values }) => values.some(value => value !== values[0])));
  const battery = first.robots.length ? [] : there.filter(([name]) => isBattery(name)).slice(0, 1);
  const own = there.filter(([name]) => !isBattery(name) && !name.startsWith("/Field/")).slice(0, 4);
  const field = there.filter(([name]) => name.startsWith("/Field/") && changes(name)).slice(0, 6);
  return [...battery, ...own, ...field];
}

// ---- Drawing

function prepare() {
  const { recording } = first;
  if (!first.robots.includes(chosen)) {
    const trouble = robot => Math.max(...robot.plays.map(({ report }) => ["good", "watch", "poor"].indexOf(report.verdict)));
    chosen = first.robots.reduce((worst, robot) => !worst || trouble(robot) > trouble(worst) ? robot : worst, null);
  }
  const missing = first.kept.length ? "" : first.robots.length && listed.values_problem ? listed.values_problem :
    first.robots.length ? "" : recording.asked ? "The FMS knows nothing of a robot at the time of this recording." :
      listed.values_problem || "There is no robot data yet. The FMS gives it some seconds after the end.";
  say(...first.notes, ...(second?.notes || []), missing);
  // Nobody has to count points in a practice run.
  const scored = !recording.run || recording.alliances.some(({ score }) => score);
  $("sides").replaceChildren(...recording.alliances.filter(({ teams }) => scored || teams.length).flatMap(({ name, color, score, teams }) => {
    const side = make("span", { className: "side" }, [name, ...(teams.length ? [teams.join(", ")] : [])].join(" ") + (scored ? `: ${score}` : ""));
    side.style.setProperty("--side", color);
    return [side, "  "];
  }));
  const names = [...first.names().keys(), ...(second?.names().keys() || [])];
  $("add").hidden = !names.length;
  $("names").replaceChildren(...[...new Set(names)].map(name => make("option", { value: name })));
  show();
}

function show() {
  cells = [];
  showAbout();
  showRows();
  settle();
}

function showAbout() {
  const parts = [], { run } = first.recording;
  moments = first.moments();
  if (run) {
    parts.push(make("div", {}, make("h2", {}, run.part || "Practice"), ...(run.driver ? [make("p", {}, `Driver: ${run.driver}`)] : []),
      ...(run.note ? [make("p", { className: "quiet" }, run.note)] : [])));
  }
  if (chosen) {
    const verdicts = { good: "Good connection", watch: "Worth a look", poor: "Problems" };
    const findings = chosen.plays.flatMap(({ report }) => report.findings);
    parts.push(make("div", {}, make("h2", {}, `Team ${chosen.team}`),
      make("p", {}, chosen.plays.map(({ report }) => verdicts[report.verdict]).join(", "))));
    if (findings.length) parts.push(make("ul", {}, ...findings.map(finding => make("li", {}, finding))));
    const low = extreme(chosen, "battery", (a, b) => a < b), slow = extreme(chosen, "tripMs", (a, b) => a > b), lost = extreme(chosen, "lost", (a, b) => a > b);
    if (low) moments.push({ ...low, kind: "own", text: `Lowest battery, ${low.value.toFixed(1)} V` });
    if (slow?.value) moments.push({ ...slow, kind: "own", text: `Slowest trip, ${slow.value} ms` });
    if (lost?.value) moments.push({ ...lost, kind: "own", text: `Most lost packets, ${lost.value}` });
  } else {
    const battery = [...first.names().keys()].find(isBattery);
    let low = null;
    for (const { times, values } of battery ? first.parts(battery) : []) {
      values.forEach((value, i) => {
        if (typeof value !== "number" || times[i] < 0 || times[i] > first.recording.seconds) return;
        if (!low || value < low.value) low = { value, at: times[i] };
      });
    }
    if (low) moments.push({ ...low, kind: "own", text: `Lowest battery, ${low.value.toFixed(1)} V` });
  }
  const codes = [...new Set(first.kept.map(({ about }) => about.code).filter(Boolean)
    .map(({ version, branch }) => [version && String(version).slice(0, 8), branch].filter(Boolean).join(", ")).filter(Boolean))];
  if (codes.length) parts.push(make("p", { className: "quiet" }, `The code says it is ${codes.join("; ")}`));
  moments.sort((a, b) => a.at - b.at);
  if (moments.length) {
    parts.push(make("div", { className: "moments" }, ...moments.map(moment =>
      make("button", { className: moment.kind, onclick: () => seek(startOf(moment)) }, make("span", {}, minutes(moment.at)), moment.text))));
  }
  if (!parts.length) parts.push(make("p", { className: "quiet" }, "Nothing was marked."));
  $("about").replaceChildren(...parts);
}

const startOf = ({ kind, at }) => Math.max(kind === "phase" ? at : at - BEFORE, 0);

// A row's drawing is 100 wide whatever the window's width is; only what must not be stretched is placed in percent.
function row(label, height) {
  const drawing = draw("svg", { height, "aria-hidden": "true" });
  return { element: make("div", { className: "row" }, label, drawing), drawing };
}

function band(drawing, from, until, attributes, text = "") {
  if (until < view[0] || from > view[1]) return;
  const box = draw("svg", { x: `${x(from)}%`, width: `${Math.max(wide(until - from), 0.15)}%`, height: attributes.height + (attributes.y || 0) });
  box.append(draw("rect", { width: "100%", ...attributes }));
  if (text) box.append(draw("text", { x: 7, y: attributes.height - 6, class: "name" }, text));
  drawing.append(box);
}

const BOX = { height: 20, rx: 4, fill: "#29363d", stroke: "#151e23", "stroke-width": 2 };

function phaseRow(side, label, height) {
  const { element, drawing } = row(label, height), { marks, seconds } = side.recording, { shift } = side;
  const phases = marks.filter(({ kind }) => kind === "phase" || kind === "end");
  phases.forEach((mark, i) => {
    if (mark.kind !== "end") band(drawing, mark.at + shift, (phases[i + 1]?.at ?? seconds) + shift, BOX, mark.text);
  });
  return { element, drawing };
}

function path(points, y) {
  let text = "", before = null;
  for (const [time, value] of points) {
    if (value == null) { before = null; continue; }
    text += `${before == null ? "M" : "L"}${x(time).toFixed(3)} ${y(value).toFixed(1)}`;
    before = value;
  }
  return text;
}

// A graph with lines [{ points: [[time, value]], className }], in the page's time. A point without a value is a hole.
function graphRow(label, lines, [low, high], { unit = "", bars = [], risk = 0, height = 74 } = {}) {
  const y = value => 8 + (height - 16) * (1 - (value - low) / (high - low));
  const { element, drawing } = row(label, height);
  for (const tick of [low, high]) drawing.append(draw("line", { x1: 0, x2: "100%", y1: y(tick), y2: y(tick), class: "grid" }));
  const risky = risk > 0 && risk > low && risk < high;
  if (risky) drawing.append(draw("line", { x1: 0, x2: "100%", y1: y(risk), y2: y(risk), class: "low" }));
  for (const [time, value] of bars) drawing.append(draw("rect", { x: `${x(time - SAMPLE)}%`, width: `${wide(SAMPLE)}%`, y: y(value), height: y(0) - y(value), class: "bar" }));
  const inside = draw("svg", { width: "100%", height, viewBox: `0 0 100 ${height}`, preserveAspectRatio: "none" });
  for (const { points, className } of lines) {
    const d = path(points, y);
    if (d) inside.append(draw("path", { d, class: className, "vector-effect": "non-scaling-stroke" }));
  }
  drawing.append(inside);
  // The numbers last, over the lines.
  for (const tick of [low, high]) drawing.append(draw("text", { x: 3, y: y(tick) + (tick === low ? -3 : 11) }, `${numberText(tick)}${unit && " " + unit}`));
  if (risky) drawing.append(draw("text", { x: "100%", dx: -4, y: y(risk) - 3, "text-anchor": "end" }, `Below ${risk} V it can brown out`));
  return element;
}

// The points of a log, with a hole where samples are missing.
function logged(robot, id, shift) {
  const points = [];
  for (const { samples, times } of robot?.plays || []) {
    points.push([0, null]);
    samples[id].forEach((value, i) => {
      if (i && times[i] - times[i - 1] >= HOLE) points.push([0, null]);
      if (value != null) points.push([times[i] + shift, value]);
    });
  }
  return points;
}

// The points of one of the robot's values: it holds until the next one, so the line goes in steps.
function told(side, name) {
  const points = [];
  for (const { times, values, until, cut } of side.parts(name)) {
    points.push([0, null]);
    times.forEach((time, i) => {
      const next = times[i + 1] ?? (cut ? time : until);
      if (next + side.shift < view[0] || time + side.shift > view[1]) return;
      points.push([time + side.shift, values[i]]);
      if (next - time > 0.05) points.push([next + side.shift, values[i]]);
    });
  }
  return points;
}

function niceRange(points, name) {
  const values = points.map(([, value]) => value).filter(value => typeof value === "number");
  if (!values.length) return [0, 1];
  let low = values.reduce((a, b) => Math.min(a, b)), high = values.reduce((a, b) => Math.max(a, b));
  if (isBattery(name)) return [Math.min(5, Math.floor(low)), Math.max(13, Math.ceil(high))];
  if (high === low) { low -= 1; high += 1; }
  const step = 10 ** Math.floor(Math.log10(high - low)) / 2;
  return [Math.floor(low / step) * step, Math.ceil(high / step) * step];
}

function nowCells(texts) {
  return texts.map(text => {
    const cell = make("b");
    cells.push(() => { cell.textContent = text(); });
    return cell;
  });
}

function showRows() {
  const rows = [], states = new Set(), small = text => make("span", {}, make("small", {}, text));

  const top = phaseRow(first, small(first.recording.run ? "Run" : first.recording.kind === "match" ? "Match" : "Recording"), 34);
  for (const { at, kind } of moments) {
    if (kind === "phase" || kind === "end") continue;
    const place = draw("svg", { x: `${x(at)}%`, y: 21, overflow: "visible" });
    place.append(kind === "foul" ? draw("path", { d: "M0 1 L5 11 L-5 11 Z", fill: "var(--red)" }) :
      kind === "marked" ? draw("path", { d: "M0 0 L6 6 L0 12 L-6 6 Z", fill: "var(--amber)" }) :
        draw("circle", { cy: 6, r: kind === "score" ? 2.5 : 4, fill: kind === "score" ? "#c3cbdb" : "none", stroke: "#c3cbdb" }));
    top.drawing.append(place);
  }
  rows.push(top.element);
  if (second) rows.push(phaseRow(second, small("The second one"), 22).element);

  for (const robot of first.robots) {
    const now = make("small");
    cells.push(() => { now.textContent = stateAt(robot, at); });
    const button = make("button", { className: "robot", onclick: () => { chosen = robot; show(); }, title: "Show this robot in the graphs" }, make("i"), String(robot.team), now);
    button.setAttribute("aria-pressed", robot === chosen);
    if (robot.color) button.style.setProperty("--side", robot.color);
    const { element, drawing } = row(button, 22);
    for (const { samples, times } of robot.plays) {
      for (let i = 0, from = 0; i < times.length; i++) {
        const state = stateOf(samples, from);
        if (i + 1 < times.length && stateOf(samples, i + 1) === state && times[i + 1] - times[i] < HOLE) continue;
        const until = i + 1 < times.length && times[i + 1] - times[i] < HOLE ? times[i + 1] : times[i] + SAMPLE;
        drawing.append(draw("rect", { x: `${x(times[from])}%`, width: `${wide(until - times[from])}%`, y: 5, height: 12, fill: STATES[state].fill }));
        states.add(state);
        from = i + 1;
      }
    }
    rows.push(element);
  }
  for (const side of sides()) {
    if (!side.kept.length) continue;
    const now = make("small");
    cells.push(() => { now.textContent = modeAt(side, at - side.shift); });
    const { element, drawing } = row(make("span", {}, make("small", {}, side === first ? "The robot says: " : "The second one: "), now), 24);
    for (const { starts_at: starts, about } of side.kept) {
      (about.modes || []).forEach(({ mode, at }, i, all) => {
        if (mode === "disabled") return;
        band(drawing, starts + at + side.shift, starts + (all[i + 1]?.at ?? about.seconds) + side.shift,
          { ...BOX, fill: side === first ? "var(--brand-soft)" : "#4a2f22" }, MODES[mode] || mode);
      });
    }
    rows.push(element);
  }

  const other = chosen && second?.robot(chosen.team);
  for (const graph of first.robots.length ? GRAPHS : []) {
    const lines = graph.bars ? [] : [...first.robots.filter(robot => robot !== chosen).map(robot => ({ points: logged(robot, graph.id, 0), className: "others" })),
      { points: logged(other, graph.id, second?.shift ?? 0), className: "second" }, { points: logged(chosen, graph.id, 0), className: "chosen" }];
    const bars = graph.bars ? logged(chosen, graph.id, 0).filter(([, value]) => value > 0) : [];
    const values = [...lines.flatMap(({ points }) => points), ...(graph.bars ? logged(chosen, graph.id, 0) : [])].map(([, value]) => value).filter(value => value != null);
    if (!values.length) continue;
    const range = graph.range(values.reduce((a, b) => Math.min(a, b)), values.reduce((a, b) => Math.max(a, b)));
    const now = nowCells([() => loggedAt(chosen, graph, at), ...(other ? [() => loggedAt(other, graph, at - second.shift)] : [])]);
    rows.push(graphRow(make("div", { className: "value" }, make("span", {}, graph.name), make("div", {}, ...now)), lines, range,
      { unit: graph.unit, bars, risk: graph.id === "battery" ? first.risk : 0 }));
  }

  const names = rowNames();
  for (const [name, kind] of names) {
    const now = nowCells(sides().map(side => () => numberText(valueAt(side, name, at - side.shift))));
    const remove = make("button", { title: "Take this row away", ariaLabel: `Take ${name} away`, onclick: () => { keepNames(names.map(([name]) => name).filter(one => one !== name)); show(); } }, "×");
    // Read from its end where it is too long: the start is the same for many. The mark keeps the slash in its place.
    const label = make("div", { className: "value", title: name }, make("span", {}, "\u200e" + name.replace(/^\//, "")), remove, make("div", {}, ...now));
    if (kind === "flag") {
      const { element, drawing } = row(label, 40);
      sides().forEach((side, i) => {
        for (const { times, values, until, cut } of side.parts(name)) {
          band(drawing, times[0] + side.shift, until + side.shift, { y: 9 + i * 14, height: 3, fill: "#29363d" });
          values.forEach((value, n) => {
            if (value === true) band(drawing, times[n] + side.shift, (times[n + 1] ?? (cut ? times[n] : until)) + side.shift, { y: 5 + i * 14, height: 11, rx: 2, fill: i ? "var(--second)" : "var(--chosen)" });
          });
        }
      });
      rows.push(element);
      continue;
    }
    const lines = [...(second ? [{ points: told(second, name), className: "second" }] : []), { points: told(first, name), className: "chosen" }];
    rows.push(graphRow(label, lines, niceRange(lines.flatMap(({ points }) => points), name)));
  }

  const axis = row(make("small", {}, "Time in the film"), 18), length = view[1] - view[0];
  const step = [0.5, 1, 2, 5, 10, 15, 30, 60, 120, 300, 600, 1800].find(step => length / step <= 14) || Math.ceil(length / 14 / 3600) * 3600;
  for (let time = Math.ceil(view[0] / step) * step; time < view[1]; time += step) {
    axis.drawing.append(draw("text", { x: `${x(time)}%`, y: 13, "text-anchor": x(time) < 1 ? "start" : "middle" }, step < 1 ? exact(time) : minutes(time)));
  }
  rows.push(axis.element);

  const pattern = draw("pattern", { id: "gone", width: 5, height: 5, patternUnits: "userSpaceOnUse", patternTransform: "rotate(45)" });
  pattern.append(draw("rect", { width: 2, height: 5, fill: "#a3b4bc" }));
  top.drawing.prepend(pattern);
  $("rows").replaceChildren(...rows, plot);

  const color = background => {
    const dot = make("i");
    dot.style.background = background;
    return dot;
  };
  const key = Object.entries(STATES).filter(([id]) => states.has(id)).map(([, { name, fill, key }]) => make("span", {}, color(key || fill), name));
  if (second || chosen) key.push(make("span", {}, color("var(--chosen)"), second ? "The first one" : String(chosen.team)));
  if (second) key.push(make("span", {}, color("var(--second)"), "The second one"));
  if (first.robots.length > 1) key.push(make("span", {}, color("var(--others)"), "The other robots"));
  $("key").replaceChildren(...key);
  showPart();
}

// ---- The place in time

const now = make("div", { id: "now" }), there = make("div", { id: "there", hidden: true }), part = make("div", { id: "part", hidden: true }), tip = $("tip");
const plot = make("div", { id: "plot", tabIndex: 0, role: "slider", ariaLabel: "Time in the film" }, part, now, there);

const timeAt = event => {
  const { left, width } = plot.getBoundingClientRect();
  return view[0] + Math.min(Math.max((event.clientX - left) / width, 0), 1) * (view[1] - view[0]);
};

plot.onpointerdown = event => {
  if (event.button) return;
  plot.setPointerCapture(event.pointerId);
  seek(timeAt(event));
};
plot.onpointermove = event => {
  const time = timeAt(event);
  if (plot.hasPointerCapture(event.pointerId)) seek(time);
  const lines = [exact(time)];
  const found = chosen && sampleAt(chosen, time);
  if (found) {
    lines[0] += `, ${exact(time - found.play.start)} into the match`;
    lines.push(`${chosen.team}: ${stateAt(chosen, time)}`, ...GRAPHS.map(graph => `${graph.name}: ${loggedAt(chosen, graph, time)}`));
  }
  for (const [name] of rowNames().slice(0, MOST_ROWS)) {
    lines.push(`${name.replace(/^\//, "")}: ${sides().map(side => numberText(valueAt(side, name, time - side.shift))).join("  |  ")}`);
  }
  const near = moments.filter(mark => mark.kind !== "phase" && Math.abs(mark.at - time) * plot.clientWidth < 7 * (view[1] - view[0]));
  lines.push(...near.slice(0, 6).map(mark => `${exact(mark.at)} ${mark.text}`));
  tip.textContent = lines.join("\n");
  tip.hidden = there.hidden = false;
  there.style.left = `${x(time)}%`;
  const box = $("under").getBoundingClientRect(), place = event.clientX - box.left;
  tip.style.left = place > box.width / 2 ? "auto" : `${place}px`;
  tip.style.right = place > box.width / 2 ? `${box.width - place}px` : "auto";
};
plot.onpointerleave = () => { tip.hidden = there.hidden = true; };
plot.addEventListener("wheel", event => {
  if (!event.ctrlKey) return; // Without it the page or the rows scroll, as everywhere.
  event.preventDefault();
  zoom(event.deltaY < 0 ? 0.8 : 1.25, timeAt(event));
}, { passive: false });

// Shows a shorter or longer time, with one moment staying where it is.
function zoom(factor, around = at) {
  const [from, to] = whole(), length = Math.min(Math.max((view[1] - view[0]) * factor, SHORTEST_VIEW), to - from);
  const share = Math.min(Math.max((around - view[0]) / (view[1] - view[0]), 0), 1);
  const start = Math.min(Math.max(around - share * length, from), to - length);
  view = [start, start + length];
  show();
}

function seek(time) {
  const [from, to] = whole();
  // A film begins some seconds before its recording, and the robot was enabled in those.
  at = Math.min(Math.max(time, Math.min(from, ...sides().flatMap(side => side.films.map(film => film.starts + side.shift)))), to);
  last = performance.now();
  settle();
}

function toMoment(step) {
  const starts = moments.map(startOf);
  const next = step > 0 ? starts.find(start => start > at + 0.05) : starts.findLast(start => start < at - (playing ? 1 : 0.05));
  if (next != null) seek(next);
}

// ---- The films, kept together on one clock

function showFilms() {
  const names = [...new Set(sides().flatMap(side => side.recording.cameras.map(camera => camera.name)))];
  const has = (side, name) => side.recording.cameras.some(camera => camera.name === name && camera.file);
  const before = $("camera").value;
  $("camera").replaceChildren(...names.map(name => make("option", { value: name }, name)));
  $("camera").value = names.includes(before) ? before : names.find(name => sides().every(side => has(side, name))) || names[0] || "";
  $("camera-label").hidden = !second || names.length < 2;
  const figures = sides().flatMap(side => {
    side.films = [];
    side.places = []; // One for each camera. One that dropped and came back has several films, one after the other.
    const shown = second ? names.filter(name => name === $("camera").value) : names;
    return shown.map(name => {
      const own = side.recording.cameras.filter(camera => camera.name === name);
      const gap = make("p", { className: "gap" });
      const its = own.filter(camera => camera.file).map(({ file, starts_at, seconds }) =>
        ({ video: make("video", { muted: true, playsInline: true, preload: "auto", src: file }), name, starts: starts_at, seconds, side }));
      side.films.push(...its);
      side.places.push({ gap, its, name });
      return make("figure", { className: side === second ? "second" : "" }, gap, ...its.map(({ video }) => video),
        make("figcaption", {}, second ? `${title(side.recording)}, ${name}` : name));
    });
  });
  const columns = () => {
    const count = figures.filter(figure => !figure.hidden).length;
    $("films").style.gridTemplateColumns = `repeat(${count > 3 ? Math.ceil(Math.sqrt(count)) : count || 1}, minmax(0, 1fr))`;
  };
  for (const figure of figures) {
    figure.title = "Click for this picture alone, or all of them";
    figure.onclick = () => {
      const alone = figures.some(other => other !== figure && !other.hidden);
      for (const other of figures) other.hidden = alone && other !== figure;
      columns();
    };
  }
  $("films").replaceChildren(...(figures.length ? figures : [make("p", {}, "No camera filmed this. The data is below.")]));
  document.body.classList.toggle("no-film", !figures.length);
  $("clip").hidden = !first.recording.cameras.some(camera => camera.file);
  showTiming(first, () => at, time => { pause(); seek(time); }, settle);
  columns();
}

const covers = ({ video, starts, seconds, side }) => {
  const mine = at - side.shift;
  return mine >= starts && mine <= starts + (video.duration || seconds || Infinity) && !video.error;
};

// Brings every film to the clock: its speed, whether it runs, and its place when it has drifted.
function settle() {
  if (playing && (at > view[1] || at < view[0]) && view[1] - view[0] < whole()[1] - whole()[0]) {
    const length = view[1] - view[0], [from, to] = whole(), start = Math.min(Math.max(at, from), to - length);
    view = [start, start + length];
    return show();
  }
  for (const side of sides()) {
    for (const { gap, its, name } of side.places) {
      gap.hidden = its.some(covers);
      if (!gap.hidden) gap.textContent = side.recording.cameras.some(camera => camera.name === name) ? noFilm(side.recording, name, at - side.shift) : "This camera did not film it";
    }
    for (const film of side.films) {
      const { video, starts } = film, mine = at - side.shift - starts, over = !covers(film);
      video.style.visibility = over ? "hidden" : "";
      video.playbackRate = speed;
      if (!over && !video.seeking && Math.abs(video.currentTime - mine) > (playing ? 0.25 * Math.max(speed, 0.4) : 0.02)) video.currentTime = mine;
      if (playing && !over) { if (video.paused) video.play().catch(() => {}); } else if (!video.paused) video.pause();
    }
  }
  now.style.left = `${x(at)}%`;
  $("time").textContent = `${exact(at)} of ${minutes(whole()[1])}`;
  plot.ariaValueMin = whole()[0];
  plot.ariaValueMax = whole()[1];
  plot.ariaValueNow = at;
  plot.ariaValueText = exact(at);
  for (const write of cells) write();
}

function pause() {
  playing = false;
  $("play").textContent = "Play";
  for (const side of first ? sides() : []) for (const { video } of side.films) video.pause();
}

function toggle() {
  if (!first) return;
  if (playing) return pause();
  if (at >= whole()[1] - 0.05) at = whole()[0];
  playing = true;
  last = performance.now();
  $("play").textContent = "Pause";
  settle();
}

setInterval(() => {
  if (!first) return;
  if (playing) {
    const time = performance.now(), films = sides().flatMap(side => side.films);
    // Where one film has to load, all wait for it.
    if (!films.some(film => covers(film) && !film.video.ended && film.video.readyState < 3)) {
      at = Math.min(at + (time - last) / 1000 * speed, whole()[1]);
    }
    last = time;
    if (at >= whole()[1]) pause();
  }
  settle(); // Also while paused: a film can only go to the next place when it has reached the last one.
}, 100);

// ---- A clip to save

function showPart() {
  const [from, to] = clip, some = from != null || to != null;
  part.hidden = !some;
  const start = from ?? 0, end = to ?? first.recording.seconds, length = end - start;
  part.style.left = `${x(start)}%`;
  part.style.width = `${wide(Math.max(length, 0))}%`;
  const fits = length >= 1 && length <= LONGEST_CLIP;
  $("save").disabled = !some || !fits;
  $("length").textContent = !some ? "" : length < 1 ? "It has to end after its start" : `${exact(start)} to ${exact(end)}` + (fits ? "" : ", a clip is 10 minutes at most");
}

$("from").onclick = () => { clip[0] = Math.min(Math.max(at, 0), first.recording.seconds); if (clip[1] <= clip[0]) clip[1] = null; showPart(); };
$("to").onclick = () => { clip[1] = Math.min(Math.max(at, 0), first.recording.seconds); if (clip[0] >= clip[1]) clip[0] = null; showPart(); };

function tellClip(...what) {
  $("clip-message").replaceChildren(...what);
  $("clip-message").hidden = !what.length;
}

$("save").onclick = async () => {
  $("save").disabled = true;
  tellClip("Saving the clip...");
  try {
    const { id } = await send(`/recordings/${encodeURIComponent(first.recording.id)}/clip`,
      { from: clip[0] ?? 0, to: clip[1] ?? first.recording.seconds, name: $("name").value.trim() });
    let saved = null;
    for (let tries = 0; tries < 240 && !saved; tries++) {
      await new Promise(done => setTimeout(done, 500));
      const all = await getJSON("/recordings.json", 5000).catch(() => null);
      saved = all?.recordings.find(one => one.id === id && !one.going_on);
    }
    if (!saved) throw new Error("it takes very long. Look for it among the recordings later");
    const films = saved.cameras.filter(camera => camera.file);
    if (!films.length) throw new Error(saved.cameras[0]?.problem || "nothing was saved");
    tellClip(`Saved: ${saved.match}.`, make("a", { href: "?id=" + encodeURIComponent(id) }, "Open it"),
      ...films.map(({ name, file }) => make("a", { href: file, download: `${saved.match} ${name}.mp4` }, `Download ${name}`)));
    clip = [null, null];
    $("name").value = "";
  } catch (problem) {
    tellClip("The clip was not saved: " + problem.message);
  }
  showPart();
};

$("share").onclick = async () => (await import("/recordings/share.js")).openShare({ id: first.recording.id, at: Math.min(Math.max(at, 0), first.recording.seconds),
  ...(clip[0] != null || clip[1] != null ? { from: clip[0] ?? 0, to: clip[1] ?? first.recording.seconds } : {}), values: rowNames().map(([name]) => name).slice(0, 4) });

// ---- Buttons and keys

$("keep").onclick = async () => {
  const wanted = $("keep").getAttribute("aria-pressed") !== "true";
  try {
    await send(`/recordings/${encodeURIComponent(first.recording.id)}/keep`, { kept: wanted });
    showKept({ ...first.recording, kept: wanted });
  } catch (problem) { say("This was not saved: " + problem.message); }
};

// A recording has a log for each time that the robot was enabled in it.
$("save-log").onclick = async () => {
  const { id, robots } = first.recording;
  try {
    for (const robot of robots) {
      const href = `/recordings/${encodeURIComponent(id)}/log.wpilog?robot=${encodeURIComponent(robot)}`;
      const { ok } = await fetch(href, { method: "HEAD" });
      if (!ok) throw new Error(await (await fetch(href)).text());
      make("a", { href, download: "" }).click();
    }
  } catch (problem) { say("The log was not saved. " + problem.message); }
};

$("show-folder").onclick = async () => {
  try { await send(`/recordings/${encodeURIComponent(first.recording.id)}/folder`); } catch (problem) { say(problem.message); }
};

$("add").onchange = async () => {
  const name = $("add").value.trim(), side = sides().find(side => side.names().has(name));
  if (!side) return;
  $("add").value = "";
  $("add").blur();
  const mine = opening, before = rowNames().map(([name]) => name);
  try {
    await Promise.all(sides().map(side => side.fetch(name)));
  } catch (problem) { say(problem.message); return; }
  if (mine !== opening) return;
  if (!before.includes(name)) keepNames([...before, name].slice(-MOST_ROWS));
  prepare();
  $("scroll").scrollTop = $("scroll").scrollHeight;
};

$("play").onclick = toggle;
$("back").onclick = () => toMoment(-1);
$("next").onclick = () => toMoment(1);
$("closer").onclick = () => zoom(0.5);
$("wider").onclick = () => zoom(2);
$("align").onchange = () => { lineUp(); show(); };
$("camera").onchange = () => { showFilms(); settle(); };
$("speed").onchange = () => { speed = Number($("speed").value); settle(); };
$("which").onchange = $("with").onchange = () => {
  const one = list.find(one => one.id === $("which").value);
  if (one) open(one, list.find(other => other.id === $("with").value));
};
leaveDriverStationKeys(document);
document.addEventListener("keydown", event => {
  if (!first || event.ctrlKey || event.metaKey || event.altKey || event.target.matches("select, input")) return;
  // Not the space bar: the Driver Station hears it from any window, and stops an enabled robot.
  if (event.key.toLowerCase() === "k") toggle();
  else if (event.key === "ArrowLeft") seek(at - (event.shiftKey ? 0.1 : 1));
  else if (event.key === "ArrowRight") seek(at + (event.shiftKey ? 0.1 : 1));
  else if (event.key === ",") { pause(); seek(at - PICTURE); }
  else if (event.key === ".") { pause(); seek(at + PICTURE); }
  else if (event.key === "[") toMoment(-1);
  else if (event.key === "]") toMoment(1);
  else if (event.key === "+" || event.key === "=") zoom(0.5);
  else if (event.key === "-") zoom(2);
  else return;
  event.preventDefault();
});

evening({
  place: document.querySelector("header"),
  now: () => first && { id: first.recording.id, at, end: whole()[1], playing, alone: !second },
  open: async (id, { at: place, play }) => {
    if (!list.some(one => one.id === id)) await refresh();
    const one = list.find(one => one.id === id);
    if (!one) throw new Error("it is not on this computer any more");
    await open(one);
    if (place != null) seek(place);
    if (play && !playing) toggle();
  },
});
const marker = document.querySelector("mark-button");
marker.where = () => first && { id: first.recording.id, at };
marker.addEventListener("marked", refresh);

await refresh();
setInterval(refresh, 3000);

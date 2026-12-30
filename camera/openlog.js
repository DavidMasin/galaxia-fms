// Opens a log file that somebody has, beside what the cameras saw. The file stays with this page: the camera program gets
// it to read, once to see what is in it and once for each time that is opened, and keeps nothing on the disk. The film
// and the graphs are the grid's or the replay's page, in a frame below.

import { getJSON, kept, leaveDriverStationKeys, make, minutes } from "/static/common.js";

const $ = id => document.getElementById(id);
const MODES = { auto: "Autonomous", teleop: "Driving", test: "Test" };
const BEFORE = 1; // Seconds before the robot was enabled at which a film opens.
const frame = $("frame");

let file = null, log = null, chosen = -1, place = null, address = "", asking = null;
let films = [];
let slid = new Map();   // By how much somebody slid the log, by same().
let hasGrid = false;

function say(text) {
  $("message").textContent = text;
  $("message").hidden = !text;
}

const bytes = count => count < 1e6 ? `${Math.ceil(count / 1e3)} kB` : count < 1e9 ? `${(count / 1e6).toFixed(1)} MB` : `${(count / 1e9).toFixed(1)} GB`;
const day = at => new Date(at).toLocaleDateString([], { weekday: "short", day: "numeric", month: "short" });
const time = at => new Date(at).toLocaleTimeString("en-GB");
const lasts = seconds => seconds < 60 ? `${seconds.toFixed(1)} s` : `${minutes(seconds)} min`;
const recording = id => films.find(one => one.id === id);
const filmName = one => `${one.match}, ${day(one.started)} ${time(one.started)}`;

// Sends the file through the camera program on this computer. A later question ends the one before.
async function read(path) {
  asking?.abort();
  const mine = asking = new AbortController();
  let response;
  try {
    response = await fetch("/recordings/open/" + path, { method: "POST", signal: mine.signal, body: file, headers: { "Content-Type": "application/octet-stream" } });
  } catch (problem) {
    if (mine.signal.aborted) return null;
    // The browser says the same for a file that is gone and for a program that does not answer.
    const there = await getJSON("/recordings.json").then(() => true, () => false);
    throw new Error(there ? "The file could not be read. Is its drive still there, and is the robot done writing it?" : "The camera program on this computer does not answer.", { cause: problem });
  }
  const answer = await response.json().catch(() => null);
  if (mine.signal.aborted) return null;
  if (!response.ok) throw new Error(answer?.error || `It was refused (${response.status}).`);
  return answer;
}

const OTHER_KINDS = {
  hoot: "This is a log of CTRE's Phoenix. Open it in Tuner X, which can turn it into a .wpilog.",
  revlog: "This is a log of REV's motor controllers. DogLog Studio opens it.",
  dslog: "This is a log of the Driver Station, not of the robot. AdvantageScope opens it.",
  dsevents: "This is a log of the Driver Station, not of the robot. AdvantageScope opens it.",
};

async function open(wanted) {
  const other = OTHER_KINDS[wanted.name.split(".").at(-1).toLowerCase()];
  if (other) return say(other);
  const before = file;
  file = wanted;
  say(`Reading ${wanted.name}...`);
  let answer;
  try {
    [answer, films] = await Promise.all([read("look?name=" + encodeURIComponent(wanted.name)), listFilms()]);
  } catch (problem) {
    file = before; // What is open goes on.
    return say(`${wanted.name}: ${problem.message}`);
  }
  if (!answer) return;
  log = answer;
  slid = new Map();
  chosen = -1;
  say("");
  $("start").hidden = true;
  $("opened").hidden = false;
  document.title = `${log.name}: log file`;
  showFile();
  showList();
  const first = log.enables.findIndex(one => one.film);
  choose(Math.max(first, 0));
}

async function listFilms() {
  const { recordings } = await getJSON("/recordings.json", 8000);
  return recordings.filter(one => !one.going_on && one.kind !== "clip" && one.cameras.some(camera => camera.file));
}

function showFile() {
  $("name").textContent = $("name").title = log.name;
  const facts = [bytes(log.bytes), log.seconds >= 60 ? `${Math.round(log.seconds / 60)} minutes` : `${Math.round(log.seconds)} seconds`, `${log.values} values`];
  const code = [log.code?.project, log.code?.branch, log.code?.version].filter(Boolean).join(" ");
  if (code) facts.push(`code: ${code}`);
  if (log.damaged) facts.push("damaged: a part of it is missing");
  if (log.unread.length) facts.push(`left out, as the log does not say how to read them: ${log.unread.join(", ")}`);
  if (!log.values) facts.push("there are no numbers in it to show");
  $("facts").textContent = facts.join(" · ");
}

function showList() {
  const { enables } = log, found = enables.filter(one => one.film).length;
  $("count").textContent = log.never_enabled ? "The log does not say that the robot was enabled. This is all of it." :
    `Enabled ${enables.length === 1 ? "once" : `${enables.length} times`}, ${found === enables.length ? "filmed" : found ? `${found} of them filmed` : "none of them filmed"}`;
  $("enables").replaceChildren(...enables.map((one, i) => {
    // By this computer's clock where a film says it: the robot's own can be wrong.
    const started = recording(one.film?.recording)?.started;
    const at = started ? new Date(started).getTime() + one.film.starts_at * 1000 : log.clock !== "name" && one.at;
    const button = make("button", { className: one.film?.sure || "", onclick: () => choose(i) },
      make("i"), make("b", {}, at ? time(at) : `Number ${i + 1}`),
      make("small", {}, [log.never_enabled ? "All of the log" : one.modes.map(mode => MODES[mode] || mode).join(", "), lasts(one.seconds), one.film ? "" : "no film"].filter(Boolean).join(" · ")));
    button.setAttribute("aria-pressed", i === chosen);
    return make("li", {}, button);
  }));
}

// What was slid is kept for each time and film.
const same = () => `${chosen} ${place?.recording ?? ""}`;
const shift = () => slid.get(same()) || 0;

// Opens one time that the robot was enabled, beside the film that was found or the one that somebody chose.
async function choose(number, film = "") {
  if (number < 0 || number >= log.enables.length) return;
  chosen = number;
  for (const [i, button] of [...$("enables").querySelectorAll("button")].entries()) {
    button.setAttribute("aria-pressed", i === number);
    if (i === number) button.scrollIntoView({ block: "nearest" });
  }
  $("before").disabled = number === 0;
  $("after").disabled = number === log.enables.length - 1;
  say("Reading its values...");
  let answer;
  try {
    answer = await read(`${log.key}/read?${new URLSearchParams({ enable: number, recording: film })}`);
  } catch (problem) { return say(problem.message); }
  if (!answer) return;
  say("");
  place = answer.film;
  address = answer.values;
  showMatch();
  showView();
}

// Words for how a film was found, and how far it can be off.
function howSure() {
  if (!place) return log.enables[chosen].film ? "Only the log." : "No camera on this computer filmed this. Here are its values alone, or choose a film.";
  if (place.recording !== log.enables[chosen].film?.recording) return "You chose this film. Slide the log until both fit.";
  const off = place.within <= 0.2 ? "" : place.within <= 1 ? " The log can be off by up to a second: slide it until both fit." : ` The log can be off by some ${Math.round(place.within)} seconds: slide it until both fit.`;
  return {
    sure: "This is the film: the time and how long the robot was enabled agree.",
    likely: "This is likely the film.",
    guess: log.clock === "robot" || log.clock === "field" ? "Perhaps this film: only the robot's clock says so." : "Perhaps this film: only the length says so.",
  }[place.sure] + off;
}

function showMatch() {
  const day = log.enables[chosen].at;
  // Those of about the same time first: the right one is likely to be there.
  const near = one => day ? Math.abs(new Date(one.started) - new Date(day)) : -new Date(one.started);
  $("film").replaceChildren(make("option", { value: "none" }, "No film, only the log"),
    ...[...films].sort((a, b) => near(a) - near(b)).map(one => make("option", { value: one.id }, filmName(one))));
  $("film").value = place?.recording ?? "none";
  $("how").textContent = howSure();
  $("studio").hidden = !place;
  if (place) $("studio").setAttribute("recording", place.recording);
  showShift();
}

const usesGrid = () => hasGrid && kept.get("openlog.grid", true);

function showShift() {
  $("slide").hidden = !place || usesGrid(); // The grid has a slide of its own.
  $("shift").value = shift();
  $("by").textContent = `${shift() > 0 ? "+" : ""}${shift().toFixed(2)} s`;
  $("back").disabled = !shift();
}

function showView(at = place ? Math.max(place.starts_at + shift() - BEFORE, 0) : 0) {
  $("views").hidden = !hasGrid;
  $("grid").setAttribute("aria-pressed", usesGrid());
  $("graphs").setAttribute("aria-pressed", !usesGrid());
  const query = new URLSearchParams({ values: address, at: at.toFixed(2) });
  if (place) query.set("id", place.recording);
  if (shift()) query.set("shift", shift());
  // Replaced, so that the browser's Back leaves this page and does not go through all that was looked at.
  frame.contentWindow.location.replace(`/recordings/${usesGrid() ? "grid" : "review"}?${query}`);
}

function slide(to) {
  slid.set(same(), Math.round(Math.min(Math.max(to, -10), 10) * 100) / 100);
  showShift();
  frame.contentWindow.dispatchEvent(new frame.contentWindow.CustomEvent("log-moved", { detail: { shift: shift() } }));
}

// The page in the frame: its bars are here already, a file that is dropped on it is meant for this page, and what is slid
// there is remembered here.
frame.onload = () => {
  const { contentDocument: inside, contentWindow: its } = frame;
  if (!inside?.head) return;
  inside.head.append(Object.assign(inside.createElement("style"), { textContent: "galaxia-bar, viewer-bar { display: none !important; }" }));
  takeDrops(inside);
  leaveDriverStationKeys(inside);
  its.addEventListener("grid:shift", ({ detail }) => { if (Number.isFinite(detail?.shift)) slid.set(same(), detail.shift); });
  // Before the page in the frame, for which N and P are other recordings.
  its.addEventListener("keydown", event => { if (step(event)) event.stopImmediatePropagation(); }, true);
};

function takeDrops(where) {
  const over = on => document.body.classList.toggle("over", on);
  where.addEventListener("dragover", event => { event.preventDefault(); over(true); });
  where.addEventListener("dragleave", event => { if (!event.relatedTarget) over(false); });
  where.addEventListener("drop", event => {
    event.preventDefault();
    over(false);
    const [dropped] = event.dataTransfer.files;
    if (dropped) open(dropped);
  });
}

function step(event) {
  if (!log || event.ctrlKey || event.metaKey || event.altKey || event.target.matches?.("select, input:not([type=range])")) return false;
  const by = { n: 1, p: -1 }[event.key.toLowerCase()];
  if (!by) return false;
  event.preventDefault();
  choose(chosen + by);
  return true;
}

// Keys work in the frame wherever somebody clicked last. Not Space and Enter: those belong to the Driver Station.
document.addEventListener("keydown", event => {
  if (step(event) || !log || [" ", "Enter", "Tab"].includes(event.key) || event.ctrlKey || event.metaKey || event.altKey || event.target.matches("select, input")) return;
  const { KeyboardEvent: Key, document: inside } = frame.contentWindow;
  if (!inside.body?.dispatchEvent(new Key("keydown", { key: event.key, shiftKey: event.shiftKey, bubbles: true, cancelable: true }))) event.preventDefault();
});

// DogLog Studio goes to the moment that is on the film here.
$("studio").at = () => frame.contentWindow.grid?.at ?? (Number(frame.contentDocument.getElementById("plot")?.ariaValueNow) || 0);

takeDrops(document);
leaveDriverStationKeys(document);
$("choose").onclick = $("choose-other").onclick = () => $("input").click();
$("input").onchange = () => {
  const [wanted] = $("input").files;
  $("input").value = ""; // So that the same file can be chosen again.
  if (wanted) open(wanted);
};
$("before").onclick = () => choose(chosen - 1);
$("after").onclick = () => choose(chosen + 1);
$("film").onchange = () => choose(chosen, $("film").value);
$("shift").oninput = () => slide(Number($("shift").value));
$("earlier").onclick = () => slide(shift() - 0.05);
$("later").onclick = () => slide(shift() + 0.05);
$("back").onclick = () => slide(0);
for (const [id, grid] of [["grid", true], ["graphs", false]]) $(id).onclick = () => { kept.set("openlog.grid", grid); showShift(); showView(); };

hasGrid = await fetch("/recordings/grid", { method: "HEAD" }).then(response => response.ok, () => false);

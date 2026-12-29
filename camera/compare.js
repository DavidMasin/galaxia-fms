// One autonomous over the code versions: a box for each code with its runs, one value of all runs laid over each other,
// and the films of up to three of them. The time of this page is in seconds since autonomous began, in every run.
//
// The films are played by the clock in /static/player.js, as on the page with all cameras. Where that one is from before it
// had a clock, two runs are shown by the replay page instead.

import { getJSON, make, noFilm, send } from "/static/common.js";
import * as player from "/static/player.js";

const $ = id => document.getElementById(id);
const LETTERS = ["A", "B", "C"], SIDES = ["var(--a)", "var(--b)", "var(--c)"], DASHES = ["", "7 3", "2 3"];
const BEFORE = 1, AFTER = 1;  // As in compare.go.
const MOST_CURVES = 20;       // As in compare.go.
const PICTURE = 1 / 30;

let told = "", data = null, runs = new Map(), chosen = [];
let picked = [];              // The same runs, in the order in which somebody chose them.
let own = false;              // Somebody chose the runs. Otherwise the page shows what is newest.
let recordings = new Map(), curves = null, films = [], places = [], asked = 0, still = 0;
let reach = [-BEFORE, 15];    // What the graph shows.

const address = new URLSearchParams(location.search);
let auto = address.get("auto"), wantedRuns = address.getAll("run"), wantedId = address.get("id");

const clock = player.FilmClock ? new player.FilmClock({ ontick: showTime, onend: showTime }) : null;
const at = () => clock ? clock.at : still;

function draw(tag, attributes = {}, text = "") {
  const element = document.createElementNS("http://www.w3.org/2000/svg", tag);
  for (const [key, value] of Object.entries(attributes)) element.setAttribute(key, value);
  element.textContent = text;
  return element;
}

function say(...lines) {
  const text = lines.filter(Boolean).join(" ");
  $("message").textContent = text;
  $("message").hidden = !text;
}

const today = () => new Date(Date.now() - 5 * 3600e3).toDateString();
const time = run => new Date(run.started).toLocaleTimeString("en-GB");
function day(run) {
  const evening = new Date(new Date(run.started) - 5 * 3600e3);
  return evening.toDateString() === today() ? "" : evening.toLocaleDateString("en-GB", { day: "numeric", month: "short" });
}
const when = run => [day(run), time(run)].filter(Boolean).join(", ");
// A program says when it was built in the way it likes.
const built = text => /^\d{4}-\d\d-\d\dT[\d:.]+(Z|[+-]\d\d:\d\d)$/.test(text) ?
  new Date(text).toLocaleString("en-GB", { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" }) : text;
const seconds = value => `${value.toFixed(1)} s`;
const MARKS = { yes: ["✓", "worked"], no: ["✗", "did not work"], "": ["", "no mark"] };
const SURE = { person: "", sure: "", likely: "likely", guess: "a guess", "": "" };

function letter(i) {
  const element = make("span", { className: "letter" }, LETTERS[i]);
  element.style.setProperty("--side", SIDES[i]);
  return element;
}

// ---- What there is

async function refresh() {
  if (document.hidden && data) return;
  const query = new URLSearchParams({ days: $("days").value });
  if (auto != null) query.set("auto", auto);
  else if (wantedId || wantedRuns.length) query.set("id", wantedId || wantedRuns[0]);
  const mine = ++asked;
  let answer;
  try {
    answer = await getJSON("/recordings/compare.json?" + query, 40000);
  } catch {
    if (!data) say("The camera program on this computer does not answer.");
    return;
  }
  if (mine !== asked) return; // Something else was asked for in the meantime.
  const text = JSON.stringify(answer);
  if (text === told) return;
  told = text;
  data = answer;
  auto ??= data.auto || null;
  runs = new Map(data.codes.flatMap(code => code.runs.map(run => [run.id, { ...run, code }])));
  showHead();
  const before = chosen.join();
  chosen = chosen.filter(id => runs.has(id));
  if (wantedRuns.length || wantedId) {
    const one = [...runs.values()].filter(run => run.recording === wantedId).map(run => run.id);
    chosen = (wantedRuns.length ? wantedRuns.filter(id => runs.has(id)) : one).slice(0, LETTERS.length);
    own = chosen.length > 0;
    if (!wantedRuns.length && chosen.length === 1) chosen = beside(chosen[0]);
    wantedRuns = [];
    wantedId = null;
  }
  if (!chosen.length || !own && !clock?.playing) chosen = usual();
  showCodes();
  if (chosen.join() !== before || !curves || !curves.shown.every(id => runs.has(id)) || newest().some(id => !curves.shown.includes(id))) look();
  else showCards();
}

// Runs in the order they were made.
const inOrder = () => [...runs.values()].sort((a, b) => new Date(a.started) - new Date(b.started));
const newest = () => inOrder().slice(-MOST_CURVES).map(run => run.id);

// The last one with another code before a run, and that run.
function beside(id) {
  const all = inOrder(), place = all.findIndex(run => run.id === id);
  const other = all.slice(0, place).findLast(run => run.code.key !== all[place].code.key) || all[place - 1];
  return other ? [other.id, id] : [id];
}

function usual() {
  if (data.break) return [data.break.good, data.break.bad];
  const last = inOrder().at(-1);
  return last ? beside(last.id) : [];
}

function showHead() {
  const teams = new Set(data.autos.map(one => one.team)).size > 1;
  $("auto").replaceChildren(...data.autos.map(({ key, name, runs, team }) => make("option", { value: key },
    `${name || "Not known which"}${teams ? ` (${team})` : ""}, ${runs} ${runs === 1 ? "run" : "runs"}`)));
  $("auto").value = data.auto;
  $("autos").replaceChildren(...[...new Set(data.autos.map(one => one.name).filter(Boolean))].map(name => make("option", { value: name })));
  $("reading").textContent = data.reading ? `Looking into ${data.reading} more...` : "";
  $("broke").disabled = !data.break;
  $("broke").title = data.break ? "The last run that worked and the first after it that did not" :
    "First mark a run that worked and a later one that did not";
  say(data.problem);
  const some = runs.size > 0;
  $("main").hidden = !some;
  $("empty").hidden = some;
  if (some) return;
  const why = data.autos.length ? [make("p", {}, data.older ? `There are ${data.older} older runs of this one. Choose a longer time above.` : "This one has no runs any more. Choose another one above.")] :
    data.reading ? [make("p", {}, "The recordings are being looked into. This takes some seconds for each.")] :
      [make("h2", {}, "No autonomous has been recorded yet"),
        make("p", {}, "Every time the robot runs autonomous while the cameras or the robot's values are recorded, it comes here by itself."),
        ...(data.without ? [make("p", {}, `${data.without} recordings have nothing from the robot, so nobody can say what ran in them.`)] : [])];
  $("empty").replaceChildren(...why);
}

function showCodes() {
  $("codes").replaceChildren(...data.codes.map(code => {
    const first = code.runs[0], last = code.runs.at(-1);
    const marked = code.runs.filter(run => run.worked), worked = marked.filter(run => run.worked === "yes").length;
    const box = make("article", { className: "code" + (code.known ? "" : " unknown") });
    const name = code.version ? [code.version.slice(0, 9), code.branch && ` on ${code.branch}`].filter(Boolean).join("") : code.built ? `Built ${built(code.built)}` : "Not known which code";
    box.append(make("div", { className: "top" }, make("h2", {}, name), make("small", { className: "num" }, first === last ? when(first) : `${when(first)} to ${time(last)}`)));
    if (code.changed) box.append(make("p", {}, make("span", { className: "tag" }, "Changes not committed"), ...(code.built ? [make("small", {}, ` built ${built(code.built)}`)] : [])));
    else if (code.version && code.built && !code.changedTold) box.append(make("p", { className: "quiet" }, `Built ${built(code.built)}. The program does not say whether it had changes that were not committed.`));
    if (!code.known) {
      box.append(make("p", { className: "quiet" }, code.version ? code.changed ? "The program does not say when it was built, so its changes can be any." :
        "The program does not say whether it had changes that were not committed. These runs can have different code." :
        "The program does not say which code it is."));
    }
    if (code.message) box.append(make("p", { className: "quiet" }, code.message));
    if (code.note) box.append(make("p", {}, code.note));
    box.append(make("div", { className: "runs" }, ...code.runs.toReversed().map(run => {
      const place = chosen.indexOf(run.id), [sign, words] = MARKS[run.worked];
      const button = make("button", { className: "run", title: `${when(run)}, ${words}. Click to look at it`, onclick: () => toggleRun(run.id) },
        ...(place >= 0 ? [letter(place)] : []), time(run), ...(sign ? [make("b", { className: run.worked, ariaLabel: words }, sign)] : []), make("span", {}, seconds(run.seconds)));
      button.setAttribute("aria-pressed", place >= 0);
      if (place >= 0) button.style.setProperty("--side", SIDES[place]);
      return button;
    })));
    if (marked.length) box.append(make("small", {}, `${worked} of ${marked.length} marked ${marked.length === 1 ? "run" : "runs"} worked`));
    return box;
  }));
  if (data.older) $("codes").append(make("p", { className: "quiet" }, `${data.older} older runs are not shown.`));
}

function toggleRun(id) {
  own = true;
  // The one that was chosen first makes room. Letters go by the time of the run, so the earlier one is always A.
  picked = [...chosen.filter(one => !picked.includes(one)), ...picked.filter(one => chosen.includes(one))];
  picked = picked.includes(id) ? picked.filter(other => other !== id) : [...picked.slice(-(LETTERS.length - 1)), id];
  chosen = [...picked];
  showCodes();
  look();
}

// ---- The runs that were chosen

async function look() {
  const mine = look.last = {};
  const order = inOrder().map(run => run.id);
  chosen.sort((a, b) => order.indexOf(a) - order.indexOf(b));
  showCodes();
  showBreak();
  const query = new URLSearchParams();
  if (auto != null) query.set("auto", auto);
  for (const id of chosen) query.append("run", id);
  history.replaceState(null, "", "?" + query);
  const missing = chosen.some(id => !recordings.has(runs.get(id).recording));
  if (missing) {
    try {
      const list = await getJSON("/recordings.json", 20000);
      recordings = new Map(list.recordings.map(one => [one.id, one]));
    } catch { say("The list of the films could not be read."); }
    if (mine !== look.last) return;
  }
  const longest = Math.max(1, ...chosen.map(id => runs.get(id).seconds));
  reach = [-BEFORE, longest + AFTER];
  still = Math.min(Math.max(still, reach[0]), reach[1]);
  showFilms();
  showCards();
  await showCurves();
}

function showBreak() {
  const found = data.break, now = found && chosen.length === 2 && chosen.includes(found.good) && chosen.includes(found.bad);
  $("found").hidden = !now;
  if (!now) return;
  const good = runs.get(found.good), bad = runs.get(found.bad), parts = [];
  if (!good || !bad) { $("found").hidden = true; return; }
  parts.push(make("h2", {}, `It worked at ${when(good)}. At ${when(bad)} it did not.${found.works_again ? " Later it worked again." : ""}`));
  for (const words of found.words) parts.push(make("p", {}, words));
  if (found.codes.length) {
    const count = found.codes.length;
    parts.push(make("details", { open: count <= 3 }, make("summary", { className: "quiet" }, `New code came to the robot ${count === 1 ? "once" : `${count} times`} between the two`),
      make("ul", {}, ...found.codes.map(code =>
        make("li", {}, [`${new Date(code.at).toLocaleTimeString("en-GB")}: ${code.words}`, code.message, code.note].filter(Boolean).join(". "))))));
  }
  if (found.unmarked.length) {
    const next = found.unmarked[Math.floor((found.unmarked.length - 1) / 2)], count = found.unmarked.length;
    parts.push(make("p", {}, `${count} ${count === 1 ? "run" : "runs"} between them ${count === 1 ? "has" : "have"} no mark. `,
      make("button", { className: "link", onclick: () => { own = true; chosen = [found.good, next, found.bad]; look(); } }, count === 1 ? "Look at it" : "Look at the one in the middle"),
      " and say whether it worked: that brings the two closer."));
  }
  $("found").replaceChildren(...parts);
}

function showCards() {
  $("cards").replaceChildren(...chosen.map((id, i) => {
    const run = runs.get(id), sure = SURE[run.sure];
    const mark = (worked, sign, text) => {
      const button = make("button", { className: worked, onclick: () => change(id, { worked: run.worked === worked && run.worked_by === "here" ? "" : worked }) }, make("b", { ariaHidden: "true" }, sign), ` ${text}`);
      button.setAttribute("aria-pressed", run.worked === worked);
      return button;
    };
    const card = make("div", { className: "card" },
      make("div", { className: "top" }, make("h2", {}, letter(i), ` ${when(run)}`), make("small", { className: "num" }, [seconds(run.seconds), run.battery != null && `${run.battery.toFixed(1)} V`].filter(Boolean).join(", "))),
      make("p", { className: "value num" }, ""),
      make("div", { className: "marks" }, mark("yes", "✓", "Worked"), mark("no", "✗", "Did not work")));
    if (run.worked_by === "robot page") card.append(make("small", {}, "Marked on the Robot page, for the whole time it was enabled."));
    const naming = make("p", { className: "quiet", title: run.why }, `${run.name || "Not known which"}${sure ? ` (${sure})` : ""}. `);
    naming.append(make("button", { className: "link", onclick: () => rename(naming, run) }, run.name ? "Another one?" : "Say which"), " ",
      make("a", { href: `/recordings/review?${new URLSearchParams({ id: run.recording, at: Math.max(run.at - BEFORE, 0).toFixed(1) })}` }, "All of it"));
    if (run.why) card.append(naming, make("small", {}, run.why)); else card.append(naming);
    card.style.setProperty("--side", SIDES[i]);
    return card;
  }));
  showTime();
}

function rename(place, run) {
  const field = make("input", { value: run.name, maxLength: 80, ariaLabel: "Which autonomous it was" });
  field.setAttribute("list", "autos");
  const save = async () => {
    if (field.value.trim() && field.value.trim() !== run.name) await change(run.id, { name: field.value.trim() }); else showCards();
  };
  place.replaceChildren(field, " ", make("button", { onclick: save }, "Save"), " ", make("button", { onclick: showCards }, "Cancel"));
  field.focus();
  field.select();
}

async function change(id, what) {
  try {
    await send("/recordings/compare/mark", { run: id, ...what });
    own = true;
    await refresh();
    showBreak();
  } catch (problem) { say("This was not saved: " + problem.message); }
}

// ---- The films

function showFilms() {
  clock?.pause();
  const sides = chosen.map(id => runs.get(id)), all = sides.map(run => recordings.get(run.recording));
  const has = (recording, name) => recording?.cameras.some(camera => camera.name === name && camera.file);
  const names = [...new Set(all.flatMap(one => one?.cameras.map(camera => camera.name) || []))];
  const count = name => all.filter(one => has(one, name)).length, before = $("camera").value;
  $("camera").replaceChildren(...names.map(name => make("option", { value: name }, name)));
  $("camera").value = names.includes(before) ? before : names.toSorted((a, b) => count(b) - count(a))[0] || "";
  $("camera-label").hidden = names.length < 2 || !clock;
  const camera = $("camera").value;
  films = [];
  places = [];
  $("films").classList.remove("none", "old");
  if (!all.some(one => one?.cameras.some(camera => camera.file))) {
    $("films").classList.add("none");
    $("films").replaceChildren(make("p", {}, chosen.length ? "No camera filmed these. The robot's values are below." : "Choose a run on the left."));
  } else if (!clock) {
    $("films").classList.add("old");
    $("films").replaceChildren(oldPlayer(sides));
  } else {
    $("films").replaceChildren(...sides.map((run, i) => {
      const recording = all[i], gap = make("p", { className: "gap" });
      // Somebody wants this camera's films blurred, and this one is not ready.
      const unblurred = recording?.cameras.some(one => one.name === camera && one.blur && one.blur.state !== "ready");
      const its = (recording?.cameras || []).filter(one => one.name === camera && one.file).map(({ file, starts_at: starts, seconds }) => ({
        // This address gives a film in parts, so that several of them leave room for the rest of the page.
        video: make("video", { muted: true, playsInline: true, preload: "auto", src: file.replace("/recordings/", "/recordings/grid/film/") }),
        starts: starts - run.at, first: 0, last: seconds, wanted: true,
      }));
      films.push(...its);
      places.push({ gap, its, recording, run, camera });
      const figure = make("figure", {}, gap, ...its.map(({ video }) => video), make("figcaption", {}, letter(i), `${when(run)}, ${camera}${unblurred ? ". Not blurred yet" : ""}`));
      figure.style.setProperty("--side", SIDES[i]);
      return figure;
    }));
  }
  clock?.load(films, reach[0], reach[1], Math.min(Math.max(clock.at || 0, reach[0]), reach[1]));
  for (const id of ["play", "speed"]) $(id).hidden = !clock;
}

function oldPlayer(sides) {
  const ids = [...new Set(sides.map(run => run.recording))];
  if (ids.length > 2) return make("p", {}, "This version plays the films of two runs. Choose two.");
  const query = new URLSearchParams({ id: ids[0], at: Math.max(sides[0].at, 0).toFixed(1) });
  if (ids[1]) query.set("with", ids[1]);
  return make("iframe", { src: "/recordings/review?" + query, title: "The films of these runs" });
}

function seek(time) {
  time = Math.min(Math.max(time, reach[0]), reach[1]);
  if (clock) clock.seek(time); else still = time;
  showTime();
}

function toggle() {
  if (!clock || !chosen.length) return;
  if (clock.playing) clock.pause();
  else {
    if (clock.at >= reach[1] - 0.05) clock.seek(reach[0]);
    clock.play();
  }
  showTime();
}

const signed = value => `${value < 0 ? "−" : ""}${Math.abs(value).toFixed(1)}`;

function showTime() {
  const now = at();
  $("play").textContent = clock?.playing ? "Pause" : "Play";
  $("time").textContent = `${signed(now)} s of autonomous`;
  $("now").style.left = `${x(now)}%`;
  $("plot").ariaValueMin = reach[0];
  $("plot").ariaValueMax = reach[1];
  $("plot").ariaValueNow = now.toFixed(1);
  for (const { gap, its, recording, run, camera } of places) {
    const film = its.find(film => player.covers(film, now));
    gap.hidden = !!film;
    for (const one of its) one.video.style.visibility = one === film ? "" : "hidden";
    if (!film) gap.textContent = !recording ? "This recording is gone." : recording.cameras.some(one => one.name === camera) ? noFilm(recording, camera, now + run.at) : "This camera did not film it.";
  }
  document.querySelectorAll("#cards .value").forEach((cell, i) => { cell.textContent = valueText(chosen[i], now); });
}

// ---- One value of all runs

const x = time => (time - reach[0]) / (reach[1] - reach[0]) * 100;

function numberText(value) {
  if (value === true || value === false) return value ? "On" : "Off";
  if (typeof value !== "number") return "–";
  const size = Math.abs(value);
  return Number.isInteger(value) && size < 1e6 ? String(value) : value.toFixed(size >= 100 ? 1 : size >= 1 ? 2 : 3);
}

function valueAt(id, time) {
  const curve = curves?.curves.find(one => one.run === id);
  if (!curve || time > curve.until) return null;
  const place = curve.times.findLastIndex(one => one <= time);
  return place < 0 ? null : curve.values[place];
}
const valueText = (id, time) => curves?.name ? numberText(valueAt(id, time)) : "";

function wantedValue() {
  try { return localStorage.getItem("compare.value") || ""; } catch { return ""; }
}

async function showCurves(name = $("value").value.trim() || wantedValue()) {
  const mine = showCurves.last = {}, shown = [...new Set([...chosen, ...newest().toReversed()])].slice(0, MOST_CURVES);
  const query = new URLSearchParams({ name });
  for (const id of shown) query.append("run", id);
  let answer;
  try {
    answer = await getJSON("/recordings/compare/curves.json?" + query, 120000);
    // A value that was chosen for another robot or an older program.
    if (mine === showCurves.last && name && !answer.curves.length && !answer.problem) {
      query.set("name", "");
      const instead = await getJSON("/recordings/compare/curves.json?" + query, 120000);
      if (instead.curves.length) answer = { ...instead, problem: `These runs do not have ${name}.` };
    }
  } catch (problem) { answer = { curves: [], names: [], name, missing: 0, problem: "The robot's values could not be read." }; }
  if (mine !== showCurves.last) return;
  curves = { ...answer, shown };
  if (document.activeElement !== $("value")) $("value").value = curves.name;
  $("names").replaceChildren(...curves.names.map(one => make("option", { value: one.name })));
  drawCurves();
  showTime();
}

function steps(curve) {
  const points = [];
  curve.times.forEach((time, i) => {
    if (curve.values[i] == null) { points.push(null); return; }
    const value = Number(curve.values[i]), next = curve.times[i + 1] ?? curve.until;
    points.push([time, value]);
    if (next - time > 0.05) points.push([next, value]); // It holds until the next one.
  });
  return points;
}

function drawCurves() {
  const lines = curves.curves.map(curve => ({ place: chosen.indexOf(curve.run), points: steps(curve) }));
  const values = lines.flatMap(({ points }) => points.filter(Boolean).map(([, value]) => value));
  const height = $("plot").clientHeight || 170, drawing = draw("svg", { "aria-hidden": "true" });
  let low = values.length ? values.reduce((a, b) => Math.min(a, b)) : 0, high = values.length ? values.reduce((a, b) => Math.max(a, b)) : 1;
  if (curves.kind === "flag") [low, high] = [0, 1];
  if (low === high) { low -= 1; high += 1; }
  if (curves.kind !== "flag") {
    const step = 10 ** Math.floor(Math.log10(high - low)) / 2;
    low = Math.floor(low / step) * step;
    high = Math.ceil(high / step) * step;
  }
  const y = value => 12 + (height - 36) * (1 - (value - low) / (high - low));
  for (const tick of [low, (low + high) / 2, high]) drawing.append(draw("line", { x1: 0, x2: "100%", y1: y(tick), y2: y(tick), class: "grid" }));
  drawing.append(draw("line", { x1: `${x(0)}%`, x2: `${x(0)}%`, y1: 0, y2: height - 18, class: "start" }));
  const inside = draw("svg", { viewBox: `0 0 100 ${height}`, preserveAspectRatio: "none" });
  // Those that were chosen last, over the others.
  for (const { place, points } of lines.sort((a, b) => a.place - b.place)) {
    let path = "", open = false;
    for (const point of points) {
      if (!point) { open = false; continue; }
      path += `${open ? "L" : "M"}${x(point[0]).toFixed(3)} ${y(point[1]).toFixed(1)}`;
      open = true;
    }
    const line = draw("path", { d: path, class: place < 0 ? "others" : "chosen", "vector-effect": "non-scaling-stroke", "stroke-dasharray": place < 0 ? "" : DASHES[place] });
    if (place >= 0) line.style.setProperty("--side", SIDES[place]);
    if (path) inside.append(line);
  }
  drawing.append(inside);
  for (const tick of [low, high]) drawing.append(draw("text", { x: 4, y: y(tick) + (tick === low ? -3 : 11) }, curves.kind === "flag" ? (tick ? "On" : "Off") : numberText(tick)));
  const length = reach[1] - reach[0], step = [0.5, 1, 2, 5, 10, 30, 60, 300].find(step => length / step <= 16) || 600;
  for (let time = Math.ceil(reach[0] / step) * step; time <= reach[1]; time += step) {
    if (x(time) > 97) continue;
    drawing.append(draw("text", { x: `${x(time)}%`, y: height - 5, "text-anchor": x(time) < 2 ? "start" : "middle" }, time === 0 ? "Start" : `${time} s`));
  }
  if (!values.length) drawing.append(draw("text", { x: "50%", y: height / 2, "text-anchor": "middle" }, curves.name ? "None of these runs has this value." : "The robot sent no values that could be shown."));
  $("plot").querySelector("svg")?.remove();
  $("plot").prepend(drawing);

  const sample = (place, words) => {
    const picture = draw("svg"), line = draw("line", { x1: 0, x2: 26, y1: 4, y2: 4, "stroke-width": place < 0 ? 1 : 2, "stroke-dasharray": place < 0 ? "" : DASHES[place] });
    line.style.stroke = place < 0 ? "var(--others)" : SIDES[place];
    picture.append(line);
    return make("span", {}, picture, words);
  };
  const others = lines.filter(({ place }) => place < 0).length;
  $("legend").replaceChildren(...chosen.map((id, i) => sample(i, `${LETTERS[i]}, ${when(runs.get(id))}`)),
    ...(others ? [sample(-1, `${others} other ${others === 1 ? "run" : "runs"}`)] : []),
    ...(curves.missing ? [make("span", {}, `${curves.missing} without this value`)] : []),
    ...(curves.problem ? [make("span", {}, curves.problem)] : []));
}

const timeAt = event => {
  const { left, width } = $("plot").getBoundingClientRect();
  return reach[0] + Math.min(Math.max((event.clientX - left) / width, 0), 1) * (reach[1] - reach[0]);
};
$("plot").onpointerdown = event => {
  if (event.button) return;
  $("plot").setPointerCapture(event.pointerId);
  seek(timeAt(event));
};
$("plot").onpointermove = event => {
  const time = timeAt(event), left = x(time);
  if ($("plot").hasPointerCapture(event.pointerId)) seek(time);
  $("tip").textContent = [`${signed(time)} s`, ...chosen.map((id, i) => `${LETTERS[i]}: ${valueText(id, time)}`)].join("\n");
  $("tip").hidden = $("there").hidden = false;
  $("there").style.left = `${left}%`;
  $("tip").style.left = left > 50 ? "auto" : `calc(${left}% + 8px)`;
  $("tip").style.right = left > 50 ? `calc(${100 - left}% + 8px)` : "auto";
};
$("plot").onpointerleave = () => { $("tip").hidden = $("there").hidden = true; };

// ---- Buttons and keys

$("auto").onchange = () => {
  auto = $("auto").value;
  own = false;
  chosen = [];
  curves = null;
  told = "";
  refresh();
};
$("days").onchange = () => { told = ""; refresh(); };
$("broke").onclick = () => { own = true; chosen = [data.break.good, data.break.bad]; look(); };
$("play").onclick = toggle;
$("speed").onchange = () => clock.run(Number($("speed").value));
$("camera").onchange = showFilms;
$("value").onchange = () => {
  const name = $("value").value.trim();
  if (!name) return;
  try { localStorage.setItem("compare.value", name); } catch { }
  $("value").blur();
  showCurves(name);
};
$("value").onfocus = () => $("value").select();
window.addEventListener("resize", () => { if (curves && data) drawCurves(); });
// A mouse's click leaves no focus behind. The Driver Station hears Space and Enter from every window, and nobody who
// wants it to hear them should press a button here as well.
document.addEventListener("click", event => { if (event.detail) event.target.closest("button")?.blur(); });
document.addEventListener("keydown", event => {
  if (event.ctrlKey || event.metaKey || event.altKey || event.target.matches("select, input")) return;
  const step = { ArrowLeft: event.shiftKey ? -10 : -1, ArrowRight: event.shiftKey ? 10 : 1, j: -10, l: 10 }[event.key];
  if (event.key === "k") toggle();
  else if (step) seek(at() + step);
  else if (event.key === "," || event.key === ".") {
    const direction = event.key === "," ? -1 : 1, film = films.find(film => player.covers?.(film, at()));
    clock?.pause();
    if (film && clock.step) clock.step(direction, film); else seek(at() + direction * PICTURE);
    showTime();
  } else if (event.key !== " ") return;
  event.preventDefault();
});
customElements.whenDefined("viewer-bar").then(() => { document.querySelector("viewer-bar").at = () => Math.max((runs.get(chosen[0])?.at || 0) + at(), 0); });

await refresh();
setInterval(refresh, 4000);

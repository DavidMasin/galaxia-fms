// A match's films and what the robots did, on one time line. A click on a graph brings the films to that moment. Every
// time here is in seconds since the recording's start; robots.json says where each robot's match log begins on it.

import { noFilm } from "/static/common.js";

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

const SAMPLE = 0.5;      // Seconds between two samples of a match log.
const HOLE = 3 * SAMPLE; // With more than this between two samples there is no line from one to the other.
const BEFORE = 2;        // A moment is shown from a little earlier, to see how it came to it.

const GRAPHS = [
  { id: "battery", name: "Battery", unit: "V", digits: 1, range: (low, high) => [Math.min(5, Math.floor(low)), Math.max(13, Math.ceil(high))] },
  { id: "tripMs", name: "Trip time", unit: "ms", digits: 0, range: (low, high) => [0, Math.max(20, Math.ceil(high / 10) * 10)] },
  { id: "lost", name: "Lost packets", unit: "", digits: 0, bars: true, range: (low, high) => [0, Math.max(5, high)] },
];

let list = [], recording = null, robots = [], chosen = null, risk = 0;
let films = [], places = [], at = 0, last = 0, playing = false, speed = 1, opening = 0;

const x = time => time / recording.seconds * 100;

function say(text) {
  $("message").textContent = text;
  $("message").hidden = !text;
}

// ---- Choosing a recording

async function refresh() {
  try {
    const answer = await fetch("/recordings.json", { signal: AbortSignal.timeout(5000) });
    if (!answer.ok) throw new Error();
    list = (await answer.json()).recordings;
  } catch {
    if (!recording) say("The camera program on this computer does not answer.");
    return;
  }
  const done = list.filter(one => !one.going_on);
  const told = JSON.stringify(done.map(one => [one.id, one.robot_log]));
  if (told !== refresh.told) {
    refresh.told = told;
    $("which").replaceChildren(...done.map(one => make("option", { value: one.id },
      `${one.match}, ${new Date(one.started).toLocaleString([], { dateStyle: "short", timeStyle: "short" })}${one.robot_log ? "" : " (no robot data)"}`)));
    if (recording) $("which").value = recording.id;
  }
  if (!recording) {
    const wanted = new URLSearchParams(location.search).get("id");
    const first = wanted ? done.find(one => one.id === wanted) : done.find(one => one.robot_log) || done[0];
    if (first) return open(first);
    say(!wanted ? "Nothing has been recorded yet." : list.some(one => one.id === wanted) ?
      "This one is still being recorded. It opens here when it has ended." : "There is no such recording any more. Choose another one.");
    if (wanted && !list.some(one => one.id === wanted)) $("which").value = "";
  } else if (!recording.robot_log) {
    // The robots' data comes some seconds after the match. The films go on meanwhile.
    const now = done.find(one => one.id === recording.id);
    if (now?.robot_log) { recording = now; await readRobots(opening); }
  }
}

async function open(one) {
  const mine = ++opening;
  pause();
  recording = one;
  robots = [];
  chosen = null;
  $("which").value = one.id;
  history.replaceState(null, "", "?id=" + encodeURIComponent(one.id));
  document.title = `${one.match}: film and robot data`;
  $("sides").replaceChildren(...one.alliances.map(({ name, color, score, teams }) => {
    const side = make("span", { className: "side" }, `${name} ${teams.join(", ")}: ${score}`);
    side.style.setProperty("--side", color);
    return side;
  }).flatMap(side => [side, "  "]));
  $("main").hidden = $("line").hidden = false;
  showFilms();
  at = Math.max(films.length ? Math.min(...films.map(film => film.starts)) : 0, 0);
  show();
  await readRobots(mine);
}

async function readRobots(mine) {
  let data = null;
  if (recording.robot_log) {
    try {
      const answer = await fetch(`/recordings/${encodeURIComponent(recording.id)}/robots.json`);
      if (answer.ok) data = await answer.json();
    } catch { }
  }
  if (mine !== opening) return; // Another recording was chosen in the meantime.
  say(data ? "" : recording.robot_log ? "The robots' data of this recording could not be read." :
    "There is no robot data for this recording. The FMS gives it some seconds after a match. Practice by the field app's timer has none, as the FMS does not run then.");
  if (data?.clock_unknown) say("The clocks of the FMS's computer and this one were compared only after this was recorded. If one was set in between, the graphs are off by as much against the film.");
  risk = data?.brownout_risk_volts || 0;
  // A long recording can have several matches, and a robot can be in more than one.
  const byTeam = new Map();
  for (const { team, starts_at, samples, report, station } of data?.robots || []) {
    if (!byTeam.has(team)) byTeam.set(team, { team, station, plays: [] });
    byTeam.get(team).plays.push({ start: starts_at, samples, report, times: samples.time.map(time => time + starts_at) });
  }
  robots = [...byTeam.values()];
  for (const robot of robots) robot.color = recording.alliances.find(({ teams }) => teams.includes(robot.team))?.color || "";
  // As in the match, one alliance after the other.
  const side = robot => recording.alliances.findIndex(({ teams }) => teams.includes(robot.team));
  robots.sort((a, b) => side(a) - side(b));
  const trouble = robot => Math.max(...robot.plays.map(({ report }) => ["good", "watch", "poor"].indexOf(report.verdict)));
  chosen = robots.reduce((worst, robot) => !worst || trouble(robot) > trouble(worst) ? robot : worst, null);
  show();
}

function choose(robot) {
  chosen = robot;
  show();
}

// ---- What is measured

// The sample of a robot at a moment: its play and its place there, or null when no match ran.
function sampleAt(robot, time) {
  for (const play of robot.plays) {
    const { times } = play;
    if (!times.length || time < times[0] - SAMPLE || time > times.at(-1) + SAMPLE) continue;
    let low = 0, high = times.length - 1;
    while (low < high) {
      const middle = (low + high + 1) >> 1;
      if (times[middle] <= time) low = middle; else high = middle - 1;
    }
    return { play, i: low };
  }
  return null;
}

const stateAt = (robot, time) => {
  const found = sampleAt(robot, time);
  return found ? STATES[stateOf(found.play.samples, found.i)].name : "No match";
};

function valueAt(robot, graph, time) {
  const found = robot && sampleAt(robot, time), value = found?.play.samples[graph.id][found.i];
  return value == null ? "–" : `${value.toFixed(graph.digits)}${graph.unit && " " + graph.unit}`;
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

// ---- Drawing

function show() {
  showAbout();
  showRows();
  settle();
}

function showAbout() {
  const parts = [];
  const moments = recording.marks.map(({ at, kind, text }) => ({ at, kind, text }));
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
  }
  moments.sort((a, b) => a.at - b.at);
  if (moments.length) {
    parts.push(make("div", { className: "moments" }, ...moments.map(({ at, kind, text }) =>
      make("button", { className: kind, onclick: () => seek(kind === "phase" ? at : at - BEFORE) }, make("span", {}, minutes(at)), text))));
  }
  $("about").replaceChildren(...parts);
}

// A row's drawing is 100 wide whatever the window's width is; only what must not be stretched is placed in percent.
function row(label, height) {
  const drawing = draw("svg", { height, "aria-hidden": "true" });
  return { element: make("div", { className: "row" }, label, drawing), drawing };
}

function showRows() {
  const rows = [], shown = new Set();

  const top = row(make("span", {}, make("small", {}, "Match")), 34);
  const phases = recording.marks.filter(({ kind }) => kind === "phase" || kind === "end");
  phases.forEach((mark, i) => {
    if (mark.kind === "end") return;
    const from = x(mark.at), until = x(phases[i + 1]?.at ?? recording.seconds);
    const box = draw("svg", { x: `${from}%`, width: `${Math.max(until - from, 0)}%`, height: 20 });
    box.append(draw("rect", { width: "100%", height: 20, rx: 4, fill: "#29363d", stroke: "#151e23", "stroke-width": 2 }), draw("text", { x: 7, y: 14, class: "name" }, mark.text));
    top.drawing.append(box);
  });
  for (const { at, kind } of recording.marks) {
    if (kind === "phase" || kind === "end") continue;
    const place = draw("svg", { x: `${x(at)}%`, y: 21, overflow: "visible" });
    place.append(kind === "foul" ? draw("path", { d: "M0 1 L5 11 L-5 11 Z", fill: "var(--red)" }) :
      kind === "marked" ? draw("path", { d: "M0 0 L6 6 L0 12 L-6 6 Z", fill: "var(--amber)" }) :
        draw("circle", { cy: 6, r: kind === "score" ? 2.5 : 4, fill: kind === "score" ? "#c3cbdb" : "none", stroke: "#c3cbdb" }));
    top.drawing.append(place);
  }
  rows.push(top.element);

  for (const robot of robots) {
    robot.now = make("small");
    const button = make("button", { className: "robot", onclick: () => choose(robot), title: "Show this robot in the graphs" }, make("i"), String(robot.team), robot.now);
    button.setAttribute("aria-pressed", robot === chosen);
    if (robot.color) button.style.setProperty("--side", robot.color);
    const { element, drawing } = row(button, 22);
    for (const { samples, times } of robot.plays) {
      for (let i = 0, from = 0; i < times.length; i++) {
        const state = stateOf(samples, from);
        if (i + 1 < times.length && stateOf(samples, i + 1) === state && times[i + 1] - times[i] < HOLE) continue;
        const until = i + 1 < times.length && times[i + 1] - times[i] < HOLE ? times[i + 1] : times[i] + SAMPLE;
        drawing.append(draw("rect", { x: `${x(times[from])}%`, width: `${x(until - times[from])}%`, y: 5, height: 12, fill: STATES[state].fill }));
        shown.add(state);
        from = i + 1;
      }
    }
    rows.push(element);
  }

  for (const graph of robots.length ? GRAPHS : []) {
    const values = robots.flatMap(({ plays }) => plays.flatMap(({ samples }) => samples[graph.id])).filter(value => value != null);
    const [low, high] = graph.range(Math.min(...values, Infinity), Math.max(...values, -Infinity));
    if (!values.length || !(high > low)) continue;
    const height = 74, y = value => 8 + (height - 16) * (1 - (value - low) / (high - low));
    graph.now = make("b");
    const { element, drawing } = row(make("div", {}, graph.name, graph.now), height);
    for (const tick of [low, high]) {
      drawing.append(draw("line", { x1: 0, x2: "100%", y1: y(tick), y2: y(tick), class: "grid" }));
    }
    if (graph.id === "battery" && risk > low && risk < high) drawing.append(draw("line", { x1: 0, x2: "100%", y1: y(risk), y2: y(risk), class: "low" }));
    const inside = draw("svg", { width: "100%", height, viewBox: `0 0 100 ${height}`, preserveAspectRatio: "none" });
    for (const robot of [...robots.filter(other => other !== chosen), chosen]) {
      let path = "";
      for (const { samples, times } of robot.plays) {
        let before = -Infinity;
        samples[graph.id].forEach((value, i) => {
          if (graph.bars) {
            if (value > 0 && robot === chosen) drawing.append(draw("rect", { x: `${x(times[i] - SAMPLE)}%`, width: `${x(SAMPLE)}%`, y: y(value), height: y(0) - y(value), class: "lost" }));
            return;
          }
          if (value == null) return;
          path += `${times[i] - before < HOLE ? "L" : "M"}${x(times[i]).toFixed(3)} ${y(value).toFixed(1)}`;
          before = times[i];
        });
      }
      if (path) inside.append(draw("path", { d: path, class: robot === chosen ? "chosen" : "others", "vector-effect": "non-scaling-stroke" }));
    }
    drawing.append(inside);
    // The numbers last, over the lines.
    for (const tick of [low, high]) drawing.append(draw("text", { x: 3, y: y(tick) + (tick === low ? -3 : 11) }, `${tick}${graph.unit && " " + graph.unit}`));
    if (graph.id === "battery" && risk > low && risk < high) drawing.append(draw("text", { x: "100%", dx: -4, y: y(risk) - 3, "text-anchor": "end" }, `Below ${risk} V it can brown out`));
    rows.push(element);
  }

  const axis = row(make("small", {}, "Time in the film"), 18);
  const step = [5, 10, 15, 30, 60, 120, 300, 600, 1800].find(step => recording.seconds / step <= 14) || 3600;
  for (let time = 0; time < recording.seconds; time += step) {
    axis.drawing.append(draw("text", { x: `${x(time)}%`, y: 13, "text-anchor": time ? "middle" : "start" }, minutes(time)));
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
  const key = Object.entries(STATES).filter(([id]) => shown.has(id)).map(([, { name, fill, key }]) => make("span", {}, color(key || fill), name));
  if (chosen) key.push(make("span", {}, color("var(--chosen)"), String(chosen.team)));
  if (robots.length > 1) key.push(make("span", {}, color("var(--others)"), "The other robots"));
  $("key").replaceChildren(...key);
}

// ---- The place in time

const now = make("div", { id: "now" }), there = make("div", { id: "there", hidden: true }), tip = make("div", { id: "tip", hidden: true });
const plot = make("div", { id: "plot", tabIndex: 0, role: "slider", ariaLabel: "Time in the film", ariaValueMin: 0 }, now, there, tip);

const timeAt = event => {
  const { left, width } = plot.getBoundingClientRect();
  return Math.min(Math.max((event.clientX - left) / width, 0), 1) * recording.seconds;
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
    lines.push(`${chosen.team}: ${stateAt(chosen, time)}`, ...GRAPHS.map(graph => `${graph.name}: ${valueAt(chosen, graph, time)}`));
  }
  const near = recording.marks.filter(mark => mark.kind !== "phase" && Math.abs(mark.at - time) * plot.clientWidth < 7 * recording.seconds);
  lines.push(...near.map(mark => `${exact(mark.at)} ${mark.text}`));
  tip.textContent = lines.join("\n");
  tip.hidden = there.hidden = false;
  there.style.left = `${x(time)}%`;
  const right = time > recording.seconds / 2;
  tip.style.left = right ? "auto" : `${x(time)}%`;
  tip.style.right = right ? `${100 - x(time)}%` : "auto";
};
plot.onpointerleave = () => { tip.hidden = there.hidden = true; };

function seek(time) {
  at = Math.min(Math.max(time, 0), recording.seconds);
  last = performance.now();
  settle();
}

// ---- The films, kept together on one clock

function showFilms() {
  for (const { video } of films) { video.removeAttribute("src"); video.load(); }
  films = [];
  places = []; // One for each camera. One that dropped and came back has several films, one after the other.
  const figures = [...new Set(recording.cameras.map(camera => camera.name))].map(name => {
    const own = recording.cameras.filter(camera => camera.name === name);
    const gap = make("p", { className: "gap" });
    const its = own.filter(camera => camera.file).map(({ file, starts_at, seconds }) =>
      ({ video: make("video", { muted: true, playsInline: true, preload: "auto", src: file }), starts: starts_at, seconds }));
    films.push(...its);
    places.push({ gap, its, name });
    const figure = make("figure", { title: "Click for this camera alone, or all of them" }, gap, ...its.map(({ video }) => video), make("figcaption", {}, name));
    figure.onclick = () => {
      const alone = figures.some(other => other !== figure && !other.hidden);
      for (const other of figures) other.hidden = alone && other !== figure;
      columns();
    };
    return figure;
  });
  const columns = () => {
    const count = figures.filter(figure => !figure.hidden).length;
    $("films").style.gridTemplateColumns = `repeat(${count > 3 ? Math.ceil(Math.sqrt(count)) : count || 1}, minmax(0, 1fr))`;
  };
  $("films").replaceChildren(...figures);
  columns();
}

const covers = ({ video, starts, seconds }) => at >= starts && at <= starts + (video.duration || seconds || Infinity) && !video.error;

// Brings every film to the clock: its speed, whether it runs, and its place when it has drifted.
function settle() {
  for (const { gap, its, name } of places) {
    gap.hidden = its.some(covers);
    if (!gap.hidden) gap.textContent = noFilm(recording, name, at);
  }
  for (const film of films) {
    const { video, starts } = film, mine = at - starts, over = !covers(film);
    video.style.visibility = over ? "hidden" : "";
    video.playbackRate = speed;
    if (!over && !video.seeking && Math.abs(video.currentTime - mine) > (playing ? 0.25 : 0.04)) video.currentTime = mine;
    if (playing && !over) { if (video.paused) video.play().catch(() => {}); } else if (!video.paused) video.pause();
  }
  now.style.left = `${x(at)}%`;
  $("time").textContent = `${exact(at)} of ${minutes(recording.seconds)}`;
  plot.ariaValueMax = recording.seconds;
  plot.ariaValueNow = at;
  plot.ariaValueText = exact(at);
  for (const robot of robots) if (robot.now) robot.now.textContent = stateAt(robot, at);
  for (const graph of GRAPHS) if (graph.now) graph.now.textContent = valueAt(chosen, graph, at);
}

function pause() {
  playing = false;
  $("play").textContent = "Play";
  for (const { video } of films) video.pause();
}

function toggle() {
  if (!recording) return;
  if (playing) return pause();
  if (at >= recording.seconds - 0.05) at = 0;
  playing = true;
  last = performance.now();
  $("play").textContent = "Pause";
  settle();
}

setInterval(() => {
  if (!recording) return;
  if (playing) {
    const time = performance.now();
    // Where one film has to load, all wait for it.
    if (!films.some(film => covers(film) && !film.video.ended && film.video.readyState < 3)) {
      at = Math.min(at + (time - last) / 1000 * speed, recording.seconds);
    }
    last = time;
    if (at >= recording.seconds) pause();
  }
  settle(); // Also while paused: a film can only go to the next place when it has reached the last one.
}, 100);

$("play").onclick = toggle;
$("speed").onchange = () => { speed = Number($("speed").value); settle(); };
$("which").onchange = () => { const one = list.find(one => one.id === $("which").value); if (one) open(one); };
document.addEventListener("keydown", event => {
  if (!recording || event.ctrlKey || event.metaKey || event.altKey || event.target.matches("select")) return;
  if (event.key === " " && !event.target.matches("button")) toggle();
  else if (event.key === "ArrowLeft") seek(at - (event.shiftKey ? 0.1 : 1));
  else if (event.key === "ArrowRight") seek(at + (event.shiftKey ? 0.1 : 1));
  else return;
  event.preventDefault();
});

await refresh();
setInterval(refresh, 3000);

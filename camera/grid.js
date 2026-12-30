// Every camera at once, on one clock: a recording's films, what the cameras see now, and their last minute.
//
// Space and Enter do nothing here on purpose: the FIRST Driver Station hears them from any window, one as the emergency
// stop and the other as disable. For the same reason a button does not keep the keyboard after a click.

import { getJSON, make, noFilm } from "/static/common.js";
import { FilmClock, Player, covers, tapeFilm } from "/static/player.js";
import { Strip, fromMatchLogs, minutes } from "/recordings/grid_strip.js";

const $ = id => document.getElementById(id);
const GAP = 6, WIDE = 16 / 9;
const SMALLEST = 150;      // Narrower than this nothing can be seen in a picture, so the wall scrolls instead.
const MOST_AT_ONCE = 9;    // And with more cameras than this, too.
const BEFORE = 2;          // A mark is shown from a little earlier, to see how it came to it.
const LAYOUTS = ["all", "big", "one", "2", "3", "4"];

let mode = "";             // recording, live, or back: the last minute of the live cameras.
let recording = null, list = [], opening = 0, message = [];
let layout = "all", large = null, order = [];
let foreign = "";          // The address of the values of a log file that somebody opened; they stand in place of the recording's own.
let parts = [], shift = 0; // What the robot told, and what the log was moved by against the films.
let zero = 0;              // While looking back: the clock's 0, in milliseconds since 1970.
let previews = null;
let openShare = null;      // Saves a clip to share, from a camera program that has it.
let small = null;          // Where a film's whole pictures are, from a camera program that knows.
let evening = null;        // The evening's strip, where the camera program has it.
const tiles = new Map(), labels = new Map();

const clock = new FilmClock({ ontick: moved, onend: ended });
const framed = window !== window.top; // The page that opens a log file has this one in a frame, under its own bar.
const strip = new Strip($("strip"), { onseek: at => seek(at), ondrag: drag, onmoment: at => seek(at - BEFORE) });

const tell = (kind, detail = {}) => window.dispatchEvent(new CustomEvent("grid:" + kind, { detail: { id: recording?.id ?? null, at: clock.at, ...detail } }));

function say(...what) {
  message = what.filter(Boolean);
  $("message").replaceChildren(...message);
  $("message").hidden = !message.length;
}

// ---- The wall

class Tile {
  constructor(name) {
    this.name = name;
    this.films = [];
    this.none = make("div", { className: "none" });
    this.late = make("span", { className: "late", hidden: true });
    this.label = make("span", { className: "name" });
    this.covers = make("div");
    this.element = make("div", { className: "tile", title: "Click: this one large, and back" }, this.covers, this.none, this.late, this.label);
    this.element.onclick = () => enlarge(this.name);
    $("wall").append(this.element);
    this.seen = true;
    watcher.observe(this.element);
  }

  // Films lie one over the other: a camera that went away and came back has several.
  hold(films) {
    this.films = films;
    this.covers.before(...films.map(({ video }) => video));
  }

  live() {
    this.player = new Player(this.element, this.name);
    this.covers.before(this.player.video, this.player.image);
  }

  // Only what can be seen is played: every camera takes work of this computer.
  want(yes) {
    this.wanted = yes;
    for (const film of this.films) film.wanted = yes;
    if (this.player) if (yes && !document.hidden) this.player.start(); else this.player.stop();
  }

  text(text) {
    if (this.said !== text) this.none.textContent = this.said = text;
    this.none.hidden = !text;
  }

  // What stands in the place of the picture, at a moment of the clock.
  now(at) {
    if (this.player) return;
    const film = this.films.find(film => covers(film, at));
    this.cover(film?.video);
    for (const { video } of this.films) video.style.visibility = video === film?.video ? "" : "hidden";
    if (!film) {
      const broken = this.films.some(({ video, starts, last }) => video.error && at >= starts && at < starts + last);
      return this.text(broken ? "This film could not be played." : this.problem || (recording ? noFilm(recording, this.name, at) : "No pictures of this moment"));
    }
    this.text(film.video.readyState < 2 ? "Loading..." : "");
    this.late.hidden = !film.slow;
    this.late.textContent = "Loading, the others go on";
  }

  get blur() { return this.unblurred ? null : blurs[this.name]; }

  name_(number) {
    const words = [labels.get(this.name) || this.name, this.waits && "Not blurred yet", this.blur?.faces && !this.blurred && "Faces are not blurred here"];
    this.label.replaceChildren(...(number <= 9 ? [make("i", {}, number)] : []), words.filter(Boolean).join(" · "));
  }

  // Covers what somebody chose to blur, where the picture itself is not blurred: live, and before a film's blurred copy
  // is made. Faces move, and only the copy can have them blurred.
  cover(media) {
    const areas = this.blurred ? [] : this.blur?.areas || [], w = media?.videoWidth || media?.naturalWidth || 16, h = media?.videoHeight || media?.naturalHeight || 9;
    const W = this.element.clientWidth, H = this.element.clientHeight, told = JSON.stringify([areas, w, h, W, H]);
    if (told === this.covered) return;
    this.covered = told;
    const scale = Math.min(W / w, H / h), left = (W - w * scale) / 2, top = (H - h * scale) / 2;
    this.covers.replaceChildren(...areas.map(area => {
      const cover = make("div", { className: "cover" });
      Object.assign(cover.style, { left: `${left + area.x * w * scale}px`, top: `${top + area.y * h * scale}px`, width: `${area.width * w * scale}px`, height: `${area.height * h * scale}px` });
      return cover;
    }));
  }

  remove() {
    watcher.unobserve(this.element);
    this.player?.stop();
    this.element.remove();
  }
}

const watcher = new IntersectionObserver(changes => {
  for (const { target, isIntersecting } of changes) {
    const tile = [...tiles.values()].find(({ element }) => element === target);
    if (tile) tile.seen = isIntersecting;
  }
  wantSeen();
}, { root: $("wall"), rootMargin: "60px" });

function wantSeen() {
  for (const tile of tiles.values()) tile.want(tile.seen && !tile.element.hidden);
}

function clearWall() {
  for (const tile of tiles.values()) tile.remove();
  tiles.clear();
  order = [];
}

function arrange() {
  const wall = $("wall"), H = wall.clientHeight;
  if (large && !tiles.has(large)) large = null;
  const alone = (layout === "big" || layout === "one") && order.length;
  const main = alone ? large || order[0] : null;
  const place = (name, x, y, w) => {
    const { element } = tiles.get(name);
    element.hidden = false;
    element.classList.toggle("large", name === main);
    Object.assign(element.style, { left: `${x}px`, top: `${y}px`, width: `${w}px`, height: `${w / WIDE}px` });
  };
  // Rows of so many, each in the middle, from a place on. Gives how high they are.
  const rows = (names, columns, w, left, top, W) => {
    names.forEach((name, i) => {
      const row = Math.floor(i / columns), inRow = Math.min(columns, names.length - row * columns);
      place(name, left + (W - inRow * w - GAP * (inRow - 1)) / 2 + i % columns * (w + GAP), top + row * (w / WIDE + GAP), w);
    });
    return Math.ceil(names.length / columns) * (w / WIDE + GAP) - GAP;
  };
  // The largest pictures that so many cameras can have in a room.
  const best = (count, W, H) => {
    let found = { w: 0, columns: 1 };
    for (let columns = 1; columns <= count; columns++) {
      const lines = Math.ceil(count / columns);
      const w = Math.min((W - GAP * (columns - 1)) / columns, (H - GAP * (lines - 1)) / lines * WIDE);
      if (w > found.w) found = { w, columns };
    }
    return found;
  };
  wall.style.overflowY = "hidden";
  const W = wall.clientWidth;
  if (W && H && order.length) {
    if (layout === "one") {
      for (const name of order) tiles.get(name).element.hidden = name !== main;
      const w = Math.min(W, H * WIDE);
      place(main, (W - w) / 2, (H - w / WIDE) / 2, w);
    } else if (main && order.length > 1) {
      const others = order.filter(name => name !== main);
      // Beside the large one or under it, whichever leaves it larger, in as many lines as it takes to see something.
      let found = null;
      for (const beside of [true, false]) {
        for (const share of [0.18, 0.24, 0.3, 0.36]) {
          const [w, h] = beside ? [W * share, H] : [W, H * share], small = best(others.length, w, h);
          const room = beside ? Math.min(W - w - GAP, H * WIDE) : Math.min(W, (H - h - GAP) * WIDE);
          const worth = room * Math.min(small.w / 150, 1) + small.w / 3;
          if (!found || worth > found.worth) found = { worth, beside, w, h, small, room };
        }
      }
      const { beside, w, h, small, room } = found, left = beside ? W - w : 0, top = beside ? 0 : H - h;
      place(main, ((beside ? W - w - GAP : W) - room) / 2, ((beside ? H : H - h - GAP) - room / WIDE) / 2, room);
      const high = Math.ceil(others.length / small.columns) * (small.w / WIDE + GAP) - GAP;
      rows(others, small.columns, small.w, left, top + (h - high) / 2, w);
    } else {
      let fits = best(Math.min(order.length, MOST_AT_ONCE), W, H);
      if (Number(layout)) fits = { columns: Number(layout), w: (W - GAP * (layout - 1)) / layout };
      else if (fits.w < SMALLEST) { const columns = Math.max(Math.floor(W / SMALLEST), 1); fits = { columns, w: (W - GAP * (columns - 1)) / columns }; }
      const high = Math.ceil(order.length / fits.columns) * (fits.w / WIDE + GAP) - GAP;
      if (high > H + 1) {
        wall.style.overflowY = "auto";
        const inner = wall.clientWidth;
        rows(order, fits.columns, Math.min(fits.w, (inner - GAP * (fits.columns - 1)) / fits.columns), 0, 0, inner);
      } else {
        rows(order, fits.columns, fits.w, 0, (H - high) / 2, W);
      }
    }
  }
  $("layout").value = layout;
  $("empty").hidden = order.length > 0;
  wantSeen();
}

function choose(which, name = large) {
  layout = LAYOUTS.includes(which) ? which : "all";
  large = name;
  arrange();
  address();
  clock.seek(clock.at); // One that comes into sight has to find its place.
}

function enlarge(name) {
  if ((layout === "big" || layout === "one") && (large || order[0]) === name) choose("all", null);
  else choose(layout === "one" ? "one" : "big", name);
}

const number = () => order.forEach((name, i) => tiles.get(name).name_(i + 1));

async function readLabels() {
  const [{ cameras }] = await Promise.all([getJSON("/cameras.json"), readBlur()]);
  for (const { name, label } of cameras) labels.set(name, label || name);
  return cameras;
}

let blurs = {}, blurRead = 0;

// What somebody chose to blur. A camera program that knows no blur has none.
async function readBlur() {
  if (Date.now() - blurRead > 5000) {
    blurRead = Date.now();
    blurs = await fetch("/blur.json").then(answer => answer.ok ? answer.json() : {}).then(({ cameras }) => cameras || {}, () => blurs);
  }
}

// ---- A recording

const title = one => [one.match, one.run?.part, one.started && new Date(one.started).toLocaleString([], { dateStyle: "medium", timeStyle: "medium" })].filter(Boolean).join(", ");

function enter(what) {
  mode = what;
  document.title = what === "recording" ? "All cameras" : "Live cameras";
  document.body.classList.toggle("live", what === "live");
  more(false);
  $("title").className = what === "live" ? "live-dot" : "";
  $("to-live").hidden = what !== "recording";
  $("to-recordings").hidden = what === "recording";
  $("strip").hidden = what === "live";
  $("back30").hidden = what === "recording";
  $("now").hidden = what !== "back";
  const plays = ["play", "earlier", "later", "picture-back", "picture-on", "speed", "time"], marks = ["moment-back", "moment-on", "moment"];
  for (const id of plays) $(id).hidden = what === "live";
  for (const id of [...marks, "copy"]) $(id).hidden = what !== "recording";
  $("add").hidden = $("shift-label").hidden = true;
  $("in-studio").hidden = what !== "recording";
  $("share").hidden = what !== "recording" || !openShare;
  document.querySelector("mark-button").where = what === "recording" ? () => ({ id: recording?.id, at: clock.at }) : undefined;
  document.querySelector("viewer-bar").setAttribute("page", what === "recording" ? "grid" : "live");
  say();
}

async function open(id, { at, play = false } = {}) {
  const mine = ++opening;
  if (!list.some(one => one.id === id && !one.going_on)) await readList();
  if (mine !== opening) return false;
  const one = list.find(one => one.id === id);
  if (!one || one.going_on) {
    say(one ? "This one is still being recorded. It opens here when it has ended." : "There is no such recording on this computer. Choose another one.");
    if (one) waitFor = { id, at, play };
    return false;
  }
  if (recording?.id && recording.id !== id) [foreign, shift] = ["", 0];
  return show(one, mine, at, play);
}

// A log file whose time no camera filmed. What it says has its own length and title.
async function openLog(at, play) {
  const mine = ++opening;
  enter("recording");
  const { title = "A log file", seconds = 1 } = await getJSON(foreign, 60000).catch(() => ({}));
  if (mine === opening) await show({ id: "", match: title, seconds, cameras: [], marks: [], robot_data: true }, mine, at, play);
}

async function show(one, mine, at, play) {
  waitFor = null;
  enter("recording");
  recording = one;
  parts = [];
  for (const element of document.querySelectorAll("viewer-bar, studio-button")) element.setAttribute("recording", one.id);
  $("title").textContent = title(one);
  document.title = `${title(one)}: all cameras`;
  clearWall();
  if (framed) $("title").textContent = ""; else $("title").prepend("Recorded: ");
  const films = [];
  for (const name of [...new Set(one.cameras.map(({ name }) => name))]) {
    const tile = new Tile(name), own = one.cameras.filter(camera => camera.name === name && camera.file).map(({ file, starts_at, seconds }) => {
      const video = make("video", { muted: true, playsInline: true, preload: "auto", src: file.replace("/recordings/", "/recordings/grid/film/") });
      const film = { video, starts: starts_at, first: 0, last: seconds || Infinity };
      // The file knows better. A film ends a little after its last picture, and there it would only stop.
      video.onloadedmetadata = () => { if (Number.isFinite(video.duration)) film.last = video.duration; };
      return film;
    });
    tile.hold(own);
    // A film whose blurred copy is there is that copy, and one that needs none says nothing.
    const blur = one.cameras.filter(camera => camera.name === name).map(({ blur }) => blur).filter(Boolean);
    tile.waits = blur.some(({ state }) => state !== "ready");
    tile.unblurred = !blur.length;
    tile.blurred = !!blur.length && !tile.waits;
    films.push(...own);
    tiles.set(name, tile);
    order.push(name);
  }
  number();
  $("empty").textContent = "No camera filmed this. What the robot told is below.";
  arrange();
  // Each film begins at a whole picture, a little after the recording or before it. This is where all of them have begun.
  const starts = films.map(({ starts }) => starts), begins = Math.max(...starts.filter(starts => starts < 3), -1);
  // Films have some seconds from before the recording's 0, which is when the robot was enabled.
  clock.load(films, Math.min(0, ...starts), one.seconds, Number.isFinite(at) ? at : begins > 0 ? begins + 0.01 : 0);
  readLabels().then(number, () => {});
  small = null;
  if (previews && one.id) previews(one.id).then(found => { if (mine === opening) small = found; }, () => {});
  showStrip();
  tell("open");
  address();
  if (play) start();
  await readValues(mine);
  return true;
}

const own = file => `/recordings/${encodeURIComponent(recording.id)}/${file}`;

async function readValues(mine) {
  const one = recording, problems = [], found = [];
  if (foreign || one.robot_data) {
    const told = await getJSON(foreign || own("robot.json"), 60000).catch(() => null);
    if (!told) problems.push(foreign ? "The log file is not open any more. Choose it again." : "What the robot told could not be read.");
    if (told?.clock_unknown) problems.push("The clocks of the FMS's computer and this one were compared only after this was recorded. If one was set in between, the values are off by as much against the film.");
    found.push(...told?.recordings || []);
  }
  if (!found.length && !foreign && one.robot_log) found.push(...fromMatchLogs(await getJSON(own("robots.json"), 20000).catch(() => null)));
  if (mine !== opening) return;
  parts = found;
  if (problems.length) say(problems.join(" "));
  showStrip();
}

function showStrip() {
  strip.show({ from: clock.from, seconds: clock.to, marks: recording.marks || [], run: recording.run, parts, shift });
  const names = [...strip.names().keys()];
  $("add").hidden = !names.length;
  $("names").replaceChildren(...names.map(name => make("option", { value: name })));
  $("moment-back").disabled = $("moment-on").disabled = !strip.moments.length;
  $("shift-label").hidden = !foreign;
  showShift();
  strip.now(clock.at);
  arrange(); // The wall has what the strip leaves.
}

async function addValue(name) {
  const mine = opening;
  if (!strip.names().has(name)) return say(`There is no value "${name}" here.`);
  try {
    for (const part of parts) {
      if (part.series.some(series => series.name === name) || !part.names?.some(one => one.name === name)) continue;
      part.series.push(await getJSON((foreign ? foreign.replace(/[^/]*$/, "value") : own("value")) + `?${new URLSearchParams({ robot: part.id, name })}`, 40000));
    }
  } catch (problem) { return say(problem.message); }
  if (mine !== opening) return;
  strip.add(name);
  arrange();
}

// The robot's clock is not this computer's, so a person can move a log file against the films.
function showShift() {
  $("shift").value = shift;
  $("shift-text").textContent = `${shift < 0 ? "−" : "+"}${Math.abs(shift).toFixed(2)} s`;
}

$("shift").oninput = () => {
  shift = Number($("shift").value);
  strip.shift(shift);
  showShift();
  tell("shift", { shift });
};
$("shift").onchange = () => { address(); $("shift").blur(); };

async function readList() {
  try { list = (await getJSON("/recordings.json", 5000)).recordings; } catch { say("The camera program on this computer does not answer."); }
}

let waitFor = null; // Asked for, and still being recorded.

async function refresh() {
  if (mode === "recording" || waitFor) {
    const before = recording;
    const all = await getJSON("/recordings.json", 5000).catch(() => null);
    if (all) list = all.recordings;
    const asked = waitFor && list.find(one => one.id === waitFor.id);
    if (asked && !asked.going_on) await open(asked.id, waitFor);
    // What the robot told comes some seconds after the end. The films go on meanwhile.
    const now = before && recording === before && list.find(one => one.id === before.id);
    if (now && (now.robot_data !== before.robot_data || now.robot_log !== before.robot_log || now.marks.length !== before.marks.length)) {
      recording = now;
      await readValues(opening);
    }
  }
  setTimeout(refresh, 3000);
}

// ---- Live, and the last minute

async function live() {
  const mine = ++opening;
  waitFor = null;
  recording = null;
  enter("live");
  $("title").textContent = "Live cameras";
  clock.load([], 0, 0);
  clearWall();
  $("empty").textContent = "No camera sends anything now.";
  arrange();
  address();
  tell("open", { live: true });
  while (mine === opening) {
    try {
      const cameras = await readLabels();
      if (mine !== opening) return;
      showLive(cameras);
      if (message[0] === NO_ANSWER) say();
    } catch { if (mine === opening) say(NO_ANSWER); }
    await new Promise(done => setTimeout(done, 1000));
  }
}

const NO_ANSWER = "The camera program on this computer does not answer. The pictures may be old.";

function showLive(cameras) {
  // One that somebody turned off is not missing.
  const wanted = cameras.filter(({ state }) => state !== "off").map(({ name }) => name);
  if (wanted.join("/") !== order.join("/")) {
    for (const [name, tile] of tiles) if (!wanted.includes(name)) { tile.remove(); tiles.delete(name); }
    for (const name of wanted) if (!tiles.has(name)) { tiles.set(name, new Tile(name)); tiles.get(name).live(); }
    order = wanted;
    arrange();
  }
  number();
  for (const camera of cameras) {
    const tile = tiles.get(camera.name);
    if (!tile) continue;
    tile.player.hasVideo = camera.video !== false;
    const { showing, video } = tile.player;
    // From the moment it was taken to the screen, with what this page adds; see measureLate in page.js.
    const late = showing === "video" && camera.video_zero ? Date.now() - Date.parse(camera.video_zero) - video.currentTime * 1000 : (camera.late_ms || 0) - 1000;
    tile.text(!camera.live ? camera.problem || "Nothing comes from this camera." : showing === "nothing" && tile.wanted ? "Loading..." : "");
    tile.cover(tile.player.media);
    tile.late.hidden = !camera.live || late < 1000;
    tile.late.textContent = `${(late / 1000).toFixed(1)} s late`;
  }
}

// The last minute, from what the recorder keeps in its memory. Nothing has to be recorded for it.
async function lookBack() {
  if (mode === "back") return seek(clock.at - 30);
  if (mode !== "live") return;
  const names = [...order], mine = ++opening, now = Date.now();
  $("back30").disabled = true;
  zero = now - 60000;
  const films = await Promise.all(names.map(name => tapeFilm(name, zero).catch(problem => ({ problem: problem.message }))));
  $("back30").disabled = false;
  if (mine !== opening) return films.forEach(film => film.video?.removeAttribute("src"));
  if (films.every(film => film.problem)) {
    live();
    return say("There is nothing to look back at yet.");
  }
  clearWall();
  enter("back");
  $("title").textContent = "The last minute";
  names.forEach((name, i) => {
    const tile = new Tile(name);
    if (films[i].problem) tile.problem = films[i].problem; else tile.hold([films[i]]);
    tiles.set(name, tile);
    order.push(name);
  });
  number();
  strip.show({ seconds: 60, ends: now });
  arrange();
  // A camera that came just now has less than half a minute.
  const there = films.filter(film => !film.problem), begins = Math.min(...there.map(({ starts, first }) => starts + first));
  clock.load(there, 0, 60, Math.max(30, begins + 0.05));
  start();
}

// ---- Playing

function moved(at) {
  if (!mode || mode === "live") return;
  $("play").textContent = clock.playing ? "Pause" : "Play";
  $("time").textContent = mode === "back" ? new Date(zero + at * 1000).toLocaleTimeString("en-GB") : `${minutes(at, 1)} of ${minutes(clock.to)}`;
  for (const tile of tiles.values()) tile.now(at);
  strip.now(at);
  const near = mode === "recording" && strip.moments.findLast(moment => moment.at <= at + 0.05 && moment.at > at - 4);
  $("moment").textContent = near ? near.text : "";
  if (clock.playing) tell("time");
}

function ended() {
  if (mode === "back") return void live();
  address();
  tell("ended");
}

function start() { clock.play(); }

function pause() {
  clock.pause();
  address();
}

function toggle() {
  if (mode === "live") return;
  if (clock.playing) pause(); else start();
}

function seek(at) {
  if (mode === "live") return;
  clock.seek(at);
  address();
}

// While somebody drags, the films go only where they can show a picture at once, if the camera program knows where that is.
function drag(at) {
  const [name] = large ? [large] : order;
  seek(small?.whole(name, at) ?? at);
}

function step(count) {
  if (mode === "live") return;
  // By the pictures of the large one, or of the first that has one now.
  const names = large ? [large, ...order] : order;
  clock.step(count, names.flatMap(name => tiles.get(name).films).find(film => film.wanted !== false && covers(film, clock.at)));
  address();
}

function toMoment(way) {
  if (mode !== "recording") return;
  const starts = strip.moments.map(({ at }) => Math.max(at - BEFORE, clock.from));
  const next = way > 0 ? starts.find(start => start > clock.at + 0.05) : starts.findLast(start => start < clock.at - (clock.playing ? 1 : 0.05));
  if (next != null) seek(next);
}

function speedBy(way) {
  const place = $("speed").selectedIndex + way;
  if (place < 0 || place >= $("speed").options.length) return;
  $("speed").selectedIndex = place;
  clock.run(Number($("speed").value));
}

// A computer that is too slow leaves pictures out, and somebody should know that it is not the film.
let counted = 0, dropped = 0;
setInterval(() => {
  let all = 0, lost = 0;
  for (const { video } of clock.films) {
    const { totalVideoFrames, droppedVideoFrames } = video.getVideoPlaybackQuality();
    all += totalVideoFrames;
    lost += droppedVideoFrames;
  }
  const shown = all - counted, gone = lost - dropped, slow = clock.playing && clock.speed <= 1 && shown > 100 && gone > shown / 5;
  [counted, dropped] = [all, lost];
  if (slow && order.length > 1 && layout !== "one" && !message.length) {
    say("This computer leaves out pictures with so many cameras at once. The films themselves are whole.",
      make("button", { onclick: () => { choose("one", large || order[0]); say(); } }, "Show only one"), make("button", { onclick: () => say() }, "Leave it"));
  }
}, 5000);

// ---- The address

function parameters() {
  const all = new URLSearchParams();
  if (mode !== "recording") all.set("live", "1");
  else {
    if (recording?.id) all.set("id", recording.id);
    if (foreign) all.set("values", foreign);
    if (shift) all.set("shift", shift);
    if (clock.at) all.set("at", clock.at.toFixed(2));
  }
  if (layout !== "all") all.set("layout", layout);
  if (large) all.set("camera", large);
  return all;
}

const address = () => history.replaceState(null, "", "?" + parameters());

$("copy").onclick = async () => {
  await navigator.clipboard.writeText(`${location.origin}${location.pathname}?${parameters()}`).then(
    () => { $("copy").textContent = "Copied"; }, () => say("The browser did not let the address be copied."));
  setTimeout(() => { $("copy").textContent = "Copy this moment"; }, 2000);
};

// ---- Buttons and keys

const toLive = () => mode === "live" ? newest() : live();
async function newest() {
  await readList();
  const one = list.find(one => !one.going_on && one.cameras.some(camera => camera.file)) || list.find(one => !one.going_on);
  if (one) return open(one.id);
  if (!mode) enter("recording");
  $("empty").textContent = "Nothing has been recorded yet.";
  arrange();
}

$("play").onclick = toggle;
$("earlier").onclick = () => seek(clock.at - 10);
$("later").onclick = () => seek(clock.at + 10);
$("picture-back").onclick = () => step(-1);
$("picture-on").onclick = () => step(1);
$("moment-back").onclick = () => toMoment(-1);
$("moment-on").onclick = () => toMoment(1);
$("speed").onchange = () => { clock.run(Number($("speed").value)); $("speed").blur(); };
$("layout").onchange = () => { choose($("layout").value); $("layout").blur(); };
$("back30").onclick = lookBack;
$("now").onclick = $("to-live").onclick = () => live();
$("to-recordings").onclick = () => newest();
$("add").onchange = () => { const name = $("add").value.trim(); $("add").value = ""; $("add").blur(); if (name) addValue(name); };
// It fills the window and never the screen: beside the driver station app's window are its stops and the Driver Station.
const bare = yes => { document.body.classList.toggle("bare", yes); $("full-end").hidden = !yes; };
$("full").onclick = () => bare(true);
$("full-end").onclick = () => bare(false);
$("share").onclick = () => {
  const big = layout === "big" || layout === "one";
  openShare({ id: recording.id, at: clock.at, cameras: layout === "one" ? [large || order[0]] : order, layout: big ? "big" : "same",
    large: big ? large || order[0] : undefined, columns: Number(layout) || undefined, values: strip.chosen() });
};
// In a low window what is needed less often is behind a button.
function more(yes) {
  document.body.classList.toggle("more", yes);
  $("more-button").ariaExpanded = yes;
}
$("more-button").onclick = () => more(!document.body.classList.contains("more"));
$("wall").addEventListener("pointerdown", () => more(false));
// A click leaves the keyboard where it was. Who goes from button to button with Tab still can.
document.addEventListener("mousedown", event => { if (event.target.closest("button")) event.preventDefault(); });

const KEYS = {
  k: toggle, j: () => seek(clock.at - 10), l: () => seek(clock.at + 10),
  arrowleft: shift => seek(clock.at - (shift ? 10 : 1)), arrowright: shift => seek(clock.at + (shift ? 10 : 1)),
  ",": () => step(-1), ".": () => step(1), "<": () => step(-1), ">": () => step(1), m: shift => toMoment(shift ? -1 : 1),
  "+": () => speedBy(1), "=": () => speedBy(1), "-": () => speedBy(-1), 0: () => choose("all", null),
  v: toLive, b: lookBack, f: () => bare(!document.body.classList.contains("bare")), escape: () => { bare(false); more(false); },
  c: () => { if (mode === "recording") $("copy").click(); },
};
for (let i = 1; i <= 9; i++) KEYS[i] = () => { if (order[i - 1]) enlarge(order[i - 1]); };

document.addEventListener("keydown", event => {
  if (event.ctrlKey || event.metaKey || event.altKey || event.target.matches("input, select")) return;
  const key = KEYS[event.key.toLowerCase()];
  if (!key) return;
  event.preventDefault();
  key(event.shiftKey);
});

$("keys").append(...[["K", "play and pause"], ["J L", "10 s"], ["← →", "1 s"], [", .", "one picture"], ["+ −", "speed"], ["M", "next mark"], ["1 to 9", "one camera large"],
  ["0", "all"], ["B", "back 30 s, when live"], ["V", "live"], ["F", "pictures only"], ["C", "copy the moment"]].flatMap(([key, what]) => [make("kbd", {}, key), ` ${what}   `]));

new ResizeObserver(() => arrange()).observe($("wall"));
document.addEventListener("visibilitychange", wantSeen);
document.body.classList.toggle("framed", framed);
customElements.whenDefined("viewer-bar").then(() => document.body.classList.add("barred")); // It has "Live cameras" itself.
document.querySelector("viewer-bar").at = document.querySelector("studio-button").at = () => mode === "recording" ? clock.at : undefined;

// ---- The start

// For the other viewer pages' parts, and to try things.
window.grid = {
  open, seek, play: start, pause, clock,
  get id() { return recording?.id || null; }, get at() { return clock.at; }, get playing() { return clock.playing; },
};

document.querySelector("studio-follow").viewer = window.grid;

// The evening above the wall: next and previous recording, and the place where somebody was. It can put that place in the
// address, so it comes first. A camera program without it has only this page.
const part = async name => await fetch(`/recordings/${name}.js`, { method: "HEAD" }).then(({ ok }) => ok, () => false) ?
  import(`/recordings/${name}.js`).catch(problem => { console.warn(problem); return {}; }) : {};
const [timeline, preview, share] = await Promise.all([part("timeline"), part("preview"), part("share")]);
openShare = share.openShare;
evening = timeline.evening;
previews = preview.previews;
// These show their elements when they are there.
part("studio");
for (const name of ["mark_button", "rec_light"]) import(`/static/${name}.js`).catch(() => {});
const asked = new URLSearchParams(location.search);
layout = LAYOUTS.includes(asked.get("layout")) ? asked.get("layout") : asked.has("camera") ? "big" : "all";
large = asked.get("camera");
const wantedAt = asked.has("at") && Number.isFinite(Number(asked.get("at"))) ? Number(asked.get("at")) : undefined;
// Only what this computer has: an address from elsewhere must not have the page read something else.
if (/^\/recordings\/open\/[\w.-]+\/robot\.json$/.test(asked.get("values") || "")) [foreign, shift] = [asked.get("values"), Number(asked.get("shift")) || 0];
if (asked.get("live") === "1") live();
else if (asked.get("id")) await open(asked.get("id"), { at: wantedAt, play: asked.get("play") === "1" });
else if (foreign) await openLog(wantedAt, asked.get("play") === "1");
else await newest();

if (!framed) evening?.({
  place: $("title"),
  now: () => mode === "recording" && recording?.id && !foreign ? { id: recording.id, at: clock.at, end: clock.to, playing: clock.playing, alone: true } : null,
  open,
});
refresh();

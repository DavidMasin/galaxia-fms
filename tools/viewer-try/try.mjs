// Tries the recordings and their viewer on Windows, in the kind of window that people see them in, and writes down what
// it finds. See README.md beside it.
//
//   node tools/viewer-try/try.mjs <recording|viewer> <folder with the programs> <the FMS's files> <results>
//
// A sure check that does not hold ends the run as failed. What depends on how fast the computer is, or cannot be the
// same as on a real one, is only reported.
import { spawn, spawnSync } from "node:child_process";
import fs from "node:fs";
import http from "node:http";
import path from "node:path";
import { createRequire } from "node:module";

const { chromium } = await import("playwright-core").catch(() => createRequire(import.meta.url)("playwright"));
const windows = process.platform === "win32";
if (windows && !process.env.CI) throw new Error("only on a Windows computer to throw away: it changes its settings");
const [part, ...folders] = process.argv.slice(2);
const [programs, fmsFiles, results] = folders.map(folder => path.resolve(folder));
fs.mkdirSync(results, { recursive: true });
const ENABLES = Number(process.env.ENABLES || 12);
const exe = windows ? ".exe" : "";
const CAMERAS = "http://localhost:8791", FMS = "http://localhost:8080", ROBOT = "http://127.0.0.1:5899", APP = "http://localhost:8780", CLOUD = "http://127.0.0.1:8789";
const sleep = ms => new Promise(done => setTimeout(done, ms));

// ---- What was found

const found = [];
function note(state, what, detail = "") {
  const text = typeof detail === "string" ? detail : JSON.stringify(detail);
  found.push({ part, state, what, detail: text });
  console.log(`${{ ok: "ok      ", bad: "NOT SO  ", told: "reported", missing: "missing " }[state]}  ${what}${text && ": " + text}`);
}
const sure = (what, holds, detail) => { note(holds ? "ok" : "bad", what, detail); return holds; };
const report = (what, detail) => note("told", what, detail);
const missing = (what, detail) => note("missing", what, detail);

// One stage's fault must not hide what the later ones would find.
async function stage(name, work) {
  if (process.env.ONLY && !/^The programs|^A short|^DogLog is/.test(name) && !new RegExp(process.env.ONLY, "i").test(name)) return;
  const start = Date.now();
  console.log(`\n==== ${name}`);
  try { await work(); } catch (error) {
    note("bad", name, String(error.stack || error).split("\n").slice(0, 4).join(" | "));
    look(`problem ${name}`);
  }
  for (const view of [...views]) await view.close();
  console.log(`     ${Math.round((Date.now() - start) / 1000)} s`);
}

// ---- Programs and questions

const running = [], views = new Set();
function start(name, program, args, options = {}) {
  const log = fs.openSync(path.join(results, `${name}.txt`), "a");
  const child = spawn(program, args, { stdio: ["ignore", log, log], detached: !windows, ...options });
  child.on("error", error => console.log(`${name}: ${error}`));
  running.push(child);
  return child;
}
function end(child) {
  if (child.exitCode != null) return;
  if (windows) spawnSync("taskkill", ["/pid", String(child.pid), "/t", "/f"]);
  else try { process.kill(-child.pid, "SIGKILL"); } catch { }
}
function run(program, ...args) {
  const { status, stdout, stderr, error } = spawnSync(program, args, { encoding: "utf8", timeout: 120000, maxBuffer: 1 << 26 });
  return { ok: status === 0, text: `${error || ""}${stdout || ""}${stderr || ""}`.trim() };
}
// What PowerShell prints is in the console's letters unless it is told otherwise.
const powershell = script => run("powershell", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command",
  "[Console]::OutputEncoding = [Text.Encoding]::UTF8; " + script);
async function ask(address, body, method = body ? "POST" : "GET") {
  const response = await fetch(address, { method, signal: AbortSignal.timeout(20000),
    ...(body && { headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) }) });
  const text = await response.text();
  if (!response.ok) throw new Error(`${address} answers ${response.status}: ${text.slice(0, 200)}`);
  try { return JSON.parse(text); } catch { return text; }
}
async function until(what, holds, seconds = 40) {
  let last;
  for (const stop = Date.now() + seconds * 1000; Date.now() < stop; await sleep(250)) {
    try { if ((last = await holds())) return last; } catch (error) { last = error; }
  }
  throw new Error(`not within ${seconds} s: ${what} (${last instanceof Error ? last.message : JSON.stringify(last)})`);
}
let pictures = 0;
// The whole screen as Windows draws it, not only what the page's engine says it drew.
function look(name) {
  if (!windows) return;
  const file = path.join(results, `${part}-${String(++pictures).padStart(2, "0")}-${name.replace(/[^\w]+/g, "-")}.png`).replaceAll("'", "''");
  const done = powershell("Add-Type -AssemblyName System.Windows.Forms, System.Drawing; $b = [Windows.Forms.SystemInformation]::VirtualScreen; " +
    "$i = New-Object Drawing.Bitmap $b.Width, $b.Height; [Drawing.Graphics]::FromImage($i).CopyFromScreen($b.Location, [Drawing.Point]::Empty, $b.Size); " +
    `$i.Save('${file}')`);
  if (!done.ok) console.log(`no picture: ${done.text}`);
}

// ---- The computer: folders as people have them, and a second drive

const base = path.join(process.env.RUNNER_TEMP || "/tmp", "viewer try", "דוד é");
const home = path.join(base, "AppData", "Local");
const programFolder = path.join(base, "Galaxia programs");
let films = path.join(base, "films"), LOG; // The log's name has a space and other letters too.

function prepare() {
  fs.rmSync(base, { recursive: true, force: true });
  for (const folder of [home, programFolder]) fs.mkdirSync(folder, { recursive: true });
  // Not cpSync, which loses such letters on Windows.
  for (const file of fs.readdirSync(programs)) fs.copyFileSync(path.join(programs, file), path.join(programFolder, file));
  if (windows) {
    const disk = path.join(process.env.RUNNER_TEMP, "films.vhdx"), script = path.join(process.env.RUNNER_TEMP, "disk.txt");
    fs.writeFileSync(script, [`create vdisk file="${disk}" maximum=20480 type=expandable`, `select vdisk file="${disk}"`, "attach vdisk",
      "create partition primary", "format fs=ntfs quick label=Films", "assign letter=V"].join("\r\n"));
    const made = run("diskpart", "/s", script);
    if (made.ok && fs.existsSync("V:\\")) films = "V:\\סרטים of the field é";
    else report("There is no second drive here", made.text.slice(-300));
    console.log(powershell("Set-DisplayResolution -Width 1920 -Height 1080 -Force").text);
  }
  fs.mkdirSync(path.join(films, "recordings"), { recursive: true });
  LOG = path.join(films, "רובוט log é.wpilog");
}

const environment = { ...process.env, ...(windows ? { LOCALAPPDATA: home } : { XDG_CONFIG_HOME: home }),
  GALAXIA_DOGLOG_API: "http://127.0.0.1:8797" }; // Never the real one.
const program = name => path.join(programFolder, name + exe);

async function startField() {
  start("fms", program("galaxia-fms"), ["-dev", "-no-window", "-data", path.join(base, "fms data")], { cwd: fmsFiles, env: environment });
  start("robot", program("helper"), ["robot"]);
  await until("the FMS answers", () => ask(`${FMS}/api/v1/robot`));
  await ask(`${FMS}/api/v1/robot/settings`, { address: "127.0.0.1:5810" }, "PATCH");
  await until("the FMS reads the robot", async () => (await ask(`${FMS}/api/v1/robot`)).enabled === false);
}

let cameraProgram;
async function startCameras(count) {
  const settings = path.join(base, "camera settings");
  fs.mkdirSync(settings, { recursive: true });
  fs.writeFileSync(path.join(settings, "settings.json"), JSON.stringify({
    id: "ds-pc", name: "field", set_up: true, add_plugged: false, to: ["127.0.0.1:8791"], receive: true, receive_folder: films,
    receive_options: ["-fms", "127.0.0.1:8080"],
    cameras: Array.from({ length: count }, (_, i) => ({ name: `field-${i + 1}`, kind: "simulated", id: String(i), device: "Simulated camera", on: true, allowed: true })),
  }));
  cameraProgram = start("cameras", program("galaxia-camera"), ["run", "-settings", settings], { cwd: programFolder, env: environment });
  await until("the cameras are live", async () => (await ask(`${CAMERAS}/status.json`)).cameras.filter(camera => camera.video).length === count, 60);
}
const recordings = async () => (await ask(`${CAMERAS}/recordings.json`)).recordings;

// Where a recording's file is on the disk, and whether every picture in it can be read.
function wholeFilm(recording, camera) {
  if (!camera.file) return { problem: camera.problem || "no file", seconds: 0 };
  const file = path.join(films, "recordings", recording.id, decodeURIComponent(camera.file.split("/").pop()));
  const length = run(program("ffprobe"), "-v", "error", "-show_entries", "format=duration", "-of", "csv=p=0", file);
  const read = run(program("ffmpeg"), "-v", "error", "-i", file, "-f", "null", "-");
  return { seconds: Number(length.text) || 0, problem: length.ok && read.ok && !read.text ? "" : (length.text + read.text).slice(0, 200) };
}

// ---- Windows whose pages can be looked into

let port = 9400;
async function openWindow(name, args) {
  const mine = ++port;
  if (!windows) {
    const browser = await chromium.launch({ args: ["--autoplay-policy=no-user-gesture-required"] });
    const page = await browser.newPage({ viewport: { width: Number(args[3]) || 1180, height: Number(args[4]) || 820 } });
    await page.goto(args[2] || `${APP}/`);
    return { page, context: page.context(), browser, close: () => browser.close() };
  }
  // As a policy, since WebView2 does not take it from the environment of a program that runs as administrator.
  run("reg", "add", "HKLM\\Software\\Policies\\Microsoft\\Edge\\WebView2\\AdditionalBrowserArguments", "/v", name + exe, "/t", "REG_SZ",
    "/d", `--remote-debugging-port=${mine}`, "/f");
  const child = start(name + "-window", program(name), args, { env: environment, cwd: programFolder });
  let browser;
  const page = await until(`${name}'s window shows a page`, async () => {
    browser ??= await chromium.connectOverCDP(`http://127.0.0.1:${mine}`, { timeout: 5000 });
    return browser.contexts()[0]?.pages().find(page => page.url().startsWith("http"));
  });
  await page.waitForLoadState();
  const view = { page, context: browser.contexts()[0], browser, close: async () => {
    if (!views.delete(view)) return;
    await browser.close().catch(() => {});
    end(child);
    await sleep(1500); // Its engine ends after it, and a new window would join the old engine.
  } };
  views.add(view);
  return view;
}
const viewer = (address, width = 1366, height = 728) => openWindow("helper", ["window", "Galaxia Recordings", CAMERAS + address, String(width), String(height)]);

// Collects what a page complains of. The top bar looks for the field's other programs, which do not all run here.
const others = /^(?!http:\/\/localhost:8791\/)|\/follow\//;
function listen(page) {
  const complaints = [];
  page.on("pageerror", error => complaints.push(`error: ${error.message}`));
  // A page asks for parts that this version may not have, so 404 is no fault by itself.
  page.on("console", message => { if (/ 404 /.test(message.text())) return; if (message.type() === "error" && !others.test(message.location().url || CAMERAS + "/")) complaints.push(`console: ${message.text()} ${message.location().url}`); });
  page.on("response", response => { if (response.status() >= 500 && !others.test(response.url())) complaints.push(`${response.status()} ${response.url()}`); });
  return complaints;
}

// ---- Films that say which picture they show: twelve squares at the top are its number, the first is the lowest bit

const SIX = "2026-12-29 20-14-03 Six cameras", SQUARE = 48, BITS = 12, FILM_SECONDS = 75;
const STARTS = [0, -0.5, -1.2, 0.3, -2.1, -0.9]; // All a whole number of pictures.

function makeSixFilms() {
  const folder = path.join(films, "recordings", SIX);
  fs.mkdirSync(folder, { recursive: true });
  const boxes = [`drawbox=0:0:${SQUARE * BITS}:${SQUARE}:black:fill`, ...Array.from({ length: BITS }, (_, i) =>
    `drawbox=${i * SQUARE}:0:${SQUARE}:${SQUARE}:white:fill:enable='mod(floor(n/${2 ** i}),2)'`)];
  const one = path.join(folder, "film-1.mp4");
  // Written as the cameras' own films are.
  const made = run(program("ffmpeg"), "-y", "-loglevel", "error", "-f", "lavfi", "-i", "testsrc2=size=1280x720:rate=30", "-t", String(FILM_SECONDS),
    "-vf", [...boxes, "format=yuv420p"].join(","), "-c:v", "libx264", "-preset", "ultrafast", "-tune", "zerolatency", "-profile:v", "baseline",
    "-g", "30", "-b:v", "4M", "-maxrate", "4M", "-bufsize", "2M", "-movflags", "+faststart", one);
  if (!made.ok) throw new Error(`ffmpeg makes no film: ${made.text}`);
  const bytes = fs.statSync(one).size;
  const cameras = STARTS.map((starts_at, i) => {
    const name = `film-${i + 1}`;
    if (i) fs.copyFileSync(one, path.join(folder, name + ".mp4"));
    return { name, file: `/recordings/${encodeURIComponent(SIX)}/${name}.mp4`, bytes, starts_at, seconds: FILM_SECONDS };
  });
  fs.writeFileSync(path.join(folder, "recording.json"), JSON.stringify({ id: SIX, kind: "enable", match: "Robot enabled", started: "2026-12-29T20:14:03Z",
    seconds: 72, going_on: false, alliances: [], cameras, marks: [{ at: 3, kind: "phase", text: "Driving" }], robot_log: false, robot_data: false, kept: true }));
}

// Runs in the page: for so many seconds, which picture each film shows, all read in one go.
const watchFilms = async ({ seconds, starts, square, bits }) => {
  const canvas = document.createElement("canvas");
  canvas.width = bits; canvas.height = 1;
  const brush = canvas.getContext("2d", { willReadFrequently: true });
  const videos = [...document.querySelectorAll("video")].filter(video => /film-\d\.mp4/.test(video.currentSrc));
  const shown = video => {
    // The middle of each square.
    for (let i = 0; i < bits; i++) brush.drawImage(video, i * square + square / 2, square / 2, 1, 1, i, 0, 1, 1);
    const { data } = brush.getImageData(0, 0, bits, 1);
    let number = 0;
    for (let i = 0; i < bits; i++) if (data[i * 4] > 128) number += 2 ** i;
    return starts[Number(/film-(\d)/.exec(video.currentSrc)[1]) - 1] + number / 30;
  };
  const spreads = [], places = [], stop = performance.now() + seconds * 1000;
  do {
    await new Promise(requestAnimationFrame);
    const at = videos.map(shown);
    places.push(at[0]);
    spreads.push(Math.max(...at) - Math.min(...at));
    await new Promise(done => setTimeout(done, 150));
  } while (performance.now() < stop);
  const sorted = [...spreads].sort((a, b) => a - b), ms = value => Math.round(value * 1000);
  const quality = videos.map(video => video.getVideoPlaybackQuality());
  return { films: videos.length, moved: Math.round((places.at(-1) - places[0]) * 100) / 100, middle_ms: ms(sorted[sorted.length >> 1]),
    most_of_the_time_ms: ms(sorted[Math.floor(sorted.length * 0.95)]), worst_ms: ms(sorted.at(-1)), last_ms: ms(spreads.at(-1)),
    pictures: quality.reduce((sum, one) => sum + one.totalVideoFrames, 0), left_out: quality.reduce((sum, one) => sum + one.droppedVideoFrames, 0) };
};
const watch = (page, seconds) => page.evaluate(watchFilms, { seconds, starts: STARTS, square: SQUARE, bits: BITS });

// The two pages that play films, each by its own way to be told. A player is there when its page is.
const PLAYERS = {
  review: { address: `/recordings/review?id=${encodeURIComponent(SIX)}`,
    toggle: page => page.locator("#play").click(),
    seek: async (page, at) => { const box = await page.locator("#plot").boundingBox();
      await page.mouse.click(box.x + box.width * at / 72, box.y + 4); } },
  grid: { address: `/recordings/grid?id=${encodeURIComponent(SIX)}`,
    toggle: page => page.evaluate(() => window.grid.playing ? window.grid.pause() : window.grid.play()),
    seek: (page, at) => page.evaluate(at => window.grid.seek(at), at) },
};

async function playTogether(name, page, hasGrid) {
  const player = PLAYERS[name];
  await until(`${name}: six films are loaded`, () => page.evaluate(() =>
    [...document.querySelectorAll("video")].filter(video => /film-\d/.test(video.currentSrc) && video.readyState >= 2).length === 6), 30);
  await player.seek(page, 8); // Not all of them begin at the start.
  await sleep(1500);
  const still = await watch(page, 1);
  await player.toggle(page);
  await sleep(2000);
  // Six films are as many connections as the page's engine has for one address, and everything else waits behind them.
  const answers = [];
  const asking = (async () => { for (let i = 0; i < 8; i++, await sleep(800)) answers.push(await page.evaluate(async () => {
    const start = performance.now();
    await fetch("/recordings.json", { cache: "no-store" });
    return Math.round(performance.now() - start);
  })); })();
  const [playing] = await Promise.all([watch(page, 12), asking]);
  look(`${name}-playing`);
  sure(`${name}: six films play`, playing.films === 6 && playing.moved > 3, playing);
  report(`${name}: how far apart six films are while they play`, playing);
  // The versions from before the grid gave whole films, and are known to fail this.
  (hasGrid ? sure : (what, _, detail) => report(what, detail))(`${name}: the page is still answered while six films play`, Math.max(...answers) < 5000, `${answers.join(", ")} ms`);
  await player.toggle(page);
  await sleep(1500);
  const paused = await watch(page, 1);
  sure(`${name}: films that stand still show the same moment`, paused.last_ms <= 67, { before: still.last_ms, paused: paused.last_ms });
  for (const at of [40, 5, 60, 22, 51, 13, 66, 30, 9, 45]) { await player.seek(page, at); await sleep(250); }
  await sleep(2500);
  const jumped = await watch(page, 1);
  sure(`${name}: after ten jumps too`, jumped.films === 6 && jumped.last_ms <= 67, `${jumped.last_ms} ms apart`);
  await player.toggle(page);
  await sleep(4000);
  const again = await watch(page, 4);
  sure(`${name}: they play on after a pause and jumps`, again.moved > 1, again);
  await player.toggle(page);
}

// ---- What the parts do

async function recordingPart() {
  await stage("The programs start", async () => { await startField(); await startCameras(3); });
  let sends = false;
  await stage("DogLog is connected", async () => {
    // Only a version that can use a Cloud other than DogLog's own has the program that stands for it.
    if (!fs.existsSync(program("cloud"))) return missing("sending to DogLog is not there yet");
    start("cloud", program("cloud"), []);
    await until("the pretended Cloud is there", () => ask(CLOUD));
    await ask(`${CAMERAS}/doglog/storage`, { endpoint: "http://127.0.0.1:8798", bucket: "films", root: "",
      access_key_id: "viewer-try-key", secret_access_key: "viewer-try-secret" });
    await ask(`${CAMERAS}/doglog/check`, {});
    const { check } = await until("the check has ended", async () => { const state = await ask(`${CAMERAS}/doglog.json`); return !state.check.running && state.check.at && state; }, 60);
    sends = sure("DogLog's setup page finds everything well", check.ok, check.steps.filter(step => step.state !== "ok"));
    if (!sends) return;
    await ask(`${CAMERAS}/doglog/switch`, { on: true });
    // The page can be there before the part that sends.
    const on = await until("sending is on", async () => (await ask(`${CAMERAS}/recordings.json`)).doglog?.connected, 15).catch(() => false);
    sends = sure("once it is switched on, recordings are sent", on);
  });
  await stage(`${ENABLES} enables`, async () => {
    await ask(`${CAMERAS}/recordings/choices`, { enables: true });
    await sleep(3000);
    const before = new Set((await recordings()).map(one => one.id));
    const truth = [], lengths = [3, 5, 2.5, 8, 4, 0.4, 3, 6, 1, 4, 3.5, 5];
    for (let i = 0; i < ENABLES; i++) {
      const seconds = lengths[i % lengths.length], from = (await ask(`${ROBOT}/${i % 3 ? "teleop" : "auto"}`)).at;
      await sleep(seconds * 1000);
      truth.push({ seconds, from, to: (await ask(`${ROBOT}/off`)).at });
      await sleep(i % 5 === 4 ? 2000 : 8000); // Now and then the next one follows at once, into the same film.
    }
    const list = await until("the last film is finished", async () => {
      const list = (await recordings()).filter(one => !before.has(one.id));
      return list.length && !list.some(one => one.going_on) && list;
    }, 60);
    const cameras = ["field-1", "field-2", "field-3"], pieces = [], bad = [];
    for (const recording of list) for (const camera of recording.cameras) {
      const { seconds, problem } = wholeFilm(recording, camera), from = Date.parse(recording.started) + camera.starts_at * 1000;
      if (problem) bad.push(`${recording.id} ${camera.name}: ${problem}`);
      pieces.push({ camera: camera.name, from, to: from + seconds * 1000 });
    }
    const lost = truth.filter(({ from, to }) => !cameras.every(camera => pieces.some(piece => piece.camera === camera && piece.from <= from + 50 && piece.to >= to - 50)));
    const say = one => `${one.seconds} s at ${new Date(one.from).toISOString().slice(11, 19)}`;
    sure(`every enable of 2.5 s and more is wholly on all three films`, !lost.some(one => one.seconds >= 2.5), lost.filter(one => one.seconds >= 2.5).map(say).join("; "));
    report("shorter enables that are not wholly on film", `${lost.filter(one => one.seconds < 2.5).map(say).join("; ") || "none"}, of ${truth.filter(one => one.seconds < 2.5).length}`);
    sure("every film can be read to its end", !bad.length && pieces.length > 0, bad.join("; ") || `${pieces.length} films in ${list.length} recordings`);
    sure("they are in the folder with a space and other letters, on the other drive", fs.readdirSync(path.join(films, "recordings")).length > list.length - 1, films);
    fs.writeFileSync(path.join(results, "enables.json"), JSON.stringify({ truth, list }, null, 1));
  });
  if (sends) await stage("Sending to DogLog", async () => {
    const waiting = async () => (await recordings()).filter(one => one.kind === "enable" && one.doglog?.state !== "registered");
    // Films are made smaller and sent one after the other, below everything else on the computer, so many enables take
    // their time: on GitHub's Windows computer about 22 s a recording.
    await until("everything is sent", async () => !(await waiting()).length, 180 + 30 * ENABLES).catch(() => {});
    const left = await waiting(), list = (await recordings()).filter(one => one.kind === "enable"), { objects, unfinished } = await ask(CLOUD);
    const names = Object.keys(objects), sent = ending => names.filter(name => name.endsWith(ending)).length;
    sure("every recording is registered in the pretended Cloud", list.length > 0 && !left.length, left.map(one => [one.id, one.doglog]));
    sure("a log for each and a film for each camera lie in the pretended bucket", sent(".wpilog") >= list.length && sent(".mp4") >= 3 * list.length,
      `${sent(".wpilog")} logs and ${sent(".mp4")} films of ${list.length} recordings`);
    sure("no name in the bucket needs letters beyond the plain ones", names.every(name => /^[\w.\/-]+$/.test(name)), names.filter(name => !/^[\w.\/-]+$/.test(name)));
    sure("no upload is left half done", !unfinished?.length, unfinished);
  });
  await stage("Deleting a film that somebody watches", async () => {
    const one = (await recordings()).find(one => one.kind === "enable"), folder = path.join(films, "recordings", one.id);
    // As a player that is paused: it has asked for the film and reads no further. Windows keeps an open file.
    const watching = await Promise.all(one.cameras.map(camera => new Promise((done, failed) => {
      http.get(CAMERAS + camera.file, response => { response.once("readable", () => { response.read(1); done(response); }); }).on("error", failed);
    })));
    const answer = await ask(`${CAMERAS}/recordings/${encodeURIComponent(one.id)}/delete`, {}).catch(error => error.message);
    await sleep(2000);
    report("Deleting it while it is watched", { answer, left: fs.existsSync(folder) ? fs.readdirSync(folder) : [] });
    for (const response of watching) response.destroy();
    await until("it is gone", () => !fs.existsSync(folder), 30).catch(() => {});
    // Versions without the library still open films so that Windows keeps them.
    const kept = (await fetch(`${CAMERAS}/recordings/library`)).ok ? sure : (name, holds, about) => report(name, { holds, about });
    kept("a film that was watched while it was deleted leaves nothing behind", !fs.existsSync(folder) && !(await recordings()).some(other => other.id === one.id),
      fs.existsSync(folder) ? fs.readdirSync(folder) : "");
  });
  await stage("The computer stands still in the middle of a recording", async () => {
    if (!windows) return missing("Holding programs still is only made for Windows");
    report("How this computer can sleep", powershell("powercfg /a").text.replace(/\s+/g, " ").slice(0, 400));
    const { id } = await ask(`${CAMERAS}/recordings/start`, { name: "Before the sleep" });
    await sleep(5000);
    const pids = powershell("(Get-Process galaxia-camera, ffmpeg -ErrorAction SilentlyContinue).Id -join ' '").text.split(" ");
    const held = run(program("helper"), "hold", "25", ...pids);
    if (!held.ok) return report("The programs could not be held still", held.text);
    const woke = Date.now();
    const back = await until("all cameras are live again", async () => {
      const { cameras } = await ask(`${CAMERAS}/status.json`);
      return cameras.filter(camera => camera.video).length === 3 && Date.now() - woke;
    }, 90).catch(error => error.message);
    await sleep(8000);
    await ask(`${CAMERAS}/recordings/stop`, {}).catch(error => report("Stopping it after the sleep", error.message));
    const one = await until("the recording is finished", async () => (await recordings()).find(one => (!id || one.id === id) && one.kind === "hand" && !one.going_on), 60);
    const read = one.cameras.map(camera => ({ name: camera.name, starts_at: camera.starts_at, ...wholeFilm(one, camera) }));
    report("After 25 s of standing still", { live_again_after_ms: back, recording_seconds: one.seconds, films: read });
    sure("no film of a recording that was held still is broken", read.some(film => film.seconds > 3) && !read.some(film => film.seconds && film.problem), read);
  });
}

// Every page of plan.md that a person opens in the viewer. One that is not merged yet is said to be missing.
const PAGES = [
  ["review", `/recordings/review?id=${encodeURIComponent(SIX)}`], ["library", "/recordings/library"],
  ["grid", `/recordings/grid?id=${encodeURIComponent(SIX)}`], ["live", "/recordings/grid?live=1"], ["open", "/recordings/open"],
  ["compare", "/recordings/compare"], ["field3d", "/field3d"], ["doglog", "/doglog"], ["cameras", "/"],
];

async function viewerPart() {
  makeSixFilms();
  const there = {};
  await stage("The programs start", async () => { await startField(); await startCameras(2); });
  await stage("A short recording with its log", async () => {
    await ask(`${CAMERAS}/recordings/choices`, { enables: true });
    await sleep(3000);
    await ask(`${ROBOT}/auto`); await sleep(2000);
    await ask(`${ROBOT}/teleop`); await sleep(3000);
    await ask(`${ROBOT}/off`);
    await until("it is finished", async () => { const list = await recordings(); return list.length > 1 && !list.some(one => one.going_on); });
    const kept = await until("the FMS has its log", async () => { const { recordings: list } = await ask(`${FMS}/api/v1/robot/recordings`); return list?.length && list; });
    const answer = await fetch(`${FMS}/api/v1/robot/recordings/${kept[0].id}/log.wpilog`);
    fs.writeFileSync(LOG, Buffer.from(await answer.arrayBuffer()));
    sure("a recording from before, in a folder with other letters, is in the list", (await recordings()).some(one => one.id === SIX));
  });
  for (const [name, address] of PAGES) {
    const answer = await fetch(CAMERAS + address);
    await answer.body?.cancel();
    if (!(there[name] = answer.ok)) missing(`the page ${name} is not there yet`, `${address} answers ${answer.status}`);
  }
  await stage("Every page", async () => {
    for (const [width, height] of [[1366, 768], [1920, 1080]]) {
      if (windows) powershell(`Set-DisplayResolution -Width ${width} -Height ${height} -Force`);
      const window = await viewer("/", width, height - 40), complaints = listen(window.page), unknown = new Set();
      window.page.on("response", response => { if (response.status() === 404 && !others.test(response.url())) unknown.add(decodeURIComponent(new URL(response.url()).pathname)); });
      for (const [name, address] of PAGES.filter(([name]) => there[name])) {
        complaints.length = 0;
        unknown.clear();
        await window.page.goto(CAMERAS + address);
        await sleep(3500);
        const wide = await window.page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
        look(`${name}-${width}`);
        if (unknown.size) report(`${name} asks for what is not there`, [...unknown].join(", "));
        sure(`${name} at ${width}x${height} has no error`, !complaints.length, complaints.join("; "));
        sure(`${name} at ${width}x${height} fits the window's width`, wide <= 0, wide > 0 ? `${wide} pixels too wide` : "");
      }
      if (width === 1366 && windows) {
        const session = await window.browser.newBrowserCDPSession();
        const { gpu } = await session.send("SystemInfo.getInfo").catch(() => ({}));
        report("How this computer draws and plays", gpu && { cards: gpu.devices.map(device => device.deviceString || device.vendorString), decoding: gpu.featureStatus?.video_decode,
          drawing: gpu.featureStatus?.gpu_compositing, engine: window.browser.version() });
      }
      await window.close();
    }
  });
  for (const name of ["review", "grid"]) {
    if (there[name]) await stage(`Six films together: ${name}`, async () => {
      const window = await viewer(PLAYERS[name].address, 1920, 1040);
      try { await playTogether(name, window.page, there.grid); } finally { await window.close(); }
    });
  }
  await stage("A log file through Windows' own dialog", () => fileDialog(there.open));
  await stage("The driver station app", async () => {
    const app = await openWindow("galaxia-ds", ["-settings", path.join(base, "galaxia-ds.yaml")]).catch(error => { if (windows) throw error; });
    if (!app) return missing("The driver station app's window is only tried on Windows");
    await sleep(3000);
    look("driver-station-app");
    const button = app.page.getByRole("button", { name: /recordings/i }).or(app.page.getByRole("link", { name: /recordings/i })).first();
    if (!await button.count()) missing("the driver station app has no Recordings button yet");
    else {
      await button.click();
      const page = await until("its own window with the recordings opens", () => app.context.pages().find(page => page.url().includes("/recordings/")), 20);
      await sleep(4000);
      look("driver-station-recordings");
      sure("the driver station app opens the recordings in a window of its own", true, page.url());
    }
    await app.close();
  });
  await stage("What is open to the network", openPorts);
}

async function fileDialog(isThere) {
  const file = LOG;
  let address = "/recordings/open", server;
  if (!isThere) {
    // Without the page the dialog itself is tried, on a page as plain as can be.
    server = http.createServer((_, response) => { response.setHeader("Content-Type", "text/html; charset=utf-8"); response.end("<!DOCTYPE html><title>Pick</title><input type=file>"); });
    await new Promise(done => server.listen(8799, "127.0.0.1", done));
    missing("the page for a log file is not there yet, so a plain page asks for the file");
  }
  if (!windows && server) { server.close(); return missing("Windows' dialog is only on Windows"); }
  const window = await viewer(address);
  try {
    if (server) await window.page.goto("http://127.0.0.1:8799/");
    await window.page.evaluate(() => { window.picked = []; addEventListener("change", event => { for (const file of event.target.files || []) window.picked.push([file.name, file.size]); }, true); });
    const input = window.page.locator("input[type=file]").first();
    await input.waitFor({ state: "attached", timeout: 10000 });
    await sleep(1500); // Its script comes after the page.
    if (!windows) { await input.setInputFiles(file); return await opened(window.page); }
    // A press as by a person's hand, as the engine opens the dialog for nothing else.
    const label = window.page.locator("label:has(input[type=file]), button").filter({ hasText: /file|choose|open/i, visible: true }).first();
    await (await input.isVisible() ? input : label).click();
    await sleep(2000);
    look("file-dialog");
    const typed = powershell(`Add-Type -TypeDefinition '
      using System; using System.Runtime.InteropServices; using System.Text;
      public static class Dialog {
        delegate bool Each(IntPtr window, IntPtr more);
        [DllImport("user32.dll")] static extern bool EnumWindows(Each each, IntPtr more);
        [DllImport("user32.dll")] static extern bool IsWindowVisible(IntPtr window);
        [DllImport("user32.dll", CharSet = CharSet.Unicode)] static extern int GetClassName(IntPtr window, StringBuilder name, int length);
        [DllImport("user32.dll", CharSet = CharSet.Unicode)] static extern IntPtr FindWindowEx(IntPtr parent, IntPtr after, string kind, string text);
        [DllImport("user32.dll", CharSet = CharSet.Unicode)] static extern IntPtr SendMessage(IntPtr window, uint message, IntPtr w, string text);
        [DllImport("user32.dll")] static extern bool PostMessage(IntPtr window, uint message, IntPtr w, IntPtr l);
        public static bool Choose(string file) {
          IntPtr dialog = IntPtr.Zero;
          EnumWindows((window, more) => { var name = new StringBuilder(64); GetClassName(window, name, 64);
            if (name.ToString() == "#32770" && IsWindowVisible(window) && FindWindowEx(window, IntPtr.Zero, "ComboBoxEx32", null) != IntPtr.Zero) dialog = window; return true; }, IntPtr.Zero);
          if (dialog == IntPtr.Zero) return false;
          var box = FindWindowEx(FindWindowEx(FindWindowEx(dialog, IntPtr.Zero, "ComboBoxEx32", null), IntPtr.Zero, "ComboBox", null), IntPtr.Zero, "Edit", null);
          SendMessage(box, 0x000C, IntPtr.Zero, file);
          System.Threading.Thread.Sleep(500);
          PostMessage(dialog, 0x0111, (IntPtr)1, IntPtr.Zero);
          return true;
        }
      }'; [Dialog]::Choose('${file.replaceAll("'", "''")}')`);
    const picked = await until("the page has the file", () => window.page.evaluate(() => window.picked?.length && window.picked), 15).catch(() => null);
    sure("a log file is chosen in Windows' own dialog", picked?.[0][0] === path.basename(file), picked || typed.text.slice(0, 400));
    if (isThere) await opened(window.page); else await sleep(1000);
    look("file-chosen");
  } finally { await window.close(); server?.close(); }
}

// After a log file was chosen its enable has to be there, with a film of the cameras that plays.
async function opened(page) {
  const film = await until("a film", async () => {
    for (const frame of page.frames()) {
      const ready = await frame.evaluate(() => [...document.querySelectorAll("video")].filter(video => video.readyState >= 2).length).catch(() => 0);
      if (ready) return ready;
    }
  }, 20).catch(() => 0);
  report("What the page says of the log file", (await page.locator("body").innerText()).replace(/\s+/g, " ").slice(0, 600));
  sure("the log file's enable opens with its films", film === 2, `${film} films`);
}

// The ports that Windows asks its firewall question for: those of Galaxia's programs that are not on this computer only.
// 8791 is the cameras' and 8796 the phones', and people said yes to these long ago. The FMS's are of another computer.
const KNOWN = ["TCP 8791", "UDP 8791", "TCP 8796"];
async function openPorts() {
  if (!windows) return missing("Open ports are only looked at on Windows");
  const list = powershell("$n = @{}; Get-Process galaxia-camera, galaxia-ds, galaxia-stream, ffmpeg -ErrorAction SilentlyContinue | ForEach-Object { $n[[int]$_.Id] = $_.ProcessName }; " +
    "Get-NetTCPConnection -State Listen | Where-Object { $n[[int]$_.OwningProcess] } | ForEach-Object { 'TCP ' + $_.LocalPort + ' ' + $_.LocalAddress + ' ' + $n[[int]$_.OwningProcess] }; " +
    "Get-NetUDPEndpoint | Where-Object { $n[[int]$_.OwningProcess] } | ForEach-Object { 'UDP ' + $_.LocalPort + ' ' + $_.LocalAddress + ' ' + $n[[int]$_.OwningProcess] }").text.split(/\r?\n/).filter(Boolean);
  const open = [...new Set(list.filter(line => !/ (127\.0\.0\.1|::1) /.test(line)))];
  report("Ports of the camera and driver station programs", list.join("; "));
  const asked = open.filter(line => !KNOWN.includes(line.split(" ").slice(0, 2).join(" ")));
  sure("no port is open to the network that was not before, so Windows asks nothing new", open.length > 0 && !asked.length, asked.join("; ") || open.join("; "));
  report("The firewall's rules for them", powershell("Get-NetFirewallApplicationFilter | Where-Object Program -like '*galaxia*' | ForEach-Object { $r = $_ | Get-NetFirewallRule; \"$($r.DisplayName) $($r.Action) $($r.Profile)\" }").text || "none: this Windows Server does not ask");
}

try {
  prepare();
  await { recording: recordingPart, viewer: viewerPart }[part]();
} catch (error) {
  note("bad", "The try itself", String(error.stack || error).slice(0, 600));
  look("problem");
} finally {
  running.reverse().forEach(end);
}
const bad = found.filter(one => one.state === "bad");
fs.writeFileSync(path.join(results, "report.json"), JSON.stringify(found, null, 1));
const words = { bad: "Not so", missing: "Not there yet", told: "Measured, no verdict", ok: "Holds" };
fs.writeFileSync(path.join(results, "report.md"), `## ${part}\n\n${bad.length} of ${found.filter(one => /ok|bad/.test(one.state)).length} sure checks do not hold.\n` +
  Object.entries(words).map(([state, title]) => {
    const lines = found.filter(one => one.state === state).map(one => `- ${one.what}${one.detail && `: \`${one.detail.replaceAll("`", "'").slice(0, 900)}\``}`);
    return lines.length ? `\n### ${title}\n\n${lines.join("\n")}\n` : "";
  }).join(""));
console.log(`\n${bad.length} sure checks do not hold.`);
process.exit(bad.length && !process.env.ONLY_REPORT ? 1 : 0);

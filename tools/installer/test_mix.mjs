// Runs the older and the newer Galaxia FMS, field app and driver station app together in every mix, on one database and
// one set of settings that go back and forth: a field where only some programs were updated. In each mix the driver
// station app finds the field and its mode, its stop panel is let in and bound, and an E-stop stops the robot in the FMS.
//
//   sudo node tools/installer/test_mix.mjs <older commit> [newer commit]
//
// For Linux with nothing else of Galaxia running. It gives the computer the FMS computer's and the radio's address, and
// takes them away again. The older commit can be a release such as v1.1.3; the newer one is HEAD if it is left out.
import { execFileSync, spawn, spawnSync } from "node:child_process";
import fs from "node:fs";
import http from "node:http";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

const repository = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "../..");
const [older, newer = "HEAD"] = process.argv.slice(2);
if (!older || process.platform !== "linux") throw new Error("which older commit? (on Linux)");
const work = fs.mkdtempSync(path.join(os.tmpdir(), "galaxia-mix-"));
const field = "http://localhost:8770", fms = "http://localhost:8080", ds = "http://localhost:8780";
const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
const git = (...args) => execFileSync("git", args, { cwd: repository, stdio: "pipe" });
const json = async (address, options) => (await fetch(address, { signal: AbortSignal.timeout(5000), ...options })).json();
const runs = (address) => fetch(address, { signal: AbortSignal.timeout(2000) }).then(() => true, () => false);
async function until(what, holds, seconds = 30) {
  let last;
  for (const end = Date.now() + seconds * 1000; Date.now() < end; await sleep(100)) {
    try { if ((last = await holds()) === true) return; } catch (error) { last = String(error); }
  }
  throw new Error("NOT SO after " + seconds + " s: " + what + " " + JSON.stringify(last));
}

const programs = { fms: ".", field: "./cmd/galaxia-field", ds: "./cmd/galaxia-ds" };
function build(name, commit) {
  const folder = path.join(work, name);
  git("worktree", "add", "--detach", folder, commit);
  for (const [program, source] of Object.entries(programs)) {
    execFileSync("go", ["build", "-o", path.join(folder, "mix-" + program), source], { cwd: folder, stdio: "inherit" });
  }
  return folder;
}
let running = [];
function start(folder, program, ...args) {
  const log = fs.openSync(path.join(work, program + ".log"), "a");
  running.push(spawn(path.join(folder, "mix-" + program), args, { cwd: folder, stdio: ["ignore", log, log] }));
}
async function stop() {
  running.forEach((program) => program.kill());
  await Promise.all(running.map((program) => program.exitCode ?? program.signalCode ?? new Promise((resolve) => program.once("exit", resolve))));
  running = [];
}

async function mix(names, folders) {
  start(folders.fms, "fms", "-dev", "-db", path.join(work, "event.db"));
  await until("the FMS runs", () => runs(fms + "/api/v1/games"));
  start(folders.field, "field", "-no-window", "-profile", path.join(work, "galaxia-field.yaml"));
  await until("the field app runs", () => runs(field + "/api/state"));
  start(folders.ds, "ds", "-no-window", "-settings", path.join(work, "galaxia-ds.yaml"));
  let state;
  await until("the stop panel goes through the FMS and is bound", async () => {
    state = await json(ds + "/api/state");
    const { connected, approved, bound, route } = state.panel;
    return connected && approved && route === "fms" && bound !== false && state.field.state.mode === "fms" || state.panel; // 1.1.3 has no "bound".
  }, 45);
  const socket = new WebSocket(fms.replace("http", "ws") + "/match_play/websocket");
  let stopped = false;
  socket.onmessage = ({ data }) => {
    const { type, data: status } = JSON.parse(data);
    if (type === "arenaStatus") stopped ||= status.AllianceStations.R1.EStop;
  };
  await new Promise((resolve, reject) => { socket.onopen = resolve; socket.onerror = reject; });
  const answer = await json(ds + "/api/stop", { method: "POST", body: JSON.stringify({ kind: "estop" }) });
  await until("an E-stop reaches the FMS", () => answer.route === "fms" && stopped || answer, 5);
  socket.close();
  const teams = await (await fetch(fms + "/setup/teams")).text();
  if (!/5987/.test(teams)) {
    if (!first) throw new Error("NOT SO: the teams are still there");
    await fetch(fms + "/setup/teams", { method: "POST", body: new URLSearchParams({ teamNumbers: "5987" }) });
  }
  first = false;
  const token = /^token: .+/m.exec(fs.readFileSync(path.join(work, "galaxia-ds.yaml"), "utf8"))?.[0];
  if (tokens.size && !tokens.has(token)) throw new Error("NOT SO: the stop panel keeps its token");
  tokens.add(token);
  console.log(`ok  FMS ${names.fms}, field app ${names.field}, driver station app ${names.ds}`);
}
let first = true;
const tokens = new Set();

const addresses = ["10.0.100.5", "10.0.100.2"];
let failed = false;
try {
  for (const address of [field, fms, ds]) if (await runs(address)) throw new Error("something runs at " + address);
  for (const address of addresses) spawnSync("ip", ["addr", "add", address + "/32", "dev", "lo"], { stdio: "inherit" });
  const radio = http.createServer((request, response) => {
    response.setHeader("Content-Type", "application/json");
    response.end(JSON.stringify({ version: "VH-109_AP_PRACTICE_1.2.9-02102025", status: "ACTIVE", channel: 93, stationStatuses: {} }));
  });
  await new Promise((resolve, reject) => { radio.once("error", reject); radio.listen(80, addresses[1], resolve); });
  const folders = [build("older", older), build("newer", newer)], words = ["older", "newer"];
  // Each step changes one program, and the first and the last are the same, so every file goes to an older program again.
  for (const [a, b, c] of [[0, 0, 0], [0, 0, 1], [0, 1, 1], [0, 1, 0], [1, 1, 0], [1, 1, 1], [1, 0, 1], [1, 0, 0], [0, 0, 0]]) {
    await mix({ fms: words[a], field: words[b], ds: words[c] }, { fms: folders[a], field: folders[b], ds: folders[c] });
    await stop();
  }
  console.log("Every mix works.");
} catch (error) {
  failed = true;
  console.error(error);
  for (const program of Object.keys(programs)) {
    const log = path.join(work, program + ".log");
    if (fs.existsSync(log)) console.error(`---- ${program}\n` + fs.readFileSync(log, "utf8").split("\n").slice(-25).join("\n"));
  }
} finally {
  await stop();
  for (const address of addresses) spawnSync("ip", ["addr", "del", address + "/32", "dev", "lo"]);
  for (const name of ["older", "newer"]) spawnSync("git", ["worktree", "remove", "--force", path.join(work, name)], { cwd: repository });
  fs.rmSync(work, { recursive: true, force: true });
}
process.exit(failed ? 1 : 0);

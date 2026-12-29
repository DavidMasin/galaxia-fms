// Tries the package beside an installed Galaxia 1.3.0 with a simulated field, as on David's own computer, and goes back.
//   node tools/try/test_beside.mjs <galaxia-field-setup.exe of 1.3.0> <unpacked package>
// It installs for real, so it is only for a Windows computer that is thrown away afterwards.
import { spawn, spawnSync } from "node:child_process";
import crypto from "node:crypto";
import fs from "node:fs";
import path from "node:path";

if (process.platform !== "win32" || !process.env.CI) throw new Error("only on a Windows computer to throw away");
const [setup, folder] = process.argv.slice(2).map((one) => path.resolve(one));
const root = path.join(process.env.ProgramFiles, "Galaxia"), data = path.join(process.env.ProgramData, "Galaxia");
const fms = "http://localhost:8080", field = "http://localhost:8770";
const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
const powershell = (script) => (spawnSync("powershell", ["-NoProfile", "-NonInteractive", "-Command", script], { encoding: "utf8", timeout: 60000 }).stdout || "").trim();
function check(what, holds, detail = "") {
  if (!holds) throw new Error("NOT SO: " + what + " " + detail);
  console.log("ok  " + what);
}
async function until(what, holds, seconds = 60) {
  for (const end = Date.now() + seconds * 1000; Date.now() < end; await sleep(300)) {
    if (await Promise.resolve().then(holds).catch(() => false)) return check(what, true);
  }
  throw new Error(`NOT SO after ${seconds} s: ${what}`);
}
const answers = (address) => fetch(address, { signal: AbortSignal.timeout(3000) }).then(() => true, () => false);
const start = (...args) => spawn(path.join(root, "galaxia-setup.exe"), ["start", ...args], { detached: true, stdio: "ignore" }).unref();
const teams = async () => (await (await fetch(fms + "/setup/teams")).text()).match(/\/setup\/teams\/\d+\/edit/g)?.join() || "";
async function installed() {
  start("fms", "-dev", "-simulate-access-point", "-db", path.join(data, "simulation.db"));
  await until("the installed FMS runs", () => answers(fms));
  start("field", "-simulate");
  await until("the installed Galaxia Field runs", () => answers(field));
}
async function close() {
  for (const name of ["galaxia-fms", "galaxia-field"]) spawnSync("taskkill", ["/F", "/IM", name + ".exe"]);
  await until("it is closed", async () => !(await answers(fms)) && !(await answers(field)));
  // The windows' own browser goes a moment later, and takes its lock files along.
  await until("its windows' browser is gone", () => powershell("@(Get-CimInstance Win32_Process -Filter \"Name='msedgewebview2.exe'\" | " +
    "Where-Object CommandLine -like '*\\Galaxia\\galaxia-*').Count") === "0");
  await sleep(1500);
}
// Every file of the installed Galaxia, and what Galaxia keeps for this user.
function files() {
  const found = {};
  for (const place of [root, data, path.join(process.env.LOCALAPPDATA, "Galaxia"), path.join(process.env.APPDATA, "Galaxia")]) {
    if (!fs.existsSync(place)) { found[place] = "none"; continue; }
    for (const name of fs.readdirSync(place, { recursive: true })) {
      const file = path.join(place, name);
      if (fs.statSync(file).isFile()) found[file] = crypto.createHash("sha256").update(fs.readFileSync(file)).digest("hex");
    }
  }
  return found;
}

try {
  const result = spawnSync(setup, ["-quiet", "-at-sign-in=false", "-open=false"], { encoding: "utf8", timeout: 120000 });
  check("1.3.0 installs", result.status === 0, result.stdout + result.stderr);
  await installed();
  await fetch(fms + "/setup/teams", { method: "POST", body: new URLSearchParams({ teamNumbers: "254" }) });
  check("a team is in it", (await teams()).includes("/254/"));

  console.log("---- the package is started while it still runs");
  const id = powershell(`(Start-Process -FilePath '${path.join(folder, "start-trying.exe")}' -PassThru).Id`);
  await sleep(6000);
  check("the package waits", !fs.existsSync(path.join(folder, "data", "event.db")) && powershell(`(Get-Process -Id ${id}).ProcessName`) === "start-trying");
  check("the installed one still runs", (await teams()).includes("/254/"));
  spawnSync("taskkill", ["/F", "/PID", id]);
  await close();

  const before = files();
  const tried = spawnSync(process.execPath, ["tools/try/test_home.mjs", folder], { stdio: "inherit", timeout: 600000 });
  check("the guide holds, step by step", tried.status === 0);
  const after = files();
  const changed = [...new Set([...Object.keys(before), ...Object.keys(after)])].filter((file) => before[file] !== after[file]);
  check(`none of the ${Object.keys(before).length} files of the installed Galaxia changed`, changed.length === 0, changed.join("\n"));
  check("no service was put on", powershell("(Get-Service | Where-Object Name -like '*galaxia*').Name") === "");

  console.log("---- back to 1.3.0");
  await sleep(2000);
  fs.rmSync(folder, { recursive: true, maxRetries: 5, retryDelay: 1000 });
  check("the package's folder can be deleted", !fs.existsSync(folder));
  await installed();
  check("with its team, and not the package's", (await teams()).includes("/254/") && !(await teams()).includes("/5987/"));
  check("it is 1.3.0", (await (await fetch(field + "/api/state")).json()).version === "1.3.0");
  await close();
  console.log("Everything holds.");
  process.exit(0);
} catch (error) {
  console.error(error);
  process.exit(1);
}

// Tries the whole life of an installation with real programs: install over an older copy, update, a damaged download, a
// match in between, a version that does not work, going back, an update from a newer setup program, and uninstall.
//
//   node tools/installer/test_update.mjs [folder for the builds]
//
// GitHub is played by a server here, which these test builds look at. On Windows it installs for real (Program Files,
// the start at sign-in, shortcuts), so it is for a computer that is thrown away afterwards, such as a GitHub runner.
import { execFileSync, spawn, spawnSync } from "node:child_process";
import { createHash, createPrivateKey, createPublicKey, sign } from "node:crypto";
import fs from "node:fs";
import http from "node:http";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

const windows = process.platform === "win32";
if (windows && !process.env.CI) throw new Error("this installs Galaxia for real: only on a computer to throw away");
const repository = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "../..");
const builds = path.resolve(process.argv[2] || fs.mkdtempSync(path.join(os.tmpdir(), "galaxia-builds-")));
const work = fs.mkdtempSync(path.join(os.tmpdir(), "galaxia-test-"));
const exe = windows ? ".exe" : "";
const root = windows ? path.join(process.env.ProgramFiles, "Galaxia") : path.join(work, "programs");
const data = windows ? path.join(process.env.ProgramData, "Galaxia") : path.join(work, "data");
const field = "http://localhost:8770", fms = "http://localhost:8080", github = "http://127.0.0.1:8799";
const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
const setup = path.join(root, "galaxia-setup" + exe);

let checks = 0;
function check(what, holds, detail = "") {
  if (!holds) throw new Error("NOT SO: " + what + " " + (typeof detail === "string" ? detail : JSON.stringify(detail)));
  console.log("ok  " + what);
  checks++;
}
// The installed programs' rules in Windows' firewall.
const firewall = () => run("netsh", "advfirewall", "firewall", "show", "rule", "name=Galaxia (installed programs)", "verbose").text;
const read = (file) => fs.readFileSync(file, "utf8");
const installed = () => JSON.parse(read(path.join(root, "installed.json")));
const run = (program, ...args) => {
  const result = spawnSync(program, args, { encoding: "utf8", timeout: 120000 });
  return { ok: result.status === 0, text: (result.stdout || "") + (result.stderr || "") };
};
// Starts a program that goes on by itself.
const begin = (...args) => spawn(setup, args, { detached: true, stdio: "ignore" }).unref();
const ask = async (address, options) => {
  const response = await fetch(address, options);
  return { status: response.status, body: await response.json().catch(() => ({})) };
};
const post = (address, body) => ask(address, { method: "POST", body: body && JSON.stringify(body) });
const update = async () => (await ask(field + "/api/update")).body;
const runs = (address) => fetch(address, { redirect: "manual" }).then(() => true, () => false);
async function until(what, holds, seconds = 60) {
  for (const end = Date.now() + seconds * 1000; Date.now() < end; await sleep(200)) {
    const value = await Promise.resolve().then(holds).catch(() => false);
    if (value) { check(what, true); return value; }
  }
  const log = path.join(root, "switch.log");
  throw new Error("NOT SO after " + seconds + " s: " + what + "\n" + JSON.stringify(await update().catch(String)) +
    (fs.existsSync(log) ? "\n" + read(log) : ""));
}

// ---- builds
const keyOf = (seed) => createPrivateKey({ key: Buffer.concat([Buffer.from("302e020100300506032b657004220420", "hex"), Buffer.alloc(32, seed)]),
  format: "der", type: "pkcs8" });
const key = keyOf(7), stranger = keyOf(8);
const publicKey = createPublicKey(key).export({ format: "der", type: "spki" }).subarray(-32).toString("base64");
const flags = `-X github.com/DavidMasin/galaxia-fms/update.testKey=${publicKey} ` +
  `-X github.com/DavidMasin/galaxia-fms/update.latestUrl=${github}/latest ` +
  `-X github.com/DavidMasin/galaxia-fms/update.downloadPrefix=${github}/files/`;
for (const version of ["9.1.0", "9.2.0"]) {
  if (fs.existsSync(path.join(builds, `galaxia-field-pc.v${version}.zip`))) continue;
  console.log("building " + version);
  execFileSync("bash", ["tools/installer/build.sh", version, builds, windows ? "windows" : "linux"],
    { cwd: repository, stdio: "inherit", env: { ...process.env, GALAXIA_LDFLAGS: flags } });
  for (const kind of ["field", "ds"]) {
    fs.renameSync(path.join(builds, `galaxia-${kind}-setup${exe}`), path.join(builds, `${kind}-setup-${version}${exe}`));
  }
}

// ---- GitHub
const release = { version: "9.2.0", damage: false, slow: false, signer: key };
const packageFile = (version, kind = "field") => path.join(builds, `galaxia-${kind}-pc.v${version}.zip`);
const kinds = () => ["field", "ds"].filter((kind) => fs.existsSync(packageFile(release.version, kind)));
const nameOf = (kind) => path.basename(packageFile(release.version, kind));
const checksums = () => kinds().map((kind) => createHash("sha256").update(fs.readFileSync(packageFile(release.version, kind))).digest("hex") +
  "  " + nameOf(kind) + "\n").join("");
const server = http.createServer(async (request, response) => {
  if (request.url === "/latest") {
    const file = (one, size) => ({ name: one, browser_download_url: `${github}/files/v${release.version}/${one}`, size });
    response.end(JSON.stringify({ tag_name: "v" + release.version, body: "What is new", html_url: github,
      published_at: "2026-12-26T12:00:00Z",
      assets: [...kinds().map((kind) => file(nameOf(kind), fs.statSync(packageFile(release.version, kind)).size)), file("SHA256SUMS.txt", 200),
        ...(release.signer ? [file("SHA256SUMS.txt.sig", 89)] : [])] }));
  } else if (request.url.endsWith("SHA256SUMS.txt")) {
    response.end(checksums());
  } else if (request.url.endsWith("SHA256SUMS.txt.sig")) {
    response.end(sign(null, Buffer.from("Galaxia release checksums, version 1\n" + checksums()), release.signer).toString("base64") + "\n");
  } else {
    const bytes = fs.readFileSync(path.join(builds, path.basename(request.url)));
    if (release.damage) bytes[bytes.length >> 1] ^= 1;
    response.setHeader("Content-Length", bytes.length);
    if (!release.slow) { response.end(bytes); return; }
    for (let at = 0; at < bytes.length && !response.destroyed; at += 65536) { response.write(bytes.subarray(at, at + 65536)); await sleep(250); }
    response.end();
  }
}).listen(8799, "127.0.0.1");

// ---- a match, played from Match Play
let match = null;
async function matchPlay(...messages) {
  if (!match) {
    match = new WebSocket(fms.replace("http", "ws") + "/match_play/websocket");
    await new Promise((resolve, reject) => { match.onopen = resolve; match.onerror = reject; });
  }
  for (const [type, value] of messages) match.send(JSON.stringify({ type, data: value }));
  await sleep(400);
}
const startMatch = () => matchPlay(...["R1", "R2", "R3", "B1", "B2", "B3"].map((station) => ["toggleBypass", station]),
  ["startMatch", { muteMatchSounds: true }]);
const matchRuns = async () => (await ask(fms + "/setup/field/status")).body.matchRunning;

try {
  // ---- an older copy, as it is used today: programs and data in one folder
  const older = path.join(work, "older");
  fs.mkdirSync(path.join(older, "static", "logs"), { recursive: true });
  fs.mkdirSync(path.join(older, "games", "mine"), { recursive: true });
  fs.mkdirSync(path.join(older, "firmware"));
  const old = path.join(older, "galaxia-field" + exe);
  execFileSync("go", ["build", "-o", old, "./cmd/galaxia-field"], { cwd: repository });
  const settings = path.join(older, "galaxia-field.yaml");
  const oldField = spawn(old, ["-no-window"], { stdio: "ignore" });
  await until("the older copy runs", () => runs(field + "/api/state"));
  await until("it has written its settings", () => fs.existsSync(settings));
  await sleep(500);
  check("the older copy has no Update button that works", (await update()).installed === false);
  fs.writeFileSync(path.join(older, "static", "logs", "20261224120000_Practice_Match_P1_5987.csv"), "matchTimeSec\n1\n");
  fs.writeFileSync(path.join(older, "games", "mine", "game.yaml"), read(path.join(repository, "games/ball-count/game.yaml")).replace(/^id: .*/m, "id: mine"));
  fs.writeFileSync(path.join(older, "firmware", "radio.img.enc"), "firmware");
  fs.writeFileSync(path.join(older, "notes.txt"), "not Galaxia's");
  const install = (version, ...more) => run(path.join(builds, `field-setup-${version}${exe}`), "-quiet", "-open=false", ...(windows ? [] : ["-root", root, "-data", data]), ...more);

  check("installing waits until the older copy is closed", /runs now/.test(install("9.1.0", "-from", older).text));
  oldField.kill("SIGKILL");
  await until("it is closed", async () => !(await runs(field)));
  fs.writeFileSync(settings, read(settings).replace(/^field_name: .*/m, "field_name: Our field").replace(/^( +)exe: galaxia-fms.exe$/m, '$1exe: galaxia-fms.exe\n$1args: ["-dev", "-no-window"]'));
  check("the older copy's settings are ours", /Our field/.test(read(settings)) && /-dev/.test(read(settings)), read(settings));
  check("a folder without Galaxia in it is refused", !install("9.1.0", "-from", work).ok);
  check("and leaves nothing installed", !fs.existsSync(path.join(root, "installed.json")));
  const first = install("9.1.0", "-from", older);
  check("installs", first.ok, first.text);
  check("9.1.0 is in use", installed().current === "9.1.0");
  for (const file of ["galaxia-field.yaml", "games/mine/game.yaml", "firmware/radio.img.enc", "static/logs/20261224120000_Practice_Match_P1_5987.csv"]) {
    check("took along " + file, read(path.join(data, file)) === read(path.join(older, file)));
  }
  check("has the guard, and leaves it off", fs.existsSync(path.join(root, "versions", "9.1.0", "galaxia-guard" + exe)) &&
    !(windows && fs.existsSync(path.join(process.env.ProgramFiles, "Galaxia Guard"))));
  check("left the rest", !fs.existsSync(path.join(data, "notes.txt")) && !fs.existsSync(path.join(data, "galaxia-field" + exe)));
  if (windows) {
    const task = run("schtasks", "/Query", "/TN", "Galaxia\\Start the field programs", "/XML");
    check("starts at sign-in, as administrator, on battery and at normal priority", task.ok && task.text.includes("HighestAvailable") &&
      /<DisallowStartIfOnBatteries>false/.test(task.text) && /<Priority>5/.test(task.text), task.text);
    check("has the guard in the Start menu", fs.existsSync(path.join(process.env.ProgramData, "Microsoft/Windows/Start Menu/Programs/Galaxia Guard.lnk")));
    check("has shortcuts", fs.existsSync(path.join(process.env.ProgramData, "Microsoft/Windows/Start Menu/Programs/Galaxia Field.lnk")));
    check("lets the field in through the firewall without a question", ["fms", "field"].every((name) => firewall().includes(`9.1.0\\galaxia-${name}.exe`)), firewall());
    const rights = run("icacls", data).text;
    check("keeps the data from other users", !/\\Users:|Everyone:|CREATOR OWNER/.test(rights), rights);
    const programs = run("icacls", path.join(root, "versions", "9.1.0")).text;
    check("lets users run the programs but not change them", /\\Users:.*\(RX\)/.test(programs) && !/\\Users:.*\((F|M|W)\)/.test(programs), programs);
  }

  // ---- the start at sign-in, asked of Windows by hand
  if (windows) {
    const start = run("schtasks", "/Run", "/TN", "Galaxia\\Start the field programs");
    check("Windows runs the start at sign-in", start.ok, start.text);
    await until("it starts Galaxia Field", () => runs(field + "/api/state"));
    await sleep(2000);
    await post(field + "/api/quit");
    await until("it closes again", async () => !(await runs(field)));
    await sleep(1000);
  }

  // ---- both programs run
  begin("start", "field", "-no-window");
  await until("Galaxia Field runs", () => runs(field + "/api/state"));
  begin("start", "fms", "-dev", "-no-window");
  await until("Galaxia FMS runs", () => runs(fms + "/api/v1/games"));
  check("the settings are in use", (await ask(field + "/api/state")).body.fieldName === "Our field");
  check("our game is there, and the built-in ones", ["mine", "ball-count"].every((id) => read(path.join(data, "games", id, "game.yaml"))));
  check("the match logs are served from the data folder", (await fetch(fms + "/static/logs/20261224120000_Practice_Match_P1_5987.csv")).ok);
  check("the program's own pictures too", (await fetch(fms + "/static/img/game-logo.png")).ok);
  await fetch(fms + "/setup/teams", { method: "POST", body: new URLSearchParams({ teamNumbers: "5987" }) });
  check("the database is in the data folder", fs.existsSync(path.join(data, "event.db")));
  check("the button is not open to other computers' pages", (await ask(field + "/api/update/check", { method: "POST", headers: { Origin: "http://evil.example" } })).status === 403);

  // ---- a damaged download
  release.damage = true;
  check("finds 9.2.0", (await post(field + "/api/update/check")).body.newer === true);
  await post(field + "/api/update/install");
  await until("a damaged download is refused", async () => /checksum/.test((await update()).problem || ""));
  check("nothing of it stays", !fs.existsSync(path.join(root, "versions", "9.2.0")) && fs.readdirSync(path.join(root, "versions")).length === 1);
  check("both programs still run", await runs(fms) && await runs(field));
  release.damage = false;

  // ---- a release that is not signed, or by somebody else
  release.signer = null;
  check("a release without a signature is not offered", /not signed yet/.test((await post(field + "/api/update/check")).body.available.problem));
  await post(field + "/api/update/install");
  await until("nor installed", async () => /not signed yet/.test((await update()).problem || ""));
  release.signer = stranger;
  await post(field + "/api/update/check");
  await post(field + "/api/update/install");
  await until("somebody else's signature is refused", async () => /not signed with Galaxia's own key/.test((await update()).problem || ""));
  check("and 9.1.0 is alone", fs.readdirSync(path.join(root, "versions")).join() === "9.1.0" && await runs(fms));
  release.signer = key;
  await post(field + "/api/update/check");

  // ---- a match
  release.slow = true;
  check("the download begins", (await post(field + "/api/update/install")).status === 200);
  await until("it is under way", async () => (await update()).done > 100000);
  await startMatch();
  await until("a match runs", matchRuns);
  await until("the download stops for the match", async () => /match is running/.test((await update()).problem || ""), 15);
  check("the match goes on", await matchRuns());
  release.slow = false;
  let answer = await post(field + "/api/update/install");
  check("no update begins during a match", answer.status === 409 && /match is running/.test(answer.body.error), answer.body);
  check("Galaxia FMS does not close during a match", (await post(fms + "/setup/field/close")).status === 409);
  answer = install("9.2.0");
  check("nor does the setup program change it", !answer.ok && /match is running/.test(answer.text) && installed().current === "9.1.0", answer.text);
  await until("the robots are on", async () => (await ask(fms + "/api/v1/match")).body.state === "in_match");
  await matchPlay(["abortMatch", null]);
  answer = await post(fms + "/setup/field/close");
  check("nor before the match is committed", answer.status === 409 && /not committed/.test(answer.body.error), answer.body);
  await matchPlay(["discardResults", null]);

  // ---- the program is ended in the middle of a download
  release.slow = true;
  await post(field + "/api/update/install");
  await until("a download is under way again", async () => (await update()).done > 100000);
  run(windows ? "taskkill" : "pkill", ...(windows ? ["/F", "/IM", "galaxia-field.exe"] : ["-9", "-x", "galaxia-field"]));
  await until("Galaxia Field is gone", async () => !(await runs(field)));
  release.slow = false;
  begin("start", "field", "-no-window");
  await until("it starts as before", async () => (await update()).version === "9.1.0");

  // ---- the update
  match = null;
  await post(field + "/api/update/check");
  check("the update begins", (await post(field + "/api/update/install")).status === 200);
  await until("9.2.0 is in use", async () => (await update()).version === "9.2.0" && installed().last?.ok, 120);
  check("Galaxia FMS is back too", await runs(fms + "/api/v1/games"));
  check("with its data", /5987/.test(await (await fetch(fms + "/setup/teams")).text()));
  check("the leftovers are gone, the version before is kept", fs.readdirSync(path.join(root, "versions")).sort().join() === "9.1.0,9.2.0");
  const copies = fs.readdirSync(path.join(data, "before updates"));
  check("the data from before was copied", copies.length === 1 && ["event.db", "galaxia-field.yaml"].every((file) => fs.existsSync(path.join(data, "before updates", copies[0], file))));

  if (windows) check("the firewall knows the new version", firewall().includes("9.2.0\\galaxia-fms.exe"), firewall());

  // ---- an old program started by a shortcut that still leads to it
  spawn(path.join(root, "versions", "9.1.0", "galaxia-field" + exe), ["-no-window"], { detached: true, stdio: "ignore" }).unref();
  await sleep(1500);
  check("the old version hands over to the one in use", (await update()).version === "9.2.0");

  // ---- back
  check("going back begins", (await post(field + "/api/update/back")).status === 200);
  await until("9.1.0 is in use again", async () => (await update()).version === "9.1.0" && installed().last?.to === "9.1.0" && installed().last.ok, 120);
  check("with the data", await runs(fms) && /5987/.test(await (await fetch(fms + "/setup/teams")).text()));

  // ---- back and forth with the power going away at different moments: galaxia-setup and the programs end at once
  const both = ["galaxia-setup", "galaxia-field", "galaxia-fms"];
  for (const wait of [0, 400, 1000, 2000, 4000, 8000]) {
    const from = (await update()).version, to = from === "9.1.0" ? "9.2.0" : "9.1.0";
    check(`a change from ${from} to ${to} begins`, (await post(field + "/api/update/use", { version: to })).status === 200);
    await until("the programs close", async () => !(await runs(field)));
    await sleep(wait);
    for (const name of both) run(windows ? "taskkill" : "pkill", ...(windows ? ["/F", "/IM", name + ".exe"] : ["-9", "-x", name.slice(0, 15)]));
    await until("all is dark", async () => !(await runs(field)) && !(await runs(fms)));
    const current = installed().current;
    begin("start", "field", "-no-window");
    await until(`cut after ${wait} ms, ${current} starts`, async () => (await update()).version === current);
    begin("start", "fms", "-dev", "-no-window");
    await until("with Galaxia FMS", () => runs(fms + "/api/v1/games"));
    check("and the data", /5987/.test(await (await fetch(fms + "/setup/teams")).text()));
  }

  // ---- back with the data from before the update, and the way back without a program
  if ((await update()).version === "9.1.0") {
    await post(field + "/api/update/use", { version: "9.2.0" });
    await until("9.2.0 is in use once more", async () => (await update()).version === "9.2.0" && installed().last?.ok, 120);
  } else {
    // The copy of the data has to be of a whole change.
    await post(field + "/api/update/use", { version: "9.1.0" });
    await until("9.1.0 is in use", async () => (await update()).version === "9.1.0" && installed().last?.ok, 120);
    await post(field + "/api/update/use", { version: "9.2.0" });
    await until("9.2.0 is in use once more", async () => (await update()).version === "9.2.0" && installed().last?.ok, 120);
  }
  await fetch(fms + "/setup/teams", { method: "POST", body: new URLSearchParams({ teamNumbers: "1690" }) });
  check("a team is added after the update", /1690/.test(await (await fetch(fms + "/setup/teams")).text()));
  check("the way back in the Start menu waits for the programs", /press Go back there/.test(run(setup, "back", "-quiet").text));
  check("going back to the data from before begins", (await post(field + "/api/update/back?data=before")).status === 200);
  await until("9.1.0 is in use with it", async () => (await update()).version === "9.1.0" && installed().last?.to === "9.1.0" && installed().last.ok, 120);
  const teams = await (await fetch(fms + "/setup/teams")).text();
  check("the data is the one from before", /5987/.test(teams) && !/1690/.test(teams));
  await post(fms + "/setup/field/close");
  await post(field + "/api/quit");
  await until("both are closed", async () => !(await runs(field)) && !(await runs(fms)));
  await sleep(1000);
  answer = run(setup, "back", "-quiet");
  check("the way back in the Start menu works", answer.ok && installed().current === "9.2.0", answer.text);
  answer = run(setup, "back", "-quiet");
  check("both ways", answer.ok && installed().current === "9.1.0", answer.text);

  // ---- damaged programs, which the setup program of the same version repairs
  fs.writeFileSync(path.join(root, "versions", "9.1.0", "templates", "base.html"), "damaged");
  answer = install("9.1.0");
  check("damaged programs are repaired", answer.ok && /repaired/.test(answer.text), answer.text);
  begin("start", "field", "-no-window");
  await until("Galaxia Field runs again", () => runs(field + "/api/state"));
  begin("start", "fms", "-dev", "-no-window");
  await until("Galaxia FMS too", () => runs(fms + "/api/v1/games"));

  // ---- accounts, after which Galaxia FMS asks for a login: the field app still gets in
  const account = await fetch(fms + "/setup/users", { method: "POST", redirect: "manual", body: new URLSearchParams(
    { username: "tester", password: "a long password", field_name: "Our field", sign_in: "on" }) });
  const cookie = (account.headers.getSetCookie()[0] || "").split(";")[0];
  check("the first account is made", cookie !== "", account.status);
  check("the FMS asks for a login now", (await fetch(fms + "/setup/teams", { redirect: "manual" })).status !== 200);
  check("but tells the field app about matches", (await ask(field + "/api/match")).body.busy === false);

  // ---- a version whose Galaxia FMS does not start
  const broken = path.join(work, "broken");
  fs.cpSync(path.join(root, "versions", "9.2.0"), broken, { recursive: true });
  fs.writeFileSync(path.join(work, "main.go"), 'package main\n\nimport "os"\n\nfunc main() { os.Exit(3) }\n');
  execFileSync("go", ["build", "-o", path.join(broken, "galaxia-fms" + exe), path.join(work, "main.go")], { cwd: repository });
  execFileSync("go", ["run", "./tools/installer", "-kind", "field-pc", "-version", "9.3.0", "-folder", broken, "-out", packageFile("9.3.0")], { cwd: repository });
  release.version = "9.3.0";
  await post(field + "/api/update/check");
  await post(field + "/api/update/install");
  await until("a version that does not work is taken back by itself", async () => (await update()).last?.to === "9.3.0" && (await update()).phase === "", 120);
  const after = await update();
  check("9.1.0 is in use and says why", after.version === "9.1.0" && !after.last.ok && /Galaxia FMS closed as it started/.test(after.last.message), after.last);
  check("Galaxia FMS runs again", await runs(fms + "/api/v1/games"));

  // ---- the driver station computer, which needs no administrator
  release.version = "9.2.0";
  const dsRoot = windows ? path.join(process.env.LOCALAPPDATA, "Programs", "Galaxia") : path.join(work, "ds-programs");
  const dsData = windows ? path.join(process.env.LOCALAPPDATA, "Galaxia") : path.join(work, "ds-data");
  const dsSetup = path.join(dsRoot, "galaxia-setup" + exe);
  const ds = "http://localhost:8780";
  const dsUpdate = async () => (await ask(ds + "/api/update")).body;
  const dsInstalled = () => JSON.parse(read(path.join(dsRoot, "installed.json")));
  const olderDs = path.join(work, "older-ds");
  fs.mkdirSync(olderDs);
  fs.writeFileSync(path.join(olderDs, "galaxia-ds.yaml"), "arrange_on_start: false\n");
  answer = run(path.join(builds, "ds-setup-9.1.0" + exe), "-quiet", "-open=false", "-from", olderDs, ...(windows ? [] : ["-root", dsRoot, "-data", dsData]));
  check("the driver station's setup installs", answer.ok && dsInstalled().current === "9.1.0", answer.text);
  check("with its settings", /arrange_on_start: false/.test(read(path.join(dsData, "galaxia-ds.yaml"))));
  if (windows) check("it starts at sign-in", run("reg", "query", "HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Run").text.includes(dsSetup));
  spawn(dsSetup, ["start", "ds", "-no-window"], { detached: true, stdio: "ignore" }).unref();
  await until("Galaxia Driver Station runs", async () => (await dsUpdate()).version === "9.1.0");
  check("it finds 9.2.0", (await post(ds + "/api/update/check")).body.newer === true);
  answer = await post(ds + "/api/update/install");
  check("its update begins", answer.status === 200, answer.body);
  await until("9.2.0 of it is in use", async () => (await dsUpdate()).version === "9.2.0" && dsInstalled().last?.ok, 120);
  check("its way back begins", (await post(ds + "/api/update/back")).status === 200);
  await until("9.1.0 of it is in use again", async () => (await dsUpdate()).version === "9.1.0" && dsInstalled().last?.to === "9.1.0", 120);
  run(windows ? "taskkill" : "pkill", ...(windows ? ["/F", "/IM", "galaxia-ds.exe"] : ["-9", "-x", "galaxia-ds"]));
  await until("it is closed too", async () => !(await runs(ds)));
  await sleep(1000);
  answer = run(dsSetup, "uninstall", "-quiet");
  check("it uninstalls and leaves the data", answer.ok && !fs.existsSync(path.join(dsRoot, "versions")) && fs.existsSync(path.join(dsData, "galaxia-ds.yaml")), answer.text);
  check("the field programs were left alone", await runs(fms) && await runs(field));

  // ---- a newer setup program from a thumb drive, without the internet
  server.close(); server.closeAllConnections();
  answer = install("9.2.0");
  check("a newer setup program updates what runs", answer.ok && /from 9.1.0 to 9.2.0/.test(answer.text), answer.text);
  await until("9.2.0 runs", async () => (await update()).version === "9.2.0");
  check("an older setup program is refused", !install("9.1.0").ok && installed().current === "9.2.0");
  check("without the internet the button says so", /internet/.test((await post(field + "/api/update/check")).body.error));

  // ---- uninstall
  check("uninstalling waits until the programs are closed", !run(setup, "uninstall", "-quiet").ok);
  await ask(fms + "/setup/field/close", { method: "POST", headers: { Cookie: cookie } });
  await post(field + "/api/quit");
  await until("both closed", async () => !(await runs(fms)) && !(await runs(field)));
  await sleep(1000);
  const removed = run(setup, "uninstall", "-quiet");
  check("uninstalls", removed.ok, removed.text);
  check("the programs are gone", !fs.existsSync(path.join(root, "versions")) && !fs.existsSync(path.join(root, "installed.json")));
  check("the data stays", fs.existsSync(path.join(data, "event.db")));
  if (windows) check("the firewall's rules are gone", !/galaxia/.test(firewall()), firewall());
  if (windows) check("nothing starts at sign-in any more", !run("schtasks", "/Query", "/TN", "Galaxia\\Start the field programs").ok);
  if (windows) {
    const pending = run("reg", "query", "HKLM\\SYSTEM\\CurrentControlSet\\Control\\Session Manager", "/v", "PendingFileRenameOperations").text;
    check("the setup program is out of the way", !fs.existsSync(setup));
    check("the next restart deletes no program that is installed again before it", /galaxia-setup-removed/.test(pending) && !pending.toLowerCase().includes(setup.toLowerCase()), pending);
  }
  answer = install("9.2.0");
  check("it installs again without a restart", answer.ok && fs.existsSync(setup) && installed().current === "9.2.0", answer.text);
  check("the older copy is as it was", /Our field/.test(read(settings)) && fs.existsSync(old) && fs.existsSync(path.join(older, "firmware", "radio.img.enc")));
  console.log(`All ${checks} checks hold.`);
  process.exit(0);
} catch (error) {
  console.error(error);
  for (const file of [path.join(data, "galaxia-field.log"), path.join(root, "switch.log")]) {
    if (fs.existsSync(file)) console.error("---- " + file + "\n" + read(file).split("\n").slice(-40).join("\n"));
  }
  if (!windows) run("pkill", "-9", "-f", work); // On Windows the whole computer goes.
  process.exit(1);
}

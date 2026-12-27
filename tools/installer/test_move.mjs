// Tries the first move to the installed programs, the way it goes on a real field: a Galaxia that was copied by hand,
// with an event in it, runs in its own windows; the setup programs' windows are clicked through; old and new programs
// work together in between; and the way back to the older folder still works.
//
//   node tools/installer/test_move.mjs <folder with the setup programs> <older copy>...
//
// It installs for real and gives the computer the field's addresses, so it is only for a Windows computer that is
// thrown away afterwards. It needs playwright-core. CI runs it with the programs of the last release and of a later
// day; pictures of the windows go to the folder in PICTURES.
import { execFileSync, spawn, spawnSync } from "node:child_process";
import fs from "node:fs";
import http from "node:http";
import os from "node:os";
import path from "node:path";
import { chromium } from "playwright-core";

if (process.platform !== "win32" || !process.env.CI) throw new Error("only on a Windows computer to throw away");
const [setups, ...olders] = process.argv.slice(2).map((folder) => path.resolve(folder));
const pictures = path.resolve(process.env.PICTURES || "pictures");
fs.mkdirSync(pictures, { recursive: true });
const root = path.join(process.env.ProgramFiles, "Galaxia"), data = path.join(process.env.ProgramData, "Galaxia");
const dsRoot = path.join(process.env.LOCALAPPDATA, "Programs", "Galaxia"), dsData = path.join(process.env.LOCALAPPDATA, "Galaxia");
const field = "http://localhost:8770", fms = "http://localhost:8080", ds = "http://localhost:8780";
const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

let checks = 0, stage = "";
function check(what, holds, detail = "") {
  if (!holds) throw new Error("NOT SO: " + what + " " + (typeof detail === "string" ? detail : JSON.stringify(detail)));
  console.log("ok  " + what);
  checks++;
}
const run = (program, ...args) => {
  const result = spawnSync(program, args, { encoding: "utf8", timeout: 120000 });
  return { ok: result.status === 0, text: (result.stdout || "") + (result.stderr || "") };
};
const powershell = (script) => run("powershell", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", script);
const ask = async (address, options) => {
  const response = await fetch(address, { signal: AbortSignal.timeout(20000), ...options });
  return { status: response.status, body: await response.json().catch(() => ({})) };
};
const post = (address, body) => ask(address, { method: "POST", body: body && JSON.stringify(body) });
const page = async (address) => (await fetch(address)).text();
const runs = (address) => fetch(address, { redirect: "manual", signal: AbortSignal.timeout(3000) }).then(() => true, () => false);
async function until(what, holds, seconds = 60) {
  let last;
  for (const end = Date.now() + seconds * 1000; Date.now() < end; await sleep(300)) {
    last = await Promise.resolve().then(holds).catch((error) => { last = String(error); return false; });
    if (last) { check(what, true); return last; }
  }
  throw new Error("NOT SO after " + seconds + " s: " + what);
}
let picture = 0;
function look(name) {
  const file = path.join(pictures, `${stage}-${String(++picture).padStart(2, "0")}-${name}.png`);
  powershell("Add-Type -AssemblyName System.Windows.Forms, System.Drawing; $b = [Windows.Forms.SystemInformation]::VirtualScreen; " +
    "$i = New-Object Drawing.Bitmap $b.Width, $b.Height; [Drawing.Graphics]::FromImage($i).CopyFromScreen($b.Location, [Drawing.Point]::Empty, $b.Size); " +
    `$i.Save('${file}')`);
}

// ---- programs in their own windows, whose pages can be looked into through WebView2's debugging port
let port = 9300;
async function open(program, args = [], cwd = path.dirname(program)) {
  const mine = ++port;
  // As a policy, since WebView2 does not take it from the environment of a program that runs as administrator.
  run("reg", "add", "HKLM\\Software\\Policies\\Microsoft\\Edge\\WebView2\\AdditionalBrowserArguments", "/v", path.basename(program),
    "/t", "REG_SZ", "/d", "--remote-debugging-port=" + mine, "/f");
  spawn(program, args, { cwd, detached: true, stdio: "ignore" }).unref();
  return mine;
}
async function pageOf(debugPort) {
  let browser;
  await until("its window shows a page", async () => {
    browser = await chromium.connectOverCDP("http://127.0.0.1:" + debugPort, { timeout: 5000 });
    return browser.contexts()[0]?.pages().length > 0;
  }).catch((error) => {
    console.error(powershell("Get-CimInstance Win32_Process -Filter \"Name='msedgewebview2.exe'\" | ForEach-Object { $_.CommandLine }").text.slice(0, 3000));
    console.error(powershell("Add-Type -AssemblyName UIAutomationClient, UIAutomationTypes; $w = [Windows.Automation.AutomationElement]::RootElement.FindFirst('Children', " +
      "(New-Object Windows.Automation.PropertyCondition ([Windows.Automation.AutomationElement]::NameProperty), 'Galaxia Setup')); " +
      "$w.FindAll('Descendants', [Windows.Automation.Condition]::TrueCondition) | ForEach-Object { $_.Current.ControlType.ProgrammaticName + ' ' + $_.Current.Name }").text);
    throw error;
  });
  return { page: browser.contexts()[0].pages()[0], leave: () => browser.close() };
}
const kill = (...names) => names.forEach((name) => run("taskkill", "/F", "/IM", name + ".exe"));
async function closeAll() {
  kill("galaxia-field", "galaxia-fms", "galaxia-ds", "msedge"); // Version 1.1.3 shows its pages in Edge.
  await until("everything is closed", async () => !(await runs(fms)) && !(await runs(field)) && !(await runs(ds)));
  await sleep(1000);
}
const windows = () => powershell("Get-Process | Where-Object MainWindowTitle | ForEach-Object { $_.ProcessName + ': ' + $_.MainWindowTitle + ' <' + $_.Path + '>' }").text;
const programPath = (name) => powershell(`(Get-Process ${name} -ErrorAction SilentlyContinue).Path`).text.trim();

console.log(powershell("Set-DisplayResolution -Width 1920 -Height 1080 -Force").text.trim()); // To see whole windows.

// ---- the field around it: this computer has the FMS computer's address, and a radio in FMS mode answers
for (const address of ["10.0.100.5", "10.0.100.2"]) {
  console.log(run("netsh", "interface", "ipv4", "add", "address", "Loopback Pseudo-Interface 1", address, "255.255.255.0").text.trim());
}
run("net", "stop", "http", "/y"); // Windows' own web server, which has port 80 on GitHub's computers.
await sleep(3000);
http.createServer((request, response) => {
  response.setHeader("Content-Type", "application/json");
  response.end(JSON.stringify({ version: "VH-109_AP_PRACTICE_1.2.9-02102025", status: "ACTIVE", channel: 93, stationStatuses: {} }));
}).listen(80, "10.0.100.2");

async function matchPlay(messages) {
  const socket = new WebSocket(fms.replace("http", "ws") + "/match_play/websocket");
  await new Promise((resolve, reject) => { socket.onopen = resolve; socket.onerror = reject; });
  for (const [type, value, wait] of messages) { socket.send(JSON.stringify({ type, data: value })); await sleep(wait || 400); }
  socket.close();
}

// What of the event has to be the same wherever the database goes.
async function event() {
  const matches = (await ask(fms + "/api/matches/practice")).body;
  return JSON.stringify({ teams: [...new Set((await page(fms + "/setup/teams")).match(/\/setup\/teams\/\d+\/edit/g))].sort(),
    matches: matches.map?.((match) => [match.ShortName, match.Red1, match.Blue3, match.Status, !!match.Result]) });
}

// The driver station app finds the field, and its stop reaches Galaxia.
async function stopWorks(what) {
  await until(what + ": the driver station finds the field", async () => (await ask(ds + "/api/state")).body.field?.found, 40);
  const state = await until(what + ": its stops go through Galaxia", async () => {
    const answer = (await ask(ds + "/api/state")).body;
    const { connected, approved, bound, route } = answer.panel;
    return connected && approved && route === "fms" && bound !== false && answer; // Version 1.1.3 has no "bound".
  }, 60).catch(async (error) => { throw new Error(error.message + " " + JSON.stringify((await ask(ds + "/api/state")).body.panel)); });
  const socket = new WebSocket(fms.replace("http", "ws") + "/match_play/websocket");
  let stopped = false;
  socket.onmessage = ({ data }) => {
    const { type, data: status } = JSON.parse(data);
    if (type === "arenaStatus") stopped ||= status.AllianceStations.R1.EStop;
  };
  await new Promise((resolve, reject) => { socket.onopen = resolve; socket.onerror = reject; });
  const answer = await post(ds + "/api/stop", { kind: "estop" });
  check(what + ": a stop is sent through Galaxia", answer.status === 200 && answer.body.route === "fms", answer.body);
  await until(what + ": Galaxia FMS stops the robot in R1", () => stopped, 5);
  socket.close();
  console.log("    in mode " + state.field.state.mode);
}

async function move(older, name) {
  stage = name;
  picture = 0;
  const home = path.join(os.homedir(), "Documents", "David", "galaxia-fms-usb", "galaxia-fms");
  const dsHome = path.join(os.homedir(), "Documents", "David", "ds");
  for (const folder of [home, dsHome, root, data, dsRoot, dsData]) fs.rmSync(folder, { recursive: true, force: true });
  fs.cpSync(older, home, { recursive: true });
  fs.mkdirSync(dsHome, { recursive: true });
  fs.copyFileSync(path.join(older, "galaxia-ds.exe"), path.join(dsHome, "galaxia-ds.exe"));
  fs.mkdirSync(path.join(home, "firmware"), { recursive: true });
  fs.writeFileSync(path.join(home, "firmware", "VH-109_AP_PRACTICE_1.2.9.img.enc"), "firmware");

  console.log("\n==== " + name + ": an event in the older programs");
  await open(path.join(home, "galaxia-field.exe"));
  await until("the older field app runs", () => runs(field + "/api/state"));
  await open(path.join(home, "galaxia-fms.exe"));
  await until("the older FMS runs", () => runs(fms + "/api/v1/games"));
  await sleep(4000);
  look("older-programs");
  console.log(windows());
  await fetch(fms + "/setup/teams", { method: "POST", body: new URLSearchParams({ teamNumbers: "5987\r\n5951\r\n1690\r\n1577\r\n2056\r\n254\r\n118" }) });
  const browser = await chromium.launch({ channel: "msedge" });
  const view = await browser.newPage();
  await view.goto(fms + "/setup/settings");
  await view.locator('input[name="name"]').fill("Our practice event");
  await Promise.all([view.waitForNavigation(), view.evaluate(() => document.getElementById("settingsForm").submit())]);
  const start = new Date(Date.now() + 3600e3), text = (date) => date.toISOString().slice(0, 10) + " 10:00:00 AM";
  for (const [step, fields] of [["generate", { matchType: "practice", numScheduleBlocks: "1", startTime0: text(start), numMatches0: "7", matchSpacingSec0: "600" }],
    ["save?matchType=practice", { matchType: "practice" }]]) {
    const answer = await fetch(fms + "/setup/schedule/" + step, { method: "POST", redirect: "manual", body: new URLSearchParams(fields) });
    console.log("    schedule " + step + " " + answer.status);
  }
  const matches = (await ask(fms + "/api/matches/practice")).body;
  check("it has a schedule", matches.length >= 7, matches);
  await matchPlay([["loadMatch", { matchId: matches[0].Id }], ...["R1", "R2", "R3", "B1", "B2", "B3"].map((station) => ["toggleBypass", station]),
    ["startMatch", { muteMatchSounds: true }, 12000], ["abortMatch", null, 2000], ["commitAndPost", null, 1500]]);
  await browser.close();
  const before = await event();
  console.log("    " + before);
  check("it has teams and a played match", /5987/.test(before) && /true/.test(before), before);
  await open(path.join(dsHome, "galaxia-ds.exe"));
  await until("the older driver station app runs", () => runs(ds + "/api/state"));
  await stopWorks("old with old");
  look("older-driver-station");
  const oldSettings = fs.readFileSync(path.join(dsHome, "galaxia-ds.yaml"), "utf8");

  console.log("\n==== " + name + ": the driver station computer first (the wrong way round)");
  kill("galaxia-ds");
  await sleep(1500);
  await setUp("ds", dsHome);
  await stopWorks("new driver station with old field");
  check("it keeps the stop panel's name and token", ["device_id", "token"].every((key) => new RegExp(`^${key}: .*`, "m").exec(oldSettings)[0] ===
    new RegExp(`^${key}: .*`, "m").exec(fs.readFileSync(path.join(dsData, "galaxia-ds.yaml"), "utf8"))[0]));
  look("new-driver-station-old-field");
  kill("galaxia-ds");
  await sleep(1500);

  console.log("\n==== " + name + ": the field computer");
  await closeAll();
  await setUp("field", home);
  await until("Galaxia Field came up by itself", () => runs(field + "/api/state"));
  check("it is the installed one", programPath("galaxia-field").startsWith(root), programPath("galaxia-field"));
  await sleep(4000);
  look("field-app");
  powershell("Start-Process -FilePath (Join-Path $env:PUBLIC 'Desktop\\Galaxia FMS.lnk')");
  await until("the shortcut starts Galaxia FMS", () => runs(fms + "/api/v1/games"));
  await sleep(4000);
  look("fms");
  console.log(windows());
  console.log("---- firewall\n" + rules());
  check("the event is all there", await event() === before, await event());
  check("its name too", /Our practice event/.test(await page(fms + "/setup/settings")));
  await open(path.join(dsHome, "galaxia-ds.exe"));
  await until("the older driver station app runs again", () => runs(ds + "/api/state"));
  await stopWorks("old driver station with new field");
  await until("the field computer tells that the driver station app is an older one", async () => {
    const { version, others } = (await ask(field + "/api/update")).body;
    return others?.some((one) => one.title === "Driver station" && !one.version && one.order < 0) &&
      others.some((one) => one.title.startsWith("Galaxia FMS") && one.version === version);
  }, 45);
  kill("galaxia-ds");
  await sleep(1500);
  powershell("Start-Process -FilePath (Join-Path ([Environment]::GetFolderPath('Desktop')) 'Galaxia Driver Station.lnk')");
  await until("the shortcut starts the driver station app", () => runs(ds + "/api/state"));
  await stopWorks("new with new");
  await until("the field computer sees that all have the same version", async () => {
    const { version, others } = (await ask(field + "/api/update")).body;
    return others?.length === 2 && others.every((one) => one.version === version && one.order === 0);
  }, 45);
  await sleep(3000);
  look("all-new");
  const answer = await post(ds + "/api/update/check");
  console.log("    looking for a new version now: " + JSON.stringify(answer.body).slice(0, 400));

  console.log("\n==== " + name + ": the older copies started once more, by habit");
  await closeAll();
  for (const [title, address, program, link] of [["Galaxia Field", field, path.join(home, "galaxia-field.exe"), "$env:PUBLIC 'Desktop\\Galaxia Field.lnk'"],
    ["Galaxia Driver Station", ds, path.join(dsHome, "galaxia-ds.exe"), "([Environment]::GetFolderPath('Desktop')) 'Galaxia Driver Station.lnk'"]]) {
    await open(program);
    await until(`the older ${title} runs`, () => runs(address + "/api/state"));
    await sleep(2000);
    powershell(`Start-Process -FilePath (Join-Path ${link})`);
    await until("the installed one tells of it", () => windows().includes(`An older ${title} is running`));
    look("older-runs");
    powershell(`$shell = New-Object -ComObject WScript.Shell; [void]$shell.AppActivate('An older ${title} is running'); Start-Sleep 1; $shell.SendKeys('y')`);
    const image = path.basename(program, ".exe");
    await until("and takes its place on Yes", async () => {
      const running = programPath(image).toLowerCase();
      return running && !running.includes("documents") && await runs(address + "/api/state");
    });
  }
  await open(path.join(home, "galaxia-fms.exe"));
  await until("the older FMS runs", () => runs(fms + "/api/v1/games"));
  await sleep(2000);
  powershell("Start-Process -FilePath (Join-Path $env:PUBLIC 'Desktop\\Galaxia FMS.lnk')");
  await sleep(4000);
  look("older-fms-runs");
  console.log(windows());

  console.log("\n==== " + name + ": a damaged event");
  await closeAll();
  const whole = fs.readFileSync(path.join(data, "event.db"));
  fs.writeFileSync(path.join(data, "event.db"), Buffer.alloc(whole.length));
  powershell("Start-Process -FilePath (Join-Path $env:PUBLIC 'Desktop\\Galaxia FMS.lnk')");
  await until("Galaxia FMS says why it does not start", async () => /galaxia-fms: Galaxia FMS/.test(windows()) && !(await runs(fms)));
  look("damaged-event");
  kill("galaxia-fms");
  await sleep(1500);
  fs.writeFileSync(path.join(data, "event.db"), whole);

  console.log("\n==== " + name + ": signing in to Windows");
  await closeAll();
  run("schtasks", "/Run", "/TN", "Galaxia\\Start the field programs");
  await until("Galaxia Field starts", () => runs(field + "/api/state"));
  await until("and Galaxia FMS, as the field is in FMS mode", () => runs(fms + "/api/v1/games"), 90);
  await sleep(3000);
  look("after-sign-in");

  console.log("\n==== " + name + ": back to the older programs");
  const newDatabase = path.join(os.tmpdir(), "new-event.db");
  if (process.env.WITH_ACCOUNT) { // An account made since would lock the older FMS: the guide's way around it.
    const made = await fetch(fms + "/setup/users", { method: "POST", redirect: "manual", body: new URLSearchParams({
      username: "tester", name: "Tester", password: "only for this test", field_name: "Our field", sign_in: "on" }) });
    console.log("    first account " + made.status);
    const asks = async () => (await fetch(fms + "/match_play", { redirect: "manual" })).status;
    await until("the FMS asks for a sign-in", async () => (await asks()) !== 200, 10);
    await closeAll();
    const versions = path.join(root, "versions");
    await open(path.join(versions, fs.readdirSync(versions)[0], "galaxia-fms.exe"), ["-forget-accounts"]);
    await until("the FMS opens without accounts", () => runs(fms + "/api/v1/games"));
    await until("and asks nobody to sign in", async () => (await asks()) === 200, 10);
    const guard = path.join(versions, fs.readdirSync(versions)[0], "galaxia-guard.exe");
    for (const command of ["install", "status", "remove"]) {
      const answer = run(guard, command);
      check("galaxia-guard " + command + ": " + answer.text.trim().split("\n")[0], answer.ok, answer.text);
    }
    check("the guard is gone", !/GalaxiaGuard/i.test(powershell("Get-Service | ForEach-Object { $_.Name }").text));
  }
  await closeAll();
  fs.copyFileSync(path.join(data, "event.db"), newDatabase);
  let removed = run(path.join(root, "galaxia-setup.exe"), "uninstall", "-quiet");
  check("the field programs uninstall", removed.ok, removed.text);
  removed = run(path.join(dsRoot, "galaxia-setup.exe"), "uninstall", "-quiet");
  check("the driver station's too", removed.ok, removed.text);
  for (const [what, prepare] of [["as it was left", () => {}], ["with the newer database", () => fs.copyFileSync(newDatabase, path.join(home, "event.db"))]]) {
    prepare();
    await open(path.join(home, "galaxia-field.exe"));
    await open(path.join(home, "galaxia-fms.exe"));
    await until("the older FMS runs " + what, () => runs(fms + "/api/v1/games"));
    check("with the event", await event() === before, await event());
    await open(path.join(dsHome, "galaxia-ds.exe"));
    await until("and the driver station app", () => runs(ds + "/api/state"));
    await stopWorks("back to old, " + what);
    await closeAll();
  }
}

const rules = () => powershell("Get-NetFirewallApplicationFilter | Where-Object Program -like '*galaxia*' | ForEach-Object { $r = $_ | Get-NetFirewallRule; " +
  "$p = $r | Get-NetFirewallPortFilter; \"$($r.DisplayName) | $($r.Action) | $($r.Profile) | $($p.Protocol) | $($_.Program)\" }; Get-NetFirewallProfile | ForEach-Object { \"$($_.Name): $($_.Enabled)\" }").text;

// setUp clicks through a setup program's window.
async function setUp(kind, home) {
  const debugPort = await open(path.join(setups, `galaxia-${kind}-setup.exe`));
  const { page: view, leave } = await pageOf(debugPort);
  await view.locator("input[name=source]").first().waitFor({ timeout: 20000 });
  await sleep(500);
  look("setup-" + kind);
  const offered = await view.locator("input[name=source]").evaluateAll((inputs) => inputs.map((input) => [input.value, input.checked]));
  console.log("    offered: " + JSON.stringify(offered));
  check("the setup program chose the older copy by itself", offered.some(([folder, chosen]) => chosen && folder.toLowerCase() === home.toLowerCase()), offered);
  await view.locator("#install:enabled").click();
  await view.locator("#done").waitFor({ state: "visible", timeout: 120000 }).catch(async (error) => {
    look("setup-" + kind + "-problem");
    throw new Error((await view.locator("#problem").textContent()) + error.message);
  });
  await sleep(1500);
  look("setup-" + kind + "-done");
  await view.locator("#close").click().catch(() => {});
  await leave().catch(() => {});
}

try {
  for (const older of olders) await move(older, path.basename(older));
  console.log(`All ${checks} checks hold.`);
  process.exit(0);
} catch (error) {
  console.error(error);
  look("problem");
  console.error(windows());
  for (const folder of [data, root, dsData, dsRoot, path.join(os.homedir(), "Documents", "David", "galaxia-fms-usb", "galaxia-fms"),
    path.join(os.homedir(), "Documents", "David", "ds")]) {
    for (const file of fs.existsSync(folder) ? fs.readdirSync(folder).filter((name) => name.endsWith(".log")) : []) {
      console.error("---- " + path.join(folder, file) + "\n" + fs.readFileSync(path.join(folder, file), "utf8").split("\n").slice(-30).join("\n"));
    }
  }
  process.exit(1);
}

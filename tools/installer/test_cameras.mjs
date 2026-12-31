// Clicks through the setup program of the cameras on a real Windows, as the driver station computer and as the field
// computer, over an older camera program and over itself.
//
//   node tools/installer/test_cameras.mjs <galaxia-cameras-setup.exe>...
//
// The first is installed on a computer without the cameras, and each further one over it. It installs for real, so it is
// only for a Windows computer that is thrown away afterwards. It needs playwright-core. Pictures of the window go to the
// folder in PICTURES.
import { spawn, spawnSync } from "node:child_process";
import crypto from "node:crypto";
import fs from "node:fs";
import path from "node:path";
import { chromium } from "playwright-core";

if (process.platform !== "win32" || !process.env.CI) throw new Error("only on a Windows computer to throw away");
const setups = process.argv.slice(2).map((file) => path.resolve(file));
const pictures = path.resolve(process.env.PICTURES || "pictures");
fs.mkdirSync(pictures, { recursive: true });
const local = process.env.LOCALAPPDATA, folder = path.join(local, "Programs", "Galaxia cameras"), kept = path.join(local, "Galaxia cameras");
const program = path.join(kept, "program", "galaxia-camera.exe");
const desktop = path.join(process.env.USERPROFILE, "Desktop"), menu = path.join(process.env.APPDATA, "Microsoft", "Windows", "Start Menu", "Programs");
const setupPage = "http://localhost:8793", camerasPage = "http://localhost:8791";
const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

let checks = 0;
function check(what, holds, detail = "") {
  if (!holds) throw new Error("NOT SO: " + what + " " + (typeof detail === "string" ? detail : JSON.stringify(detail)));
  console.log("ok  " + what);
  checks++;
}
async function until(what, holds, seconds = 60) {
  let last;
  for (const end = Date.now() + seconds * 1000; Date.now() < end; await sleep(300)) {
    last = await Promise.resolve().then(holds).catch((error) => { last = String(error); return false; });
    if (last) { check(what, true); return last; }
  }
  throw new Error("NOT SO after " + seconds + " s: " + what);
}
const run = (file, ...args) => {
  const result = spawnSync(file, args, { encoding: "utf8", timeout: 180000 });
  return { ok: result.status === 0, text: (result.stdout || "") + (result.stderr || "") };
};
const powershell = (script) => run("powershell", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", script);
const answers = (address) => fetch(address, { signal: AbortSignal.timeout(3000) }).then((response) => response.ok, () => false);
// Twice, since fetch keeps its connection to a program that was replaced in the meantime.
const readState = async () => (await fetch(setupPage + "/state.json", { signal: AbortSignal.timeout(5000) })).json();
const state = () => readState().catch(readState);
const settings = () => JSON.parse(fs.readFileSync(path.join(kept, "settings.json"), "utf8"));
const startsWithWindows = () => powershell("(Get-ItemProperty 'HKCU:\\Software\\Microsoft\\Windows\\CurrentVersion\\Run').'Galaxia cameras'").text.trim();
const commandLines = () => powershell("Get-CimInstance Win32_Process -Filter \"Name='galaxia-camera.exe'\" | ForEach-Object { $_.CommandLine }").text;
const hash = (file) => crypto.createHash("sha256").update(fs.readFileSync(file)).digest("hex");

function look(name) {
  powershell("Add-Type -AssemblyName System.Windows.Forms, System.Drawing; $b = [Windows.Forms.SystemInformation]::VirtualScreen; " +
    "$i = New-Object Drawing.Bitmap $b.Width, $b.Height; [Drawing.Graphics]::FromImage($i).CopyFromScreen($b.Location, [Drawing.Point]::Empty, $b.Size); " +
    `$i.Save('${path.join(pictures, name + ".png")}')`);
}
let port = 9400;
async function open(setup) {
  const mine = ++port;
  run("reg", "add", "HKLM\\Software\\Policies\\Microsoft\\Edge\\WebView2\\AdditionalBrowserArguments", "/v", path.basename(setup),
    "/t", "REG_SZ", "/d", "--remote-debugging-port=" + mine, "/f");
  const child = spawn(setup, [], { stdio: "ignore" });
  let browser;
  await until("the setup window shows a page", async () => {
    browser = await chromium.connectOverCDP("http://127.0.0.1:" + mine, { timeout: 5000 });
    return browser.contexts()[0]?.pages().length > 0;
  });
  const page = browser.contexts()[0].pages()[0];
  await page.waitForFunction(() => document.getElementById("title").textContent !== "Galaxia cameras");
  const leave = async () => {
    const ended = new Promise((resolve) => child.on("exit", resolve));
    await page.click("#close").catch(() => {}); // The window goes away with the page in it.
    await Promise.race([ended, sleep(10000).then(() => { throw new Error("the setup window does not close"); })]);
    await browser.close().catch(() => {});
  };
  return { page, leave };
}
async function press(page, name) {
  await page.click("#install");
  await page.waitForFunction(() => !document.getElementById("done").classList.contains("hidden") ||
    !document.getElementById("problem").classList.contains("hidden"), null, { timeout: 180000 });
  look(name);
  const problem = await page.locator("#problem").textContent();
  check(name + ": the window says that it is done", !problem && await page.locator("#done").isVisible(), problem);
  const warning = await page.locator("#warning").textContent();
  check(name + ": and nothing to worry about", !warning, warning);
}
async function works(name, receives) {
  const now = await state();
  check(name + ": the camera program runs", now.galaxia_camera && now.receive === receives, now);
  check(name + ": it starts with Windows", startsWithWindows() === `"${program}" start -hidden`, startsWithWindows());
  check(name + ": the guides and the Raspberry Pi's files are there", ["check.bat", "pi/install.sh", "README.md", "positions/measure.py"]
    .every((file) => fs.existsSync(path.join(folder, file))) && fs.existsSync(path.join(kept, "program", "pi", "install.sh")));
  check(name + ": what runs is what was unpacked", hash(program) === hash(path.join(folder, "galaxia-camera.exe")));
  check(name + ": the shortcuts", fs.existsSync(path.join(menu, "Galaxia Camera Setup.lnk")) &&
    fs.existsSync(path.join(desktop, "Galaxia Cameras.url")) === receives && fs.existsSync(path.join(desktop, "Galaxia Camera Setup.lnk")) === !receives);
  if (receives) await until(name + ": the cameras page answers", () => answers(camerasPage), 40);
  else await until(name + ": there is no cameras page", async () => !(await answers(camerasPage)), 30);
}
async function quit() {
  await fetch(setupPage + "/do", { method: "POST", headers: { "Content-Type": "application/json" }, body: '{"quit": true}' });
  await until("it has ended", async () => !(await answers(setupPage)) && !commandLines().trim(), 40);
}

try {
  console.log(powershell("Set-DisplayResolution -Width 1920 -Height 1080 -Force").text.trim()); // To see whole windows.
  console.log(run("netsh", "interface", "ipv4", "add", "address", "Loopback Pseudo-Interface 1", "10.0.100.20", "255.255.255.0").text.trim());

  // ---- the driver station computer, with nothing on it but an older program that still has its window open
  let { page, leave } = await open(setups[0]);
  check("it knows the driver station computer by its address", await page.locator("input[value=ds]").isChecked());
  check("and shows the field for the FMS token there", await page.locator("#token").isVisible());
  look("driver-station-1");
  await page.click("input[value=field]");
  check("it doubts another choice", await page.locator("#mismatch").isVisible());
  await page.click("input[value=ds]");
  await leave();
  check("nothing is installed by closing it", !fs.existsSync(folder) && !fs.existsSync(kept));

  const older = path.join(process.env.USERPROFILE, "Documents", "galaxia-cameras");
  ({ page, leave } = await open(setups[0]));
  await press(page, "driver-station-2-done");
  await works("driver station", true);
  check("driver station: the firewall lets the cameras in", !(await state()).health.firewall_closed &&
    run("netsh", "advfirewall", "firewall", "show", "rule", "name=Galaxia cameras").ok);
  await leave();
  const { id, key } = settings();

  // ---- the older program, started by hand, has the ports
  await quit();
  fs.mkdirSync(older, { recursive: true });
  for (const file of ["galaxia-camera.exe", "ffmpeg.exe"]) fs.copyFileSync(path.join(folder, file), path.join(older, file));
  const old = spawn(path.join(older, "galaxia-camera.exe"), ["receive", "-folder", path.join(older, "pictures"), "-fms", ""], { stdio: "ignore" });
  await until("an older program receives", () => answers(camerasPage));
  const next = setups[1] || setups[0];
  ({ page, leave } = await open(next));
  await until("it asks to close the older program", async () => (await page.locator("#open").textContent()).includes(older) &&
    await page.locator("#install").isDisabled(), 10);
  look("older-open");
  old.kill();
  await until("and goes on when that is closed", async () => await page.locator("#install").isEnabled(), 10);

  // ---- the next version over the one before, with a token for the FMS
  const own = path.join(folder, "positions", "positions.json");
  fs.writeFileSync(own, "measured");
  check("it says that it is an update", (await page.locator("#install").textContent()) === "Update");
  await page.fill("#token", "token-from-the-fms");
  await press(page, "update-done");
  await works("update", true);
  const now = settings();
  check("update: the computer keeps its key", now.id === id && now.key === key);
  check("update: the receiver has the token", JSON.stringify(now.receive_options) === '["-fms-token","token-from-the-fms"]', now.receive_options);
  await until("update: and was started with it", () => commandLines().includes("-fms-token token-from-the-fms"));
  check("update: measured places stay", fs.readFileSync(own, "utf8") === "measured");
  await leave();

  // ---- again without a token, without a window, while it runs
  const again = run(next, "-quiet", "-computer", "ds");
  check("again: installs without a window", again.ok, again.text);
  await works("again", true);
  check("again: the token stays", settings().receive_options?.[1] === "token-from-the-fms");

  // ---- it was the wrong computer
  const other = run(next, "-quiet", "-computer", "field");
  check("changed to the field computer", other.ok, other.text);
  await works("changed", false);
  await quit();

  // ---- the field computer, new
  run("reg", "delete", "HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Run", "/v", "Galaxia cameras", "/f");
  for (const one of [folder, kept]) fs.rmSync(one, { recursive: true, force: true, maxRetries: 10, retryDelay: 500 });
  for (const one of fs.readdirSync(desktop)) if (one.startsWith("Galaxia Camera")) fs.rmSync(path.join(desktop, one));
  run("netsh", "interface", "ipv4", "delete", "address", "Loopback Pseudo-Interface 1", "10.0.100.20");
  run("netsh", "interface", "ipv4", "add", "address", "Loopback Pseudo-Interface 1", "10.0.100.5", "255.255.255.0");
  await sleep(3000); // Windows takes a moment to use an address.
  ({ page, leave } = await open(next));
  check("it knows the field computer by its address", await page.locator("input[value=field]").isChecked());
  check("which needs no token", !(await page.locator("#token").isVisible()));
  await press(page, "field-computer-done");
  await works("field computer", false);
  const field = settings();
  check("field computer: it uses every camera, as start-camera.bat does", field.set_up && field.name === "field-pc", field.name);
  check("field computer: it shows the code to compare", (await page.locator("#code").textContent()) === (await state()).code);
  await leave();
  console.log(`All is well: ${checks} checks.`);
} catch (error) {
  look("failed");
  console.error(commandLines());
  try { console.error(fs.readFileSync(path.join(kept, "log.txt"), "utf8").slice(-4000)); } catch { /* There is none. */ }
  throw error;
}
process.exit(0);

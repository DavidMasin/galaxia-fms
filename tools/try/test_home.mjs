// Goes through "At home" of what-to-try-first.md with the programs of the package, and takes pictures.
//   node tools/try/test_home.mjs <unpacked at-home folder>
// On Windows it starts start-simulation.bat as a double-click does. Elsewhere the programs have to run already.
import { spawn, spawnSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { chromium } from "playwright-core";

const windows = process.platform === "win32";
const folder = path.resolve(process.argv[2] || ".");
const pictures = path.resolve(process.env.PICTURES || "pictures");
fs.mkdirSync(pictures, { recursive: true });
const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
let checks = 0, picture = 0;
function check(what, holds, detail = "") {
  if (!holds) throw new Error("NOT SO: " + what + " " + detail);
  console.log("ok  " + what);
  checks++;
}
async function until(what, holds, seconds = 30) {
  let last;
  for (const end = Date.now() + seconds * 1000; Date.now() < end; await sleep(300)) {
    last = await Promise.resolve().then(holds).catch((error) => { last = error; return false; });
    if (last) return check(what, true);
  }
  throw new Error(`NOT SO after ${seconds} s: ${what}`);
}
const answers = (address) => fetch(address, { signal: AbortSignal.timeout(3000) }).then((response) => response.ok, () => false);
const powershell = (script) => (spawnSync("powershell", ["-NoProfile", "-NonInteractive", "-Command", script], { encoding: "utf8", timeout: 60000 }).stdout || "").trim();
const windowsNow = () => powershell("Get-Process | Where-Object MainWindowTitle | ForEach-Object { $_.ProcessName + ': ' + $_.MainWindowTitle }");
function desktop(name) {
  if (!windows) return;
  powershell("Add-Type -AssemblyName System.Windows.Forms, System.Drawing; $b = [Windows.Forms.SystemInformation]::VirtualScreen; " +
    "$i = New-Object Drawing.Bitmap $b.Width, $b.Height; [Drawing.Graphics]::FromImage($i).CopyFromScreen($b.Location, [Drawing.Point]::Empty, $b.Size); " +
    `$i.Save('${path.join(pictures, name + ".png")}')`);
}

const programs = { "galaxia-fms": 8080, "galaxia-field": 8770, "galaxia-ds": 8780, "galaxia-camera": 8791, "galaxia-stream": 8792 };
if (windows) {
  powershell("Set-DisplayResolution -Width 1920 -Height 1080 -Force");
  for (const name of [...Object.keys(programs), "galaxia-device-setup"]) check(name + ".exe is in the folder", fs.existsSync(path.join(folder, name + ".exe")));
  spawn("cmd", ["/c", "start-simulation.bat"], { cwd: folder, detached: true, stdio: "ignore" }).unref();
}
try {
  for (const [name, port] of Object.entries(programs)) await until(name + " answers", () => answers(`http://localhost:${port}/`), 90);
  if (windows) spawn(path.join(folder, "galaxia-device-setup.exe"), [], { cwd: folder, detached: true, stdio: "ignore" }).unref();
  await until("galaxia-device-setup answers", () => answers("http://localhost:8795/"), 60);
  await sleep(5000);
  if (windows) {
    const open = windowsNow();
    console.log(open);
    for (const title of ["Galaxia FMS", "Galaxia Field", "Galaxia Driver Station"]) check(title + " has a window", open.includes(title));
    desktop("desktop");
  }

  const browser = await chromium.launch(windows ? { channel: "msedge" } : { executablePath: process.env.CHROMIUM });
  const page = await browser.newPage({ viewport: { width: 1500, height: 1000 } });
  page.setDefaultTimeout(15000);
  const errors = [];
  page.on("pageerror", (error) => errors.push(page.url() + " " + error.message));
  const look = (name) => page.screenshot({ path: path.join(pictures, String(++picture).padStart(2, "0") + "-" + name + ".png") });
  const press = (name) => page.getByRole("button", { name }).first().click();
  const says = (text, seconds) => until(`the page says "${text}"`, () => page.getByText(text).first().isVisible(), seconds);

  console.log("---- 1. a match with few presses");
  await page.goto("http://localhost:8080/match_play");
  const team = page.locator("#statusR1 input");
  await team.fill("5987");
  await team.press("Enter");
  await press("Add it and set teams");
  await press("Bypass empty stations");
  await says(/5987 .*driver station not connected/i);
  await look("match-waits-for-5987");
  await page.locator("#statusR1 .bypass-status").click();
  await press("Start match");
  await until("the match can be aborted", () => page.locator("#abortMatch").isEnabled(), 20);
  await sleep(9000); // A voice counts down before the clock runs.
  await look("match-runs");
  await press("Abort match");
  await press("Commit, same teams again");
  await until("5987 is on the field again", async () => await team.inputValue() === "5987" && await page.getByText(/5987 .*driver station not connected/i).first().isVisible());
  await look("same-teams-again");

  console.log("---- 2. the driver station is let in once");
  await page.goto("http://localhost:8780/");
  await says("let this computer in once");
  await look("driver-station-asks");
  const code = /[0-9A-Z]{4}-[0-9A-Z]{4}/.exec(await page.locator("body").innerText())[0];
  await page.goto("http://localhost:8770/");
  await page.getByText("Welcome to Galaxia Field").waitFor();
  await page.locator("#modal").getByRole("button", { name: "Close" }).click();
  await look("field-what-is-wrong");
  await page.getByRole("button", { name: "Access" }).click();
  await until("the same code is on the field app", () => page.getByText(code).first().isVisible());
  await look("field-access");
  await press("Let it in");
  await sleep(1500);
  await page.goto("http://localhost:8780/");
  await until("the driver station is let in", async () => !/let this computer in once/.test(await page.locator("body").innerText()) && await page.getByRole("button", { name: "Hold to switch to FMS mode" }).first().isVisible());
  await page.getByRole("button", { name: "Hold to switch to FMS mode", exact: true }).hover();
  await page.mouse.down();
  await sleep(3500);
  await page.mouse.up();
  await until("the simulated field changes to FMS mode", async () => {
    const text = await page.locator("body").innerText();
    return !/Switching to|Unknown mode/.test(text) && /Hold to switch to Normal mode/.test(text);
  }, 120);
  await look("driver-station-fms-mode");

  console.log("---- 3. who can reach what");
  await page.goto("http://localhost:8080/setup/access");
  const computer = page.locator("button", { hasText: "10.0.100.30" }).first();
  await computer.click();
  await press("Keep out");
  await sleep(1500);
  await look("keep-out");
  await page.reload();
  await until("the computer is kept out", async () => /Blocked|Kept out|: No/i.test(await computer.innerText()));
  await look("who-can-reach-what");

  console.log("---- 4. the rest opens");
  for (const [name, address, text] of [["handbook", "http://localhost:8080/handbook", "handbook"], ["cameras", "http://localhost:8080/cameras", "Cameras"],
    ["camera-program", "http://localhost:8791/", ""], ["stream", "http://localhost:8792/", "Go live"], ["device-setup", "http://localhost:8795/", "What do you want to build?"],
    ["accounts", "http://localhost:8080/setup/users", "account"], ["backup", "http://localhost:8080/setup/backup", "Back up"]]) {
    const response = await page.goto(address);
    await sleep(2500);
    await look(name);
    check(name + " opens", response.ok() && new RegExp(text, "i").test(await page.locator("body").innerText()));
  }
  await browser.close();
  check("no page had an error", errors.length === 0, errors.join("\n"));
  if (windows) {
    console.log(windowsNow());
    desktop("desktop-after");
  }
  console.log(`All ${checks} checks hold.`);
  process.exit(0);
} catch (error) {
  console.error(error);
  desktop("problem");
  if (windows) console.error(windowsNow());
  for (const file of fs.existsSync(folder) ? fs.readdirSync(folder).filter((name) => name.endsWith(".log")) : []) {
    console.error("---- " + file + "\n" + fs.readFileSync(path.join(folder, file), "utf8").split("\n").slice(-30).join("\n"));
  }
  process.exit(1);
}

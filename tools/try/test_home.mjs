// Goes through what-to-try-first.md with the programs of the package, and takes pictures.
//   node tools/try/test_home.mjs <unpacked folder>
// It starts start-trying as a double-click does, and closes it at the end.
import { spawn, spawnSync } from "node:child_process";
import fs from "node:fs";
import { createRequire } from "node:module";
import path from "node:path";
const require = createRequire(import.meta.url);
let playwright;
try { playwright = require("playwright-core"); } catch { playwright = require("playwright"); }

const windows = process.platform === "win32";
const folder = path.resolve(process.argv[2] || ".");
const pictures = path.resolve(process.env.PICTURES || "pictures");
fs.mkdirSync(pictures, { recursive: true });
const fms = "http://localhost:8080", field = "http://localhost:8770";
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
    last = await Promise.resolve().then(holds).catch((error) => { console.log("    " + String(error).split("\n")[0]); return false; });
    if (last) return check(what, true);
  }
  throw new Error(`NOT SO after ${seconds} s: ${what}`);
}
const answers = (address) => fetch(address, { signal: AbortSignal.timeout(3000) }).then((response) => response.ok, () => false);
const api = async (path) => (await fetch(fms + "/api/v1/" + path)).json();
const powershell = (script) => (spawnSync("powershell", ["-NoProfile", "-NonInteractive", "-Command", script], { encoding: "utf8", timeout: 60000 }).stdout || "").trim();
const windowsNow = () => powershell("Get-Process | Where-Object MainWindowTitle | ForEach-Object { $_.ProcessName + ': ' + $_.MainWindowTitle }");
function desktop(name) {
  if (!windows) return;
  powershell("Add-Type -AssemblyName System.Windows.Forms, System.Drawing; $b = [Windows.Forms.SystemInformation]::VirtualScreen; " +
    "$i = New-Object Drawing.Bitmap $b.Width, $b.Height; [Drawing.Graphics]::FromImage($i).CopyFromScreen($b.Location, [Drawing.Point]::Empty, $b.Size); " +
    `$i.Save('${path.join(pictures, name + ".png")}')`);
}

const films = "http://localhost:8791";
const recordings = async () => (await (await fetch(films + "/recordings.json")).json());
let starter;
try {
  if (windows) {
    powershell("Set-DisplayResolution -Width 1920 -Height 1080 -Force");
    // In a console of its own, as a double-click gives it.
    starter = Number(powershell(`(Start-Process -FilePath '${path.join(folder, "start-trying.exe")}' -PassThru).Id`));
  } else {
    starter = spawn(path.join(folder, "start-trying"), ["-no-window"], { stdio: ["pipe", "inherit", "inherit"] }).pid;
  }
  await until("Galaxia FMS answers", () => answers(fms), 90);
  await until("Galaxia Field answers", () => answers(field), 60);
  await until("the pretend robot is read", async () => (await api("robot")).connected, 30);
  await until("three cameras are live", async () => (await (await fetch(films + "/cameras.json")).json()).cameras.filter(({ live }) => live).length === 3, 60);
  await until("every enable is filmed without a choice", async () => { const { choices, enables_problem } = await recordings(); return choices.enables && !enables_problem; });
  await until("two enables are there with three films and the robot's values", async () =>
    (await recordings()).recordings.filter(({ going_on, cameras, robot_data }) => !going_on && robot_data && cameras.filter(({ file }) => file).length === 3).length >= 2, 200);
  desktop("desktop");

  // The Chromium on Linux plays no H.264, so there the films' pictures stay black.
  const browser = await playwright.chromium.launch(windows ? { channel: "msedge" } : {});
  const page = await browser.newPage({ viewport: { width: 1500, height: 950 } });
  page.setDefaultTimeout(20000);
  const errors = [];
  page.on("pageerror", (error) => errors.push(page.url() + " " + error.message));
  const look = async (name) => { await sleep(1500); await page.screenshot({ path: path.join(pictures, String(++picture).padStart(2, "0") + "-" + name + ".png") }); };
  const bar = (name) => page.locator("viewer-bar").getByRole("link", { name, exact: true }).click();
  const plays = async (what) => {
    if (!windows) return;
    await until(what, () => page.evaluate(() => { const all = [...document.querySelectorAll("video")]; return all.length >= 3 && all.every((one) => one.videoWidth && one.currentTime > 0); }));
  };

  console.log("---- 1. The recordings, and all cameras of one");
  await page.goto(films + "/recordings/library");
  await until("the list has them", async () => (await page.locator("main, #main").first().innerText()).includes("enabled"));
  await look("recordings");
  await bar("All cameras");
  await page.locator("#wall .tile").nth(2).waitFor();
  await page.keyboard.press("k");
  await plays("three films play at once");
  await look("all-cameras");
  await page.keyboard.press("k");
  const id = () => new URL(page.url()).searchParams.get("id");
  console.log("---- 2. Films above the robot's values, and through the evening");
  await bar("Graphs");
  await page.locator("#plot").waitFor();
  await until("the robot's values are below", () => page.locator("#rows .row").count());
  await look("graphs");
  const first = id() || await page.locator("#which").inputValue();
  await page.keyboard.press("p");
  await until("P goes to the one before", async () => (id() || await page.locator("#which").inputValue()) !== first);
  console.log("---- 3. Save a clip to share");
  await page.locator("#share").click();
  await page.getByRole("button", { name: "Save clip", exact: true }).last().waitFor();
  await look("save-a-clip");
  await page.keyboard.press("Escape");
  console.log("---- 4. A log file of the robot opens beside the films");
  const logs = path.join(folder, "data", "robot-logs"), log = fs.readdirSync(logs).find((name) => name.endsWith(".wpilog"));
  check("the pretend robot wrote a log", log);
  await page.goto(films + "/recordings/open");
  await page.locator("#input").setInputFiles(path.join(logs, log));
  await until("its enables are filmed", async () => /Enabled \d+ times.*filmed/.test(await page.locator("#count").innerText()));
  await look("log-file");
  console.log("---- 5. Compare, blur, the recording light, live and DogLog");
  for (const [name, address, text] of [["compare", "/recordings/compare", "Compare"], ["blur", "/blur", "Blur"], ["cameras", "/", "camera"],
    ["live", "/recordings/grid?live=1", ""], ["doglog", "/doglog", "DogLog"]]) {
    await page.goto(films + address);
    await until(`the page ${name} is there`, async () => (await page.locator("body").innerText()).includes(text));
    await look(name);
  }
  const doglog = await (await fetch(films + "/doglog.json")).json();
  check("nothing is sent anywhere", doglog.can && !doglog.settings.on && !doglog.settings.storage?.kind);
  check("no page had an error", errors.length === 0, errors.join("\n"));
  await browser.close();

  console.log("---- the end");
  if (windows) powershell("Get-Process | Where-Object MainWindowTitle -like '*start-trying.exe*' | ForEach-Object { [void]$_.CloseMainWindow() }");
  else process.kill(starter, "SIGTERM");
  await until("closing it closes everything", async () => !(await answers(fms)) && !(await answers(field)) && !(await answers(films)));
  console.log(`${checks} checks hold.`);
  process.exit(0);
} catch (error) {
  console.error(error);
  for (const name of fs.existsSync(path.join(folder, "data")) ? fs.readdirSync(path.join(folder, "data")).filter((one) => one.endsWith(".out.log")) : []) {
    console.error("==== " + name + "\n" + fs.readFileSync(path.join(folder, "data", name), "utf8").split("\n").slice(-25).join("\n"));
  }
  if (starter) { if (windows) spawnSync("taskkill", ["/T", "/F", "/PID", starter]); else try { process.kill(starter, "SIGTERM"); } catch { } }
  process.exit(1);
}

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
  await sleep(4000);
  if (windows) {
    const open = windowsNow();
    console.log(open);
    for (const title of ["Galaxia FMS", "Galaxia Field"]) check(title + " has a window", open.includes(title));
    desktop("desktop");
  }

  const browser = await playwright.chromium.launch(windows ? { channel: "msedge" } : {});
  const page = await browser.newPage({ viewport: { width: 1500, height: 1000 } });
  page.setDefaultTimeout(15000);
  const errors = [];
  page.on("pageerror", (error) => errors.push(page.url() + " " + error.message));
  const look = (name) => page.screenshot({ path: path.join(pictures, String(++picture).padStart(2, "0") + "-" + name + ".png"), fullPage: true });
  const press = (name, exact = false) => page.getByRole("button", { name, exact }).first().click();
  const says = (text, seconds) => until(`the page says "${text}"`, () => page.getByText(text).first().isVisible(), seconds);

  console.log("---- 1. a laptop joins");
  await page.goto(field);
  await page.getByText("Welcome to Galaxia Field").waitFor();
  await page.locator("#modal").getByRole("button", { name: "Close" }).click();
  await says("Simulated laptop asks to work on the robot");
  await look("laptop-asks");
  await press("Let it in", true);
  await until("nobody waits any more", async () => (await api("computers")).waiting.length === 0);
  await page.getByRole("button", { name: "Access" }).click();
  await until("the laptop reaches the robot", async () => /reaches the robot/i.test(await page.locator("#joining-list").innerText()), 40);
  await look("laptop-let-in");
  await page.goto(fms + "/setup/access");
  await says("Simulated laptop");
  await look("who-can-reach-what");

  console.log("---- 2. the Robot page");
  await page.goto(fms + "/robot");
  await says(/Enabled: driving/, 45);
  await sleep(6000);
  await look("robot");
  await until("two recordings are there", async () => (await api("robot/recordings")).recordings.filter((one) => !one.goingOn).length >= 2, 80);
  await page.reload();
  const boxes = page.locator("#recordings input[type=checkbox]");
  await until("they are listed", async () => await boxes.count() >= 2);
  await boxes.nth(0).check();
  await boxes.nth(1).check();
  await press("Compare two");
  await says("Values over time");
  await sleep(2500);
  await look("compare-two");

  console.log("---- 3. the Programming page");
  await page.goto(fms + "/programming");
  await says("Beam in the goal");
  await says("Line to goal");
  const strip = page.locator(".bench-item", { hasText: "/Galaxia/Ask/goal/strip" });
  await strip.locator("[aria-label=blue]").click();
  await until("the light strip is blue", async () => (await strip.locator(".value").innerText()) === "blue");
  await until("the stopwatch has runs", async () => (await api("bench")).stopwatches[0].count >= 2);
  await look("programming");

  console.log("---- 4. a practice run");
  await page.goto(fms + "/practice");
  await page.locator("#practiceTeam").fill("5987");
  await page.locator("#practiceTeam").press("Tab");
  await sleep(700);
  await page.locator("#practicePart").focus();
  await page.locator("#practicePart").selectOption({ label: await page.locator("#practicePart option", { hasText: "Autonomous only" }).innerText() });
  await sleep(700);
  await page.locator("#practiceDriver").fill("Noa");
  await page.locator("#practiceDriver").press("Tab");
  await until("the clock can be started", async () => {
    const go = page.locator("#practiceGo");
    return await go.isEnabled() && /Start the clock/.test(await go.innerText());
  });
  await look("practice-ready");
  check("autonomous only is set", (await api("practice")).part === "auto");
  await page.locator("#practiceGo").click();
  await until("the run is on", async () => (await api("practice")).state === "running", 20);
  await sleep(3000);
  await press("Mark this moment");
  await look("practice-runs");
  await until("the run ended by itself", async () => (await api("practice")).state === "over", 40);
  await until("it is in the list", async () => /Noa/.test(await page.locator("#practiceRuns").innerText()));
  await look("practice-over");

  console.log("---- 5. the first page in each use");
  for (const [use, name, text] of [["practice", "Driver practice", "What to practise"], ["event", "Event", "Next matches"], ["programming", "Programming", "Live values and recordings"]]) {
    await page.goto(fms);
    if ((await api("field-use")).use !== use) await page.locator("label[for=use-" + use + "]").click();
    await until("the field is used for " + name, async () => (await api("field-use")).use === use);
    await says(text);
    await sleep(1000);
    await look("first-page-" + use);
  }
  await page.goto(fms + "/handbook");
  await says("Practise driving");
  await browser.close();
  check("no page had an error", errors.length === 0, errors.join("\n"));

  console.log("---- stop");
  if (windows) powershell("Get-Process | Where-Object MainWindowTitle -like '*start-trying.exe*' | ForEach-Object { [void]$_.CloseMainWindow() }");
  else process.kill(starter, "SIGTERM");
  await until("everything is closed", async () => !(await answers(fms)) && !(await answers(field)) && !(await answers("http://localhost:5810")), 20);
  console.log(`All ${checks} checks hold.`);
  process.exit(0);
} catch (error) {
  console.error(error);
  desktop("problem");
  if (windows) console.error(windowsNow());
  const data = path.join(folder, "data");
  for (const file of fs.existsSync(data) ? fs.readdirSync(data).filter((name) => name.endsWith(".log")) : []) {
    console.error("---- " + file + "\n" + fs.readFileSync(path.join(data, file), "utf8").split("\n").slice(-30).join("\n"));
  }
  if (!windows && starter) process.kill(starter, "SIGTERM");
  process.exit(1);
}

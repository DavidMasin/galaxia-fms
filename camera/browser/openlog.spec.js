// Opening a robot's log file, with the real camera program: a folder with films of an evening, and a log as WPILib writes it.

const { expect, test } = require("@playwright/test");
const { execFileSync, spawn } = require("node:child_process");
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");

const PORT = 18799;
const evening = Date.UTC(2027, 0, 5, 17, 0, 0);
const enables = [[100, 12], [200, 31], [300, 7]];  // Seconds into the evening, and how long.
let folder, program;

// A log in WPILib's format. The robot was started 50 seconds into the evening, and its clock is 40 seconds ahead.
class Log {
  constructor() { this.parts = [Buffer.from("WPILOG\0\x01\0\0\0\0", "latin1")]; this.ids = new Map(); }

  record(id, at, payload) {
    const head = Buffer.alloc(17);
    head[0] = 0x7f;
    head.writeUInt32LE(id, 1);
    head.writeUInt32LE(payload.length, 5);
    head.writeBigUInt64LE(BigInt(Math.round(at * 1e6)), 9);
    this.parts.push(head, payload);
  }

  set(name, kind, at, value) {
    if (!this.ids.has(name)) {
      this.ids.set(name, this.ids.size + 1);
      const text = one => Buffer.concat([Buffer.from(new Uint32Array([Buffer.byteLength(one)]).buffer), Buffer.from(one)]);
      this.record(0, at, Buffer.concat([Buffer.from([0, this.ids.get(name), 0, 0, 0]), text(name), text(kind), text("")]));
    }
    const payload = Buffer.alloc(kind === "boolean" ? 1 : 8);
    if (kind === "boolean") payload[0] = value; else if (kind === "double") payload.writeDoubleLE(value); else payload.writeBigInt64LE(BigInt(value));
    this.record(this.ids.get(name), at, payload);
  }

  get file() { return Buffer.concat(this.parts); }
}

function robotLog() {
  const log = new Log();
  for (let at = 5; at < 300; at += 5) log.set("systemTime", "int64", at, (evening + (at + 50 + 40) * 1000) * 1000);
  for (const [i, [start, length]] of enables.entries()) {
    const at = start - 50;
    log.set("NT:/FMSInfo/FMSControlWord", "int64", at, 0b100011);
    log.set("NT:/FMSInfo/FMSControlWord", "int64", at + length / 2, 0b100001);
    log.set("NT:/FMSInfo/FMSControlWord", "int64", at + length, 0b100000);
    log.set("NT:/Telemetry/Arm/Angle", "double", at + 2, 10 * (i + 1));
    log.set("NT:/Telemetry/<b>odd</b>", "double", at + 2, i);
    log.set("SystemStats/BatteryVoltage", "double", at, 12.5 - i);
    log.set("NT:/Telemetry/Arm/AtGoal", "boolean", at + 3, true);
  }
  return log.file;
}

test.use({ baseURL: `http://localhost:${PORT}` });
test.beforeAll(async () => {
  folder = fs.mkdtempSync(path.join(os.tmpdir(), "galaxia-open-log-"));
  const binary = path.join(folder, "galaxia-camera");
  execFileSync("go", ["build", "-o", binary, "./cmd/galaxia-camera"], { cwd: path.join(__dirname, "../.."), stdio: "inherit" });
  const film = path.join(folder, "film.mp4");
  // Not H.264, which a Chromium without Google's parts does not play.
  execFileSync("ffmpeg", ["-loglevel", "error", "-f", "lavfi", "-i", "testsrc2=size=320x180:rate=10:duration=40", "-c:v", "libvpx-vp9", "-deadline", "realtime", "-cpu-used", "8", film]);
  for (const [i, [start, length]] of enables.entries()) {
    const id = `2027-01-05 17-0${i} Robot enabled`, place = path.join(folder, "recordings", id);
    fs.mkdirSync(place, { recursive: true });
    const seconds = length + 8;
    fs.writeFileSync(path.join(place, "recording.json"), JSON.stringify({
      id, kind: "enable", match: "Robot enabled", started: new Date(evening + (start - 3) * 1000).toISOString(), seconds, going_on: false, alliances: [],
      cameras: ["tent", "gate"].map(name => ({ name, file: `/recordings/${encodeURIComponent(id)}/${name}.mp4`, bytes: 1, starts_at: 0, seconds })),
      marks: [{ at: 3.2, kind: "phase", text: "Autonomous" }, { at: 3.2 + length / 2, kind: "phase", text: "Driving" }, { at: 3.2 + length, kind: "phase", text: "Disabled" }],
      robot_log: false, robot_data: false, kept: false, asked: true,
    }));
    for (const name of ["tent", "gate"]) fs.copyFileSync(film, path.join(place, `${name}.mp4`));
  }
  program = spawn(binary, ["receive", "-port", String(PORT), "-address", "127.0.0.1", "-fms", "", "-phone-port", "0", "-folder", path.join(folder, "pictures"),
    "-recordings", path.join(folder, "recordings"), "-keep-gb", "0"], { stdio: "ignore" });
  await expect(async () => { await fetch(`http://localhost:${PORT}/recordings.json`); }).toPass();
});
test.afterAll(() => {
  program?.kill();
  if (folder) fs.rmSync(folder, { recursive: true, force: true, maxRetries: 5 });
});
// The graphs' page is tried here; grid.spec.js has a log beside the grid.
test.beforeEach(({ page }) => page.addInitScript(() => localStorage.setItem("cameras.openlog.grid", "false")));
test.beforeEach(({ page }) => { page.on("pageerror", problem => { throw problem; }); });

const choose = (page, name, buffer) => page.locator("#input").setInputFiles({ name, mimeType: "", buffer });
const viewer = page => page.frameLocator("#frame");
const row = (page, name) => viewer(page).locator("#rows .row").filter({ has: page.locator(`[title="${name}"]`) });

test("a log opens beside its films, and goes from one enable to the next", async ({ page }) => {
  await page.goto("/recordings/open");
  await choose(page, "WPILIB_20270105_170050.wpilog", robotLog());
  await expect(page.locator("#count")).toHaveText("Enabled 3 times, filmed");
  await expect(page.locator("#enables button.sure")).toHaveCount(3);
  await expect(page.locator("#enables button").first()).toContainText("Autonomous, Driving · 12.0 s");
  await expect(page.locator("#how")).toContainText("This is the film: the time and how long the robot was enabled agree.");
  await expect(viewer(page).locator("figure")).toHaveCount(2);
  await expect(viewer(page).locator("viewer-bar, galaxia-bar").first()).toBeHidden();
  // The film goes to a second before the enable, which is 3.2 s into it. The arm moves 2 s after it.
  await expect(viewer(page).locator("#time")).toHaveText("0:02.2 of 0:20");
  await expect(row(page, "SystemStats/BatteryVoltage")).toContainText("–");
  for (let i = 0; i < 4; i++) await viewer(page).locator("#plot").press("ArrowRight");
  await expect(row(page, "SystemStats/BatteryVoltage")).toContainText("12.50");
  await expect(row(page, "/Telemetry/Arm/Angle")).toContainText("10");
  await page.screenshot({ path: test.info().outputPath("open.png") });
  await page.keyboard.press("n");
  await expect(page.locator("#enables [aria-pressed=true]")).toContainText("31.0 s");
  await expect(viewer(page).locator("#time")).toHaveText("0:02.2 of 0:39");
  await viewer(page).locator("#plot").press("n");  // From inside the frame as well.
  await expect(page.locator("#enables [aria-pressed=true]")).toContainText("7.0 s");
  await expect(page.locator("#after")).toBeDisabled();
});

test("the space bar and Enter press nothing, also after a click", async ({ page }) => {
  await page.goto("/recordings/open");
  await choose(page, "a.wpilog", robotLog());
  const play = viewer(page).locator("#play");
  await play.click();
  await expect(play).toHaveText("Pause");
  await play.press(" ");
  await play.press("Enter");
  await expect(play).toHaveText("Pause");
  await play.press("k");
  await expect(play).toHaveText("Play");
  await page.locator("#after").click();
  await expect(page.locator("#enables [aria-pressed=true]")).toContainText("31.0 s");
  await page.locator("#after").press(" ");
  await page.locator("#after").press("Enter");
  await expect(page.locator("#enables [aria-pressed=true]")).toContainText("31.0 s");
});

test("a log with times that cannot be opens, and is called damaged", async ({ page }) => {
  await page.goto("/recordings/open");
  const log = new Log();
  log.set("DS:enabled", "boolean", 20, 1);
  log.set("DS:enabled", "boolean", 5, 0);
  log.set("DS:enabled", "boolean", 2 ** 42, 1);
  log.set("DS:enabled", "boolean", 1, 0);
  await choose(page, "backwards.wpilog", log.file);
  await expect(page.locator("#name")).toHaveText("backwards.wpilog");
  await expect(page.locator("body")).toContainText("damaged: a part of it is missing");
  await expect(viewer(page).locator("#time")).toBeVisible();
});

test("the log is slid against the film, and stays so", async ({ page }) => {
  await page.goto("/recordings/open");
  await choose(page, "a.wpilog", robotLog());
  await expect(viewer(page).locator("#time")).toHaveText("0:02.2 of 0:20");
  const angle = row(page, "/Telemetry/Arm/Angle").locator("b");
  for (let i = 0; i < 3; i++) await viewer(page).locator("#plot").press("ArrowRight");
  await expect(angle).toHaveText("10");  // At 5.2 s.
  await page.locator("#shift").fill("2");
  await expect(page.locator("#by")).toHaveText("+2.00 s");
  await expect(angle).toHaveText("–");
  await page.locator("#later").click();
  await expect(page.locator("#by")).toHaveText("+2.05 s");
  await page.locator("#after").click();
  await expect(page.locator("#by")).toHaveText("0.00 s");
  await page.locator("#before").click();
  await expect(page.locator("#by")).toHaveText("+2.05 s");
  await expect(viewer(page).locator("#time")).toHaveText("0:04.2 of 0:20");  // Again a second before.
  await page.locator("#back").click();
  await expect(page.locator("#by")).toHaveText("0.00 s");
});

test("any value is added, a film is chosen by hand, and there is a view without films", async ({ page }) => {
  await page.goto("/recordings/open");
  await choose(page, "a.wpilog", robotLog());
  await viewer(page).locator("#add").fill("/Telemetry/<b>odd</b>");
  await viewer(page).locator("#add").press("Tab");
  await expect(row(page, "/Telemetry/<b>odd</b>")).toContainText("Telemetry/<b>odd</b>");
  await page.locator("#film").selectOption("2027-01-05 17-02 Robot enabled");
  await expect(page.locator("#how")).toContainText("You chose this film.");
  await expect(viewer(page).locator("#time")).toContainText("of 0:15");
  await page.locator("#film").selectOption("none");
  await expect(viewer(page).locator("#films")).toHaveText("No camera filmed this. The data is below.");
  await expect(page.locator("#slide")).toBeHidden();
  await expect(row(page, "/Telemetry/<b>odd</b>")).toBeVisible();
});

test("a file is dropped, also on the film", async ({ page }) => {
  await page.goto("/recordings/open");
  const drop = (where, data, name) => where.evaluateHandle((node, [data, name]) => {
    const transfer = new DataTransfer();
    transfer.items.add(new File([Uint8Array.from(atob(data), letter => letter.charCodeAt(0))], name));
    node.dispatchEvent(new DragEvent("drop", { dataTransfer: transfer, bubbles: true, cancelable: true }));
  }, [data.toString("base64"), name]);
  await drop(page.locator("#start"), robotLog(), "first.wpilog");
  await expect(page.locator("#name")).toHaveText("first.wpilog");
  await expect(viewer(page).locator("#time")).toBeVisible();
  await expect(viewer(page).locator("figure")).toHaveCount(2);
  await drop(viewer(page).locator("body"), robotLog(), "second.wpilog");
  await expect(page.locator("#name")).toHaveText("second.wpilog");
});

test("files that are no good are told in a sentence, and what is open stays", async ({ page }) => {
  await page.goto("/recordings/open");
  await choose(page, "holiday.wpilog", Buffer.from("PK something else"));
  await expect(page.locator("#message")).toHaveText("holiday.wpilog: This is not a WPILib log. The robot writes them with the ending .wpilog");
  await choose(page, "2027.hoot", Buffer.from("x"));
  await expect(page.locator("#message")).toContainText("Tuner X");
  const never = new Log();
  for (let at = 1; at < 9; at++) never.set("<b>x</b>", "double", at, at);
  await choose(page, "never.wpilog", never.file);
  await expect(page.locator("#count")).toContainText("does not say that the robot was enabled");
  await expect(row(page, "<b>x</b>")).toBeVisible();
  await choose(page, "empty.wpilog", Buffer.alloc(0));
  await expect(page.locator("#message")).toContainText("This is not a WPILib log");
  await expect(page.locator("#name")).toHaveText("never.wpilog");
  await expect(row(page, "<b>x</b>")).toBeVisible();
  // A log that breaks off in the middle, as after a power cut, has all that came before.
  const whole = robotLog();
  await choose(page, "cut.wpilog", whole.subarray(0, whole.length - 30));
  await expect(page.locator("#name")).toHaveText("cut.wpilog");
  await expect(page.locator("#enables button")).toHaveCount(3);
});

test("another site cannot give or get anything", async ({ request }) => {
  const plain = await request.post("/recordings/open/look?name=a", { headers: { "Content-Type": "text/plain" }, data: "x" });
  expect(plain.status()).toBe(415);
  const folder = await request.post("/recordings/2027-01-05 17-00 Robot enabled/folder", { headers: { "Content-Type": "text/plain" }, data: "{}" });
  expect(folder.status()).toBe(415);
  const renamed = await request.get("/recordings/open", { headers: { Host: "evil.example:18799" } });
  expect(renamed.status()).toBe(403);
});

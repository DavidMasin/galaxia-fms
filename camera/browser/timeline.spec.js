// The evening's strip on the replay page in a real browser, with the real camera program and a folder of films that this
// file makes: an evening of seven recordings, and one from two days before.

const { expect, test } = require("@playwright/test");
const { execFileSync, spawn } = require("node:child_process");
const { once } = require("node:events");
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");

const PORT = 18799, SECONDS = 6;
let folder, program, running;

const id = (day, time, name = "Robot enabled") => `2027-01-${day} ${time.replaceAll(":", "-")} ${name}`;
const FIRST = id("08", "20:14:03"), SECOND = id("08", "20:18:10"), RUN = id("08", "20:19:00", "Practice"), LAST = id("08", "21:07:00");

function record(name, more = {}, about = null) {
  const [, day, time] = name.match(/^(\S+) (\S+) /), own = path.join(folder, "recordings", name);
  fs.mkdirSync(own, { recursive: true });
  for (const camera of ["tent", "gate"]) fs.copyFileSync(path.join(folder, camera + ".mp4"), path.join(own, camera + ".mp4"));
  if (about) {
    fs.writeFileSync(path.join(own, "robot.json"), JSON.stringify({ clock_unknown: false, recordings: [{
      id: name, starts_at: 0, names: [{ name: "/Robot/BatteryVoltage", kind: "number" }],
      about: { team: 5987, seconds: SECONDS, modes: [{ mode: "teleop", at: 0 }], alerts: [], marks: [], limits: [], ...about },
      series: [{ name: "/Robot/BatteryVoltage", kind: "number", times: [0, 2, 3], values: [12.5, 9, 12.2] }],
    }] }));
  }
  fs.writeFileSync(path.join(own, "recording.json"), JSON.stringify({
    id: name, kind: "enable", match: name.slice(20), started: `${day}T${time.replaceAll("-", ":")}Z`, seconds: SECONDS, going_on: false,
    alliances: [], marks: [], clock_ahead: 0, robot_log: false, robot_data: !!about, kept: false, asked: true,
    cameras: ["tent", "gate"].map(camera => ({ name: camera, file: `/recordings/${encodeURIComponent(name)}/${camera}.mp4`, bytes: 1, starts_at: 0, seconds: SECONDS })),
    ...more,
  }));
}

test.use({ baseURL: `http://localhost:${PORT}` });

test.beforeAll(async () => {
  folder = fs.mkdtempSync(path.join(os.tmpdir(), "galaxia-evening-"));
  program = path.join(folder, process.platform === "win32" ? "galaxia-camera.exe" : "galaxia-camera");
  execFileSync("go", ["build", "-o", program, "./cmd/galaxia-camera"], { cwd: path.join(__dirname, "../.."), stdio: "inherit" });
  for (const [camera, picture] of [["tent", "testsrc2"], ["gate", "smptebars"]]) {
    execFileSync("ffmpeg", ["-loglevel", "error", "-f", "lavfi", "-i", `${picture}=size=640x360:rate=15`, "-t", String(SECONDS),
      "-c:v", "libx264", "-pix_fmt", "yuv420p", "-g", "15", "-movflags", "+faststart", path.join(folder, camera + ".mp4")]);
  }
  await begin();
});

async function begin() {
  fs.rmSync(path.join(folder, "recordings"), { recursive: true, force: true });
  const old = { version: "1a2b3c4d5", branch: "arm-tuning" };
  record(id("06", "19:00:00"), {}, { code: old });
  record(FIRST, {}, { code: old });
  record(SECOND, {}, { code: { version: "9f8e7d6c5", branch: "arm-tuning" } });
  record(RUN, { kind: "match", run: { id: 7, driver: "", part: "Shift 1", note: "", starts_at: 0, marks: [2] } }, { code: { version: "9f8e7d6c5", branch: "arm-tuning" } });
  record(id("08", "20:19:02", "Clip"), { kind: "clip", seconds: 2 });
  record(id("08", "20:21:30"), { kept: true });
  record(id("08", "20:22:10"), {}, { alerts: [{ level: "error", text: "Encoder <b>3</b> is gone", at: 2 }], batteryLow: 6.4 });
  record(LAST);
  running = spawn(program, ["receive", "-folder", path.join(folder, "pictures"), "-recordings", path.join(folder, "recordings"),
    "-port", String(PORT), "-address", "127.0.0.1", "-fms", "", "-phone-port", "0"], { stdio: "ignore", env: { ...process.env, TZ: "UTC" } });
  await expect(async () => { expect((await fetch(`http://localhost:${PORT}/recordings.json`)).ok).toBe(true); }).toPass();
}

async function end() {
  const ended = once(running, "exit");
  running.kill("SIGKILL");
  await ended;
}

test.afterAll(async () => {
  await end();
  fs.rmSync(folder, { recursive: true, force: true, maxRetries: 5 });
});

test.beforeEach(({ page }) => { page.on("pageerror", problem => { throw problem; }); });

const strip = page => page.locator("galaxia-evening");
const lit = page => strip(page).locator(".block[aria-current]");
const review = name => `/recordings/review?id=${encodeURIComponent(name)}`;

test("an evening is on the strip, and a click opens a recording", async ({ page }) => {
  await page.goto(review(SECOND));
  await expect(lit(page)).toHaveAttribute("data-id", SECOND);
  await expect(strip(page).locator(".block")).toHaveCount(6);
  await expect(strip(page).locator(".clip")).toHaveCount(1);
  await expect(strip(page).locator(".break")).toHaveText(["45 min"]);
  await expect(strip(page).locator(".code")).toHaveCount(1);  // The first one has the code of two days before.
  await expect(strip(page).locator(".code")).toHaveAttribute("title", /New code: 9f8e7d6c5, arm-tuning/);
  await expect(strip(page).locator(".sign.kept")).toHaveCount(1);
  await expect(strip(page).locator(".sign.trouble")).toHaveCount(1);
  await expect(strip(page).locator("#says")).toContainText("4 minutes later · new code · 9f8e7d6c5, arm-tuning");
  await strip(page).locator(`[data-id="${RUN}"]`).click();
  await expect(lit(page)).toHaveAttribute("data-id", RUN);
  await expect(page.locator("#which")).toHaveValue(RUN);
  expect(await page.evaluate(() => document.activeElement.shadowRoot?.activeElement ?? document.activeElement.tagName)).toBe("BODY");
  await expect(strip(page).locator("select[aria-label=Evening]")).toHaveValue("2027-01-08");
  await strip(page).locator("select[aria-label=Evening]").selectOption("2027-01-06");
  await expect(strip(page).locator(".block")).toHaveCount(1);
  await expect(page.locator("#which")).toHaveValue(RUN);  // Looking at another evening opens nothing.
});

test("the keys go to the next one that is worth it", async ({ page }) => {
  await page.goto(review(FIRST));
  await expect(lit(page)).toHaveAttribute("data-id", FIRST);
  await page.keyboard.press("n");
  await expect(lit(page)).toHaveAttribute("data-id", SECOND);
  await page.keyboard.press("PageUp");
  await expect(lit(page)).toHaveAttribute("data-id", FIRST);
  await strip(page).getByLabel("Which one is next").selectOption("trouble");
  await page.keyboard.press("n");
  await expect(lit(page)).toHaveAttribute("data-id", id("08", "20:22:10"));
  await expect(strip(page).locator("#says")).toContainText("Encoder <b>3</b> is gone · The battery fell to 6.4 V");
  await page.keyboard.press("n");
  await expect(strip(page).locator("#says")).toHaveText("There is no later one with a brownout or an alert.");
  await strip(page).getByLabel("Which one is next").selectOption("any");
  await strip(page).locator(`[data-id="${FIRST}"]`).click();
  await expect(lit(page)).toHaveAttribute("data-id", FIRST);
  await page.keyboard.press("p");
  await expect(strip(page).locator("#says")).toContainText("Wed, 6 Jan 2027, 2 days earlier");
  await expect(strip(page).locator(".block")).toHaveCount(1);
});

test("at the end of one the next one plays, unless somebody stays", async ({ page }) => {
  await page.goto(review(SECOND) + "&at=4.5");
  await expect(lit(page)).toHaveAttribute("data-id", SECOND);
  await page.locator("#play").click();
  await expect(strip(page).locator("#next-up")).toContainText("20:19, 44 seconds later: in");
  await expect(lit(page)).toHaveAttribute("data-id", RUN);
  await expect(page.locator("#play")).toHaveText("Pause");
  // And that one plays to its end by itself.
  await expect(strip(page).locator("#next-up")).toContainText("20:21, 2 minutes later: in");
  await strip(page).getByRole("button", { name: "Stay here" }).click();
  await page.waitForTimeout(3500);
  await expect(lit(page)).toHaveAttribute("data-id", RUN);
  await expect(page.locator("#play")).toHaveText("Play");
  // The last one of an evening is the last.
  await page.goto(review(LAST) + "&at=5");
  await page.locator("#play").click();
  await expect(strip(page).locator("#says")).toHaveText("There is no later recording.");
});

test("opening the page again comes back to the same second", async ({ page, context }) => {
  await page.goto(review(RUN) + "&at=3");
  await expect(page.locator("#time")).toHaveText("0:03.0 of 0:06");
  await expect.poll(async () => (await (await page.request.get("/recordings/timeline.json")).json()).place).toMatchObject({ id: RUN, at: 3 });
  await page.close();
  const again = await context.newPage();
  await again.goto("/recordings/review");
  await expect(lit(again)).toHaveAttribute("data-id", RUN);
  await expect(again.locator("#time")).toHaveText("0:03.0 of 0:06");
  await expect(strip(again).locator("#says")).toHaveText("Back where you were.");
});

test("a small picture shows the moment under the mouse, where the program has them", async ({ page }) => {
  // The camera program may not have this part. It is answered here as that part answers.
  await page.route("**/recordings/preview.js", route => route.fulfill({ contentType: "text/javascript", body: `
    export const previews = async id => ({ show(element, camera, at) { element.textContent = camera + " " + Math.round(at); return true; } });` }));
  await page.goto(review(FIRST));
  await expect(lit(page)).toHaveAttribute("data-id", FIRST);
  const spot = strip(page).locator(`[data-id="${SECOND}"]`), box = await spot.boundingBox();
  await page.mouse.move(box.x + box.width / 2, box.y + 10);
  await expect(strip(page).locator("#picture")).toHaveText("tent 3");
  await page.mouse.move(10, 700);
  await expect(strip(page).locator("#picture")).toBeHidden();
});

test("in a low window the strip is one line, and still says what matters", async ({ page }) => {
  await page.setViewportSize({ width: 1366, height: 768 });
  await page.goto(review(LAST));
  await expect(lit(page)).toHaveAttribute("data-id", LAST);
  expect((await strip(page).boundingBox()).height).toBeLessThanOrEqual(41);
  await page.setViewportSize({ width: 1246, height: 488 });
  expect((await strip(page).boundingBox()).height).toBeLessThanOrEqual(41);
  await expect(strip(page).locator("#says")).toBeHidden();
  await strip(page).getByRole("button", { name: "Next" }).click();
  await expect(strip(page).locator("#says")).toBeVisible();
  await expect(strip(page).locator("#says")).toHaveText("There is no later recording.");
  await strip(page).getByRole("button", { name: "Previous" }).click();
  await expect(lit(page)).toHaveAttribute("data-id", id("08", "20:22:10"));
  await expect(strip(page).locator("#says")).toBeHidden();
  // Beside a page's title there is less room still.
  await strip(page).evaluate(element => { element.style.width = "400px"; });
  await expect(strip(page).getByLabel("Evening", { exact: true })).toBeHidden();
  await expect(strip(page).locator("#scroll")).toBeInViewport();
  expect((await strip(page).boundingBox()).height).toBeLessThanOrEqual(32);
  await page.locator("#play").click();
  await expect(strip(page).getByRole("button", { name: "Stay here" })).toBeInViewport();
  await page.keyboard.press("n");
  await expect(lit(page)).toHaveAttribute("data-id", LAST);
});

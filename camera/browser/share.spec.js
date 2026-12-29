// A clip to give to somebody, from the dialog to the file, on the real camera program with three simulated cameras and a
// made-up robot.

const { expect, test } = require("@playwright/test");
const { execFileSync, spawn } = require("node:child_process");
const { once } = require("node:events");
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");

const PORT = 18797, address = `http://localhost:${PORT}`;
let folder, program, running, log = "", id;

const post = (where, what = {}) => fetch(address + where, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(what) })
  .then(async answer => ({ status: answer.status, ...await answer.json() }));
const recordings = async () => (await (await fetch(address + "/recordings.json")).json());

async function until(what, patience = 30000) {
  for (const end = Date.now() + patience; Date.now() < end; await new Promise(done => setTimeout(done, 200))) {
    try { const found = await what(); if (found) return found; } catch { }
  }
  throw new Error("It did not come. " + log.slice(-3000));
}

async function start() {
  running = spawn(program, ["demo", "-cameras", "3", "-port", String(PORT), "-folder", path.join(folder, "pictures"), "-receive-options", "-phone-port 0"],
    { detached: process.platform !== "win32", env: { ...process.env, HOME: folder } });
  for (const output of [running.stdout, running.stderr]) output.on("data", text => { log += text; });
  await until(async () => (await (await fetch(address + "/recordings/shares.json")).json()).ready);
}

async function stop() {
  const ended = once(running, "exit");
  if (process.platform === "win32") execFileSync("taskkill", ["/pid", String(running.pid), "/t", "/f"]);
  else process.kill(-running.pid, "SIGTERM");
  await ended;
}

test.use({ baseURL: address });
test.beforeAll(async () => {
  test.setTimeout(180_000);
  folder = fs.mkdtempSync(path.join(os.tmpdir(), "galaxia-share-"));
  program = path.join(folder, process.platform === "win32" ? "galaxia-camera.exe" : "galaxia-camera");
  execFileSync("go", ["build", "-o", program, "./cmd/galaxia-camera"], { cwd: path.join(__dirname, "../.."), stdio: "inherit" });
  await start();
  await until(async () => (await (await fetch(address + "/cameras.json")).json()) && (await post("/recordings/start", { name: "Noa drives" })).status === 200);
  await new Promise(done => setTimeout(done, 9000));
  await post("/recordings/stop");
  id = (await until(async () => (await recordings()).recordings.find(one => !one.going_on && one.cameras.filter(camera => camera.file).length === 3))).id;
  await stop();
  // What the robot told comes from the FMS, which is not here.
  const place = path.join(folder, "pictures", "recordings", id), about = path.join(place, "recording.json");
  fs.writeFileSync(about, JSON.stringify({ ...JSON.parse(fs.readFileSync(about)), robot_data: true, asked: true }));
  const times = Array.from({ length: 80 }, (_, i) => i / 10);
  const names = [{ name: "/Telemetry/Arm/Angle", kind: "number" }, { name: "/sys/battery", kind: "number" }, { name: "/Field/gate/beam", kind: "flag" }];
  fs.writeFileSync(path.join(place, "robot.json"), JSON.stringify({ recordings: [{ id: "r", starts_at: 1, names,
    about: { seconds: 8, modes: [{ mode: "auto", at: 0 }, { mode: "teleop", at: 3 }] }, series: [
      { ...names[0], times, values: times.map(time => 45 + 40 * Math.sin(time * 1.4)) },
      { ...names[1], times, values: times.map(time => 12.4 - (time > 3 && time < 5 ? 2.2 : 0) - time / 20) },
      { ...names[2], times: [0, 2.5, 4], values: [false, true, false] }] }] }));
  await start();
});
test.afterAll(async () => {
  await stop();
  fs.rmSync(folder, { recursive: true, force: true, maxRetries: 5 });
});

test("a clip of all cameras with the robot's values is saved in the chosen folder", async ({ page }) => {
  page.on("pageerror", problem => { throw problem; });
  fs.mkdirSync(path.join(folder, "For the mentor"));
  await page.goto(`/recordings/review?id=${encodeURIComponent(id)}&at=4`);
  await expect(page.locator("#time")).toContainText("0:04.0");
  await page.getByRole("button", { name: "Save to share..." }).click();
  const dialog = page.getByRole("dialog");
  await expect(dialog.getByLabel("Starts at", { exact: true })).toHaveValue("0:00.0");
  await dialog.getByLabel("Starts at", { exact: true }).fill("2");
  await dialog.getByRole("button", { name: "Ends at: half a second earlier" }).click();
  await expect(dialog.getByLabel("Starts at", { exact: true })).toHaveValue("0:02.0");
  await expect(dialog.locator(":focus")).toHaveCount(1);
  await dialog.getByLabel("One large:").check();
  await dialog.getByLabel("The large one").selectOption("demo-2");
  await dialog.getByLabel("Title", { exact: true }).fill("Arm: up?");
  // The page behind has keys for the arrows and + and hears none of this.
  await dialog.getByLabel("Title", { exact: true }).press("ArrowLeft");
  await expect(page.locator("#time")).toContainText("0:04.0");
  await dialog.getByLabel("Write the title in the picture too").check();
  await dialog.getByRole("button", { name: "Choose another folder" }).click();
  // The Driver Station's keys press nothing, also not the button that was clicked last.
  await expect(dialog.getByRole("button", { name: "Home" })).toBeVisible();
  for (const key of ["Space", "Enter"]) await page.keyboard.press(key);
  await expect(dialog.getByRole("button", { name: "Home" })).toBeVisible();
  await dialog.getByLabel("demo-3", { exact: true }).focus();
  await page.keyboard.press("Space");
  await expect(dialog.getByLabel("demo-3", { exact: true })).toBeChecked();
  await dialog.getByLabel("Title", { exact: true }).press("End");
  await page.keyboard.press("Space");
  await expect(dialog.getByLabel("Title", { exact: true })).toHaveValue("Arm: up? ");
  await dialog.getByRole("button", { name: "Home" }).click();
  await dialog.getByRole("button", { name: "For the mentor" }).click();
  await dialog.getByRole("button", { name: "Save clips here" }).click();
  if (process.env.SHOTS) await page.screenshot({ path: path.join(process.env.SHOTS, "dialog.png") });
  await dialog.getByRole("button", { name: "Save clip" }).click();
  await expect(dialog.getByText("Saved", { exact: true })).toBeVisible({ timeout: 60_000 });
  await expect(dialog.getByRole("button", { name: "Show in folder" })).toBeVisible();
  if (process.env.SHOTS) await page.screenshot({ path: path.join(process.env.SHOTS, "saved.png") });

  const file = path.join(folder, "For the mentor", "Arm up.mp4");
  const facts = JSON.parse(execFileSync("ffprobe", ["-v", "error", "-show_streams", "-show_format", "-of", "json", file], { encoding: "utf8" }));
  expect(facts.streams).toHaveLength(1);
  expect(facts.streams[0]).toMatchObject({ codec_name: "h264", pix_fmt: "yuv420p", profile: "High" });
  expect(facts.streams[0].height).toBeLessThanOrEqual(1080);
  expect(Number(facts.format.duration)).toBeCloseTo(6.5, 0);
  expect(JSON.stringify(facts.format.tags)).not.toContain("Noa");
  if (process.env.SHOTS) fs.copyFileSync(file, path.join(process.env.SHOTS, "clip.mp4"));

  // The browser plays it, where it plays such films at all.
  const clip = (await recordings()).recordings.find(one => one.kind === "clip");
  const played = await page.evaluate(async src => {
    const video = document.createElement("video");
    if (!video.canPlayType('video/mp4; codecs="avc1.640028"')) return "cannot";
    video.muted = true;
    video.src = src;
    await video.play();
    await new Promise(done => setTimeout(done, 1000));
    return video.currentTime;
  }, clip.cameras[0].file);
  test.info().annotations.push({ type: "played", description: String(played) });
  if (played !== "cannot") expect(played).toBeGreaterThan(0.3);
});

test("one camera is saved at once, and during a recording no title can be typed", async ({ page }) => {
  await page.goto(`/recordings/review?id=${encodeURIComponent(id)}&at=4`);
  await page.getByRole("button", { name: "Save to share..." }).click();
  const dialog = page.getByRole("dialog");
  for (const name of ["demo-2", "demo-3", "Telemetry/Arm/Angle", "sys/battery", "Field/gate/beam"]) await dialog.getByLabel(name, { exact: true }).uncheck();
  await expect(dialog.getByText("Saved as it was filmed.")).toBeVisible();
  await post("/recordings/start", { name: "Another" });
  await expect(dialog.getByLabel("Title", { exact: true })).toBeDisabled();
  await dialog.getByRole("button", { name: "Save clip" }).click();
  await expect(dialog.getByText("Saved", { exact: true }).first()).toBeVisible();
  // What has to be put together waits for the recording, and says so.
  await dialog.getByLabel("demo-2", { exact: true }).check();
  await dialog.getByRole("button", { name: "Save clip" }).click();
  await expect(dialog.getByText("It waits until the recording that is going on has ended.", { exact: true })).toBeVisible();
  await dialog.getByRole("button", { name: "Stop" }).click();
  await expect(dialog.getByText("Stopped", { exact: true })).toBeVisible();
  await post("/recordings/stop");
  await dialog.getByRole("button", { name: "Close" }).click();
  await expect(dialog).toHaveCount(0);
});

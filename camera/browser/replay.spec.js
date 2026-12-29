// The replay page in a real browser: two runs of a made-up robot. The camera program does not run here; this file answers
// in its place, as in setup_and_stream.spec.js.

const { expect, test } = require("@playwright/test");
const fs = require("node:fs");
const http = require("node:http");
const path = require("node:path");

const root = path.join(__dirname, "../..");
const types = { ".js": "text/javascript", ".css": "text/css", ".html": "text/html" };
const places = { "/recordings/review": "camera/replay.html", "/recordings/replay.js": "camera/replay.js", "/recordings/timeline.js": "camera/timeline.js" };
let list, files, posted;

const run = (id, more) => ({
  id: `run ${id}`, kind: "match", match: "Practice", started: `2027-01-0${id}T10:00:00Z`, seconds: 30, going_on: false, cameras: [],
  alliances: [{ id: "red", name: "Red", color: "#d32f2f", teams: [5987], score: 0 }], clock_ahead: 0, robot_log: false, robot_data: true,
  marks: [{ at: 5 + id, kind: "phase", text: "Shift 1" }, { at: 25, kind: "end", text: "End" }],
  run: { id, driver: "Noa", part: "Shift 1", note: "", starts_at: 5, marks: [10] }, kept: false, ...more,
});

const robot = angle => ({ clock_unknown: false, recordings: [{
  id: "a", starts_at: -4,
  about: { team: 5987, seconds: 32, modes: [{ mode: "auto", at: 0 }, { mode: "teleop", at: 10 }], alerts: [], marks: [], limits: [], code: {} },
  names: [
    { name: "/Robot/BatteryVoltage", kind: "number" }, { name: "/Robot/Arm/Angle", kind: "number" },
    { name: "/Field/goal/beam", kind: "number" }, { name: "/Robot/<b>odd</b>", kind: "number" },
  ],
  series: [
    // The lowest of all is from before the film.
    { name: "/Robot/BatteryVoltage", kind: "number", times: [0, 6, 14, 20], values: [7, 12, 9.5, 12] },
    { name: "/Robot/Arm/Angle", kind: "number", times: [0, 12], values: [0, angle] },
    { name: "/Field/goal/beam", kind: "number", times: [0, 16, 17], values: [0, 1, 0] },
  ],
}] });

const server = http.createServer((request, response) => {
  const address = decodeURIComponent(request.url.split("?")[0]);
  const json = what => { response.setHeader("Content-Type", "application/json"); response.end(JSON.stringify(what)); };
  if (request.method === "POST") {
    let body = "";
    request.on("data", piece => { body += piece; });
    request.on("end", () => { posted.push([address, JSON.parse(body)]); json({ id: "clip" }); });
    return;
  }
  if (address === "/recordings.json") return json({ recordings: list, recording: false, problem: "", values_problem: "" });
  if (address in files) return json(files[address]);
  const name = path.basename(address);
  const file = [places[address], `camera/static/${name}`, `look/${name}`, `look/fonts/${name}`]
    .filter(Boolean).map(one => path.join(root, one)).find(one => name && fs.existsSync(one));
  if (!file) { response.statusCode = 404; return response.end("not here"); }
  response.setHeader("Content-Type", types[path.extname(file)] || "application/octet-stream");
  response.end(fs.readFileSync(file));
});

test.use({ baseURL: "http://localhost:18798" });
test.beforeAll(() => new Promise(done => server.listen(18798, "127.0.0.1", done)));
test.afterAll(() => { server.close(); server.closeAllConnections(); });
test.beforeEach(({ page }) => {
  posted = [];
  list = [run(2), run(1)];
  files = { "/recordings/run 1/robot.json": robot(40), "/recordings/run 2/robot.json": robot(55) };
  page.on("pageerror", problem => { throw problem; });
});

const row = (page, name) => page.locator("#rows .row").filter({ has: page.locator(`[title="${name}"]`) });

test("a run without a camera shows what the robot told, at the moment that is chosen", async ({ page }) => {
  await page.goto("/recordings/review?run=1&at=10");
  await expect(page.locator("#films")).toHaveText("No camera filmed this. The data is below.");
  await expect(page.locator("#about")).toContainText("Driver: Noa");
  // 10 s in the film are 14 s of the robot's recording.
  await expect(row(page, "/Robot/BatteryVoltage")).toContainText("9.50");
  await expect(row(page, "/Robot/Arm/Angle")).toContainText("40");
  await expect(row(page, "/Field/goal/beam")).toContainText("Off");
  await expect(page.locator("#sides")).toHaveText("Red 5987");
  await expect(page.locator(".moments button")).toHaveText(["0:06Shift 1", "0:10Lowest battery, 9.5 V", "0:12goal/beam", "0:15Mark 1 of the run", "0:25End"]);
  await page.locator(".moments button", { hasText: "goal/beam" }).click();
  await expect(page.locator("#time")).toHaveText("0:10.0 of 0:30");  // From 2 seconds before.
  await page.locator("#plot").press("ArrowRight");
  await page.locator("#plot").press("ArrowRight");
  await expect(row(page, "/Field/goal/beam")).toContainText("On");
});

test("two runs stand on one time line, from the same moment", async ({ page }) => {
  await page.goto("/recordings/review?run=2&with=1&at=12");
  await expect(page.locator("#align")).toHaveValue("Shift 1");
  // Its phase began a second earlier: 12 s of the second run are 11 s of the first one.
  await expect(row(page, "/Robot/Arm/Angle").locator("b")).toHaveText(["55", "40"]);
  await expect(row(page, "/Field/goal/beam").locator("b")).toHaveText(["On", "Off"]);
  await page.locator("#align").selectOption("the start of the film");
  await expect(row(page, "/Field/goal/beam").locator("b")).toHaveText(["On", "On"]);
  await page.locator("#with").selectOption("");
  await expect(page.locator("#align")).toBeHidden();
  await expect(row(page, "/Robot/Arm/Angle").locator("b")).toHaveText(["0"]);
});

test("a value from the FMS is added, and stays the next time", async ({ page }) => {
  files["/recordings/run 1/value"] = { name: "/Robot/<b>odd</b>", kind: "number", times: [0], values: [3] };
  await page.goto("/recordings/review?run=1");
  await page.locator("#add").fill("/Robot/<b>odd</b>");
  await page.locator("#add").press("Enter");
  await expect(row(page, "/Robot/<b>odd</b>")).toContainText("Robot/<b>odd</b>");
  await page.getByRole("button", { name: "Take /Robot/Arm/Angle away" }).click();
  await expect(row(page, "/Robot/Arm/Angle")).toHaveCount(0);
  await page.reload();
  await expect(row(page, "/Robot/BatteryVoltage")).toBeVisible();
  await expect(row(page, "/Robot/Arm/Angle")).toHaveCount(0);
});

test("a run is kept, and a clip of it is saved", async ({ page }) => {
  const film = name => ({ name, file: `/films/${name}.mp4`, bytes: 1, starts_at: 0, seconds: 30 });
  list = [run(1, { cameras: [film("tent")] })];
  await page.goto("/recordings/review?run=1&at=10");
  await expect(page.locator("#time")).toHaveText("0:10.0 of 0:30");
  await page.getByRole("button", { name: "Keep" }).click();
  await expect(page.locator("#keep")).toHaveText("★ Kept");
  await expect(page.locator("#save")).toBeDisabled();
  await page.locator("#from").click();
  for (let i = 0; i < 4; i++) await page.locator("#plot").press("ArrowRight");
  await page.locator("#to").click();
  await expect(page.locator("#length")).toHaveText("0:10.0 to 0:14.0");
  await page.locator("#name").fill("Arm");
  list = [run(1, { id: "clip", kind: "clip", match: "Arm", seconds: 4, cameras: [film("tent")] }), ...list];
  await page.locator("#save").click();
  await expect(page.locator("#clip-message")).toContainText("Saved: Arm.");
  await expect(page.getByRole("link", { name: "Download tent" })).toHaveAttribute("download", "Arm tent.mp4");
  expect(posted).toEqual([["/recordings/run 1/keep", { kept: true }], ["/recordings/run 1/clip", { from: 10, to: 14, name: "Arm" }]]);
});

test("a recording without robot data says why, and a run that is not there says so", async ({ page }) => {
  list = [run(1, { robot_data: false, asked: true })];
  await page.goto("/recordings/review?run=1");
  await expect(page.locator("#message")).toHaveText("The FMS knows nothing of a robot at the time of this recording.");
  await page.goto("/recordings/review?run=7");
  await expect(page.locator("#message")).toHaveText("There is no such recording on this computer. Choose another one.");
});

test("the log of a recording is saved, or it says why not, and its folder is shown", async ({ page }) => {
  list = [run(1, { robots: ["a"] })];
  files["/recordings/run 1/log.wpilog"] = {};
  await page.goto("/recordings/review?run=1");
  const saved = page.waitForEvent("download");
  await page.getByRole("button", { name: "Save the log file" }).click();
  await saved;
  await page.getByRole("button", { name: "Show in folder" }).click();
  await expect.poll(() => posted).toEqual([["/recordings/run 1/folder", {}]]);
  delete files["/recordings/run 1/log.wpilog"];
  await page.getByRole("button", { name: "Save the log file" }).click();
  await expect(page.locator("#message")).toHaveText("The log was not saved. not here");
});

test("K plays, and the space bar does nothing", async ({ page }) => {
  await page.goto("/recordings/review?run=1");
  await page.locator("#plot").press(" ");
  await expect(page.locator("#play")).toHaveText("Play");
  await page.locator("#plot").press("k");
  await expect(page.locator("#play")).toHaveText("Pause");
  await page.locator("#play").click();
  await page.locator("#play").press(" ");
  await page.locator("#play").press("Enter");
  await expect(page.locator("#play")).toHaveText("Play");
});

test("a person says in which picture the robot was enabled, and the camera's films move", async ({ page }) => {
  list = [run(1, { cameras: [
    { name: "goal", file: "/recordings/run%201/goal.mp4", starts_at: -5, seconds: 12, late: 0.1 },
    { name: "goal", file: "/recordings/run%201/goal_2.mp4", starts_at: 10, seconds: 20, late: 0.1 },
  ] })];
  files["/recordings/run 1/timing.json"] = { films: { "goal.mp4": { seconds: 2, within_ms: 45, sure: true, checked: false, why: "" } } };
  // The robot was enabled 3 seconds into its own recording, a second before the film's begins.
  files["/recordings/run 1/robot.json"].recordings[0].about.modes[0].at = 3;
  await page.goto("/recordings/review?run=1&at=12");
  const box = page.locator("#timing");
  await box.locator("summary").click();
  await expect(box).toContainText("The clocks are right to within 45 ms. Nobody has checked this camera yet");
  await box.getByRole("button", { name: "Go to the enable" }).click();
  await expect(page.locator("#time")).toHaveText("-0:01.0 of 0:30");
  for (let i = 0; i < 6; i++) await page.keyboard.press(".");
  await box.getByRole("button", { name: "Enabled in this picture" }).click();
  await expect(page.locator("#time")).toHaveText("-0:01.0 of 0:30");
  await expect(box).toContainText("The pictures are moved 0.30 s earlier");
  await box.getByRole("button", { name: "Film ▸" }).click();
  // The Driver Station's keys must not press what was clicked last.
  await page.keyboard.press("Enter");
  await expect(box).toContainText("The pictures are moved 0.27 s earlier");
  await box.getByRole("button", { name: "Save" }).click();
  await expect(box).toContainText("Saved, and for what this camera films from now on.");
  await expect(box).toContainText("A person checked this camera.");
  expect(posted).toEqual([["/recordings/run 1/timing", { camera: "goal", late: 0.267, always: true }]]);
});

test("a camera that did not film the enable cannot be checked with it", async ({ page }) => {
  list = [run(1, { cameras: [{ name: "goal", file: "/recordings/run%201/goal.mp4", starts_at: 15, seconds: 12 }] })];
  await page.goto("/recordings/review?run=1");
  await page.locator("#timing summary").click();
  await page.getByRole("button", { name: "Enabled in this picture" }).click();
  await expect(page.locator("#timing")).toContainText("This camera did not film the moment when the robot was enabled.");
  expect(posted).toEqual([]);
});

test("a moment is marked with a note, and the page's keys leave the note alone", async ({ page }) => {
  files["/recordings/mark"] = { recording: false };
  await page.goto("/recordings/review?run=1&at=10");
  const mark = page.locator("mark-button");
  await expect(mark).toBeVisible();
  await mark.getByLabel("Note for the mark").pressSequentially("it x [shook");
  await expect(page.locator("#time")).toHaveText("0:10.0 of 0:30");
  expect(posted).toEqual([]);
  list[1] = run(1, { marks: [{ at: 10, kind: "marked", text: "it x [shook", note: "it x [shook" }] });
  await mark.getByRole("button", { name: "Add a mark here" }).click();
  await expect(page.locator(".moments button.marked").first()).toHaveText("0:10it x [shook");
  expect(posted).toEqual([["/recordings/run 1/marks", { at: 10, text: "it x [shook" }]]);
  await expect(mark.getByRole("button")).not.toBeFocused();
  await page.locator("body").press("x");
  await expect.poll(() => posted.length).toBe(2);
});

test("an older camera program has no marks to offer", async ({ page }) => {
  await page.goto("/recordings/review?run=1");
  await expect(page.locator("#films")).toHaveText("No camera filmed this. The data is below.");
  await expect(page.locator("mark-button")).toBeHidden();
});

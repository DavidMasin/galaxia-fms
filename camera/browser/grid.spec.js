// All cameras in one grid, in a real browser with the real camera program: a recording made here, the live cameras, and
// their last minute. What the robot told is made up, as there is no FMS.

const { expect, test: base } = require("@playwright/test");
const { CAMERAS, DROPS, Stack } = require("./stack.js");

const ALL = [...CAMERAS, DROPS];
const stack = new Stack();
let recording;

const test = base.extend({
  page: async ({ page }, use) => {
    const errors = [];
    page.on("pageerror", error => errors.push(error));
    await use(page);
    expect(errors).toEqual([]);
  },
});

const post = (path, what = {}) => fetch(stack.address + path, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(what) });
const recordings = async () => (await (await fetch(stack.address + "/recordings.json")).json()).recordings;

test.beforeAll(async () => {
  test.setTimeout(300_000);  // It builds the camera program.
  await stack.start();
  await expect(async () => {
    const { cameras } = await (await fetch(stack.address + "/cameras.json")).json();
    expect(cameras.filter(({ live, video }) => live && video).map(({ name }) => name).sort()).toEqual([...ALL].sort());
  }).toPass({ timeout: 60_000 });
  await new Promise(done => setTimeout(done, 4000));  // A recording goes back 3 seconds.
  expect((await post("/recordings/start", { name: "Arm <b>test</b>" })).ok).toBe(true);
  await new Promise(done => setTimeout(done, 9000));
  await post("/recordings/stop");
  await expect(async () => {
    [recording] = await recordings();
    expect(recording.going_on).toBe(false);
    expect(recording.cameras.filter(({ file }) => file)).toHaveLength(ALL.length);
  }).toPass({ timeout: 30_000 });
});
test.afterAll(() => stack.stop());
test.afterEach(async ({}, info) => {
  if (info.status !== info.expectedStatus) await info.attach("camera program", { body: stack.log, contentType: "text/plain" });
});

const address = (more = "") => `${stack.address}/recordings/grid?id=${encodeURIComponent(recording.id)}${more}`;
const tile = (page, name) => page.locator("#wall .tile").filter({ has: page.locator(".name", { hasText: new RegExp(`${name}( ·|$)`) }) });

// How far each film is from the clock, in milliseconds.
const off = page => page.evaluate(() => {
  const at = grid.at;
  return grid.clock.films.filter(({ wanted }) => wanted).map(({ video, starts }) => Math.round(Math.abs(video.currentTime + starts - at) * 1000));
});

// Gives the page another list of recordings than there is.
async function change(page, how) {
  await page.route("**/recordings.json", async route => {
    const answer = await route.fetch(), list = await answer.json();
    const one = list.recordings.find(({ id }) => id === recording.id);
    how(one);
    await route.fulfill({ response: answer, json: { ...list, recordings: [one] } });
  });
}

const told = (starts, mode, volts) => ({
  id: mode, starts_at: starts, about: { seconds: 3, modes: [{ mode, at: 0 }], marks: [{ at: 1, text: `Mark in ${mode}`, by: "" }], alerts: [], limits: [] },
  names: [{ name: "/Robot/BatteryVoltage", kind: "number" }, { name: "/Robot/Arm/Angle", kind: "number" }, { name: "/Robot/More", kind: "number" }],
  series: [{ name: "/Robot/BatteryVoltage", kind: "number", times: [0], values: [volts] }, { name: "/Robot/Arm/Angle", kind: "number", times: [0, 1], values: [5, 50] }],
});

test("all films run on one clock, and stop at the same moment", async ({ page }) => {
  await page.goto(address());
  await expect(page.locator("#title")).toContainText("Arm <b>test</b>");
  await expect(page.locator("#wall video")).toHaveCount(ALL.length);
  await page.keyboard.press("k");
  await expect(page.locator("#play")).toHaveText("Pause");
  await expect.poll(() => page.evaluate(() => grid.at)).toBeGreaterThan(4);
  await expect.poll(async () => Math.max(...await off(page))).toBeLessThan(34);  // One picture.
  await page.keyboard.press("k");
  await expect.poll(async () => Math.max(...await off(page))).toBeLessThan(2);
  const before = await page.evaluate(() => grid.at);
  await page.keyboard.press(".");
  await page.keyboard.press(".");
  await expect.poll(async () => Math.max(...await off(page))).toBeLessThan(2);
  const gone = await page.evaluate(() => grid.at) - before;
  expect(gone).toBeGreaterThan(0.03);
  expect(gone).toBeLessThan(0.15);  // It also goes to the middle of a picture.
  expect(page.url()).toContain(`at=${(before + gone).toFixed(2)}`);
});

test("one picture forward is the next picture, and one back the one before", async ({ page }) => {
  await page.goto(address("&at=5"));
  const shown = () => page.evaluate(() => Math.round(grid.clock.films[0].shown * 30));
  await expect.poll(async () => Math.max(...await off(page))).toBeLessThan(2);
  await page.waitForTimeout(300);
  const first = await shown();
  for (const [key, wanted] of [[".", 1], [".", 2], [".", 3], [",", 2], [",", 1], [",", 0], [",", -1]]) {
    await page.keyboard.press(key);
    await expect.poll(shown).toBe(first + wanted);
  }
});

test("a click makes one camera large, and the space bar and Enter do nothing", async ({ page }) => {
  await page.goto(address("&at=5"));
  const wide = async name => (await tile(page, name).boundingBox()).width;
  await tile(page, DROPS).click();
  await expect(page.locator("#layout")).toHaveValue("big");
  expect(await wide(DROPS)).toBeGreaterThan(2 * await wide(CAMERAS[0]));
  await page.locator("#later").click();
  await page.locator("#play").click();
  await page.locator("#play").click();
  await expect(page.locator("#play")).toHaveText("Play");
  const at = await page.evaluate(() => grid.at);
  await page.keyboard.press("Space");
  await page.keyboard.press("Enter");
  await page.waitForTimeout(300);
  expect(await page.evaluate(() => [grid.playing, grid.at])).toEqual([false, at]);
  await page.locator("#layout").selectOption("one");
  await expect(page.locator("#wall .tile:visible")).toHaveCount(1);
  await page.keyboard.press("0");
  await expect(page.locator("#wall .tile:visible")).toHaveCount(ALL.length);
});

test("a camera without a film of the moment says so, and the others go on", async ({ page }) => {
  await change(page, one => {
    const away = one.cameras.find(({ name }) => name === DROPS);
    away.starts_at = 7;  // It came later.
    one.cameras.push({ name: "door", problem: "Nothing was recorded", starts_at: 0, seconds: 0, bytes: 0 });
  });
  await page.goto(address("&at=2"));
  await expect(tile(page, DROPS)).toContainText("No film before 0:07: nothing came from this camera.");
  await expect(tile(page, "door")).toContainText("Nothing was recorded");
  await page.keyboard.press("k");
  await expect.poll(() => page.evaluate(() => grid.at)).toBeGreaterThan(8);
  await expect(tile(page, DROPS).locator(".none")).toBeHidden();
  const { currentTime, at } = await page.evaluate(() => ({ currentTime: grid.clock.films.at(-1).video.currentTime, at: grid.at }));
  expect(Math.abs(currentTime + 7 - at)).toBeLessThan(0.1);
});

test("nine films all load, and the page still gets what it asks for", async ({ page }) => {
  await change(page, one => {
    const [film] = one.cameras;
    one.cameras = Array.from({ length: 9 }, (_, i) => ({ ...film, name: `camera-${i + 1}` }));
  });
  await page.goto(address("&at=3"));
  await expect.poll(() => page.evaluate(() => grid.clock.films.filter(({ video }) => video.readyState >= 3).length)).toBe(9);
  expect(await page.evaluate(async () => (await fetch("/recordings.json", { signal: AbortSignal.timeout(3000) })).status)).toBe(200);
});

test("the strip shows what the robot told, of both times it was enabled", async ({ page }) => {
  await change(page, one => { one.robot_data = true; });
  await page.route("**/robot.json", route => route.fulfill({ json: { recordings: [told(1, "auto", 12.5), told(5, "teleop", 9.25)] } }));
  await page.route(({ pathname }) => pathname.endsWith("/value"), route => route.fulfill({ json: { name: "/Robot/More", kind: "number", times: [0], values: [7] } }));
  await page.goto(address("&at=1.5"));
  const row = name => page.locator("#rows .row").filter({ has: page.locator(`[title="${name}"]`) });
  await expect(row("Mode")).toContainText("Autonomous");
  await expect(row("/Robot/BatteryVoltage")).toContainText("12.50 V");
  await page.keyboard.press("m");  // The mark in auto is at 2 s and shown from 0 s; the next is teleop's start, at 5 s.
  await expect.poll(() => page.evaluate(() => grid.at)).toBe(3);
  await page.evaluate(() => grid.seek(6.5));
  await expect(row("Mode")).toContainText("Driving");
  await expect(row("/Robot/BatteryVoltage")).toContainText("9.25 V");
  await expect(row("/Robot/Arm/Angle")).toContainText("50");
  await expect(page.locator("#moment")).toHaveText("Mark in teleop");
  await page.locator("#add").fill("/Robot/More");
  await page.locator("#add").press("Enter");
  await expect(row("/Robot/More")).toContainText("7");
});

test("a log file from elsewhere stands in place of the recording's values, and can be moved", async ({ page }) => {
  await page.route(({ pathname }) => pathname === "/recordings/open/k-1/robot.json", route => route.fulfill({ json: { title: "Last week", seconds: 6, recordings: [told(1, "auto", 11)] } }));
  await page.goto(address("&at=1.2&values=/recordings/open/k-1/robot.json"));
  const battery = page.locator('#rows [title="/Robot/BatteryVoltage"]');
  await expect(battery).toContainText("11 V");
  const told_ = page.evaluate(() => new Promise(done => window.addEventListener("grid:shift", ({ detail }) => done(detail.shift), { once: true })));
  await page.locator("#shift").fill("1");
  expect(await told_).toBe(1);
  await expect(battery).toContainText("–");
  // And with no film at all.
  await page.goto(`${stack.address}/recordings/grid?values=/recordings/open/k-1/robot.json&at=2`);
  await expect(page.locator("#title")).toHaveText("Recorded: Last week");
  await expect(page.locator("#empty")).toContainText("No camera filmed this.");
  await expect(battery).toContainText("11 V");
  await expect(page.locator("#time")).toHaveText("0:02.0 of 0:06");
});

test("live shows every camera, and goes back 30 seconds without a recording", async ({ page }) => {
  await page.goto(`${stack.address}/recordings/grid?live=1`);
  for (const name of ALL) await expect(tile(page, name).locator("video")).toBeVisible();
  await page.keyboard.press("b");
  await expect(page.locator("#title")).toHaveText("The last minute");
  await expect.poll(() => page.evaluate(() => grid.clock.films.length)).toBe(ALL.length);
  await expect.poll(() => page.evaluate(() => grid.at)).toBeGreaterThan(32);
  await expect.poll(async () => Math.max(...await off(page))).toBeLessThan(34);
  await page.evaluate(() => grid.seek(59));
  await expect(page.locator("#title")).toHaveText("Live cameras");  // At the end of the tape it is now again.
  for (const name of ALL) await expect(tile(page, name).locator("video")).toBeVisible();
});

test("what somebody chose to blur is covered while the picture itself is not blurred", async ({ page }) => {
  await page.route(({ pathname }) => pathname === "/blur.json", route => route.fulfill({ json: { cameras: { [DROPS]: { version: "3", faces: true, areas: [{ x: 0.5, y: 0, width: 0.25, height: 0.5 }] } } } }));
  await page.goto(`${stack.address}/recordings/grid?live=1`);
  const cover = tile(page, DROPS).locator(".cover");
  await expect(cover).toHaveCount(1);
  await expect(tile(page, DROPS)).toContainText("Faces are not blurred here");
  const place = async () => { const all = await tile(page, DROPS).boundingBox(), one = await cover.boundingBox(); return [(one.x - all.x) / all.width, one.width / all.width]; };
  await expect(async () => {  // It moves once the first picture says how wide it is.
    const [left, wide] = await place();
    expect(left).toBeCloseTo(0.5, 1);
    expect(wide).toBeCloseTo(0.25, 1);
  }).toPass();
  await change(page, one => { for (const camera of one.cameras) if (camera.name === DROPS) camera.blur = { state: "waiting", version: "3" }; });
  await page.goto(address("&at=3"));
  await expect(tile(page, DROPS)).toContainText("Not blurred yet");
  await expect(cover).toHaveCount(1);
  await expect(page.locator(".cover")).toHaveCount(1);
});

test("a recording that is not there says so", async ({ page }) => {
  await page.goto(`${stack.address}/recordings/grid?id=nothing`);
  await expect(page.locator("#message")).toHaveText("There is no such recording on this computer. Choose another one.");
});

test("the films show the seconds before the recording's 0 too", async ({ page }) => {
  await change(page, one => { for (const camera of one.cameras) camera.starts_at -= 3; });  // As older programs made them.
  await page.goto(address("&at=0.5"));
  const first = Math.min(...recording.cameras.map(({ starts_at }) => starts_at)) - 3;
  expect(first).toBeLessThan(-1);
  await page.locator("#earlier").click();
  expect(await page.evaluate(() => grid.at)).toBeCloseTo(first, 2);
  await expect(page.locator("#time")).toContainText(/^-0:0\d/);
  await page.evaluate(() => grid.seek(-1));
  await expect.poll(async () => Math.max(...await off(page))).toBeLessThan(2);
  await page.reload();
  await expect.poll(() => page.evaluate(() => grid.at)).toBe(-1);
});

test("in a low window the pictures have at least half, and what is rarer is behind More", async ({ page }) => {
  await page.setViewportSize({ width: 1246, height: 488 });
  await change(page, one => { one.robot_data = true; });
  await page.route("**/robot.json", route => route.fulfill({ json: { recordings: [told(1, "auto", 12.5), told(5, "teleop", 9.25)] } }));
  await page.goto(address("&at=5"));
  await expect(page.locator("#rows .row").first()).toBeVisible();
  expect((await page.locator("#wall").boundingBox()).height).toBeGreaterThanOrEqual(244);
  expect(await page.evaluate(() => document.body.scrollHeight)).toBe(488);
  await expect(page.locator("#copy")).toBeHidden();
  await page.locator("#more-button").click();
  await expect(page.locator("#copy")).toBeVisible();
  await expect(page.locator("#add")).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(page.locator("#copy")).toBeHidden();
});

test("with the bar of the viewer's pages there is one way to the live cameras", async ({ page }) => {
  await page.route("**/static/viewer_bar.js", route => route.fulfill({ contentType: "text/javascript", body: "" }));
  await page.goto(address());
  await expect(page.locator("#to-live")).toBeVisible();
  await page.unroute("**/static/viewer_bar.js");
  await page.reload();
  await expect(page.locator("#title")).toContainText("Recorded");
  await expect(page.locator("#to-live")).toBeHidden();
});

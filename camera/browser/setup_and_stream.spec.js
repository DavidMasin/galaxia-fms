// What the camera setup page and the live stream page say, for each state their programs can be in. The programs do not
// run here: this file answers in their place, so every fault can be shown without having it.

const { expect, test } = require("@playwright/test");
const fs = require("node:fs");
const http = require("node:http");
const path = require("node:path");

const root = path.join(__dirname, "../..");
const types = { ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".html": "text/html" };
let answers = {}, asked = [];

const server = http.createServer((request, response) => {
  const address = request.url.split("?")[0];
  if (request.method === "POST") {
    let body = "";
    request.on("data", piece => { body += piece; });
    request.on("end", () => {
      asked.push(JSON.parse(body));
      response.setHeader("Content-Type", "application/json");
      response.end(JSON.stringify(answers["/state.json"]));
    });
    return;
  }
  if (address in answers) {
    response.setHeader("Content-Type", "application/json");
    return response.end(JSON.stringify(answers[address]));
  }
  const files = { "/setup": "camera/agent.html", "/stream": "stream/static/index.html" };
  const name = path.basename(address);
  const file = [files[address], `stream/static/${name}`, `look/${name}`, `look/fonts/${name}`]
    .filter(Boolean).map(one => path.join(root, one)).find(one => name && fs.existsSync(one));
  if (!file) { response.statusCode = 404; return response.end("not here"); }
  response.setHeader("Content-Type", types[path.extname(file)] || "application/octet-stream");
  response.end(fs.readFileSync(file));
});

test.use({ baseURL: "http://localhost:18799" });
test.beforeAll(() => new Promise(done => server.listen(18799, "127.0.0.1", done)));
test.afterAll(() => { server.close(); server.closeAllConnections(); });
test.beforeEach(({ page }) => {
  asked = [];
  page.on("pageerror", problem => { throw problem; });
});

// --- The camera setup page ---

const usb = (name, more) => ({ name, kind: "usb", id: name, device: "HD Webcam", on: false, allowed: false, state: "off", ...more });
const sending = name => usb(name, { on: true, allowed: true, state: "live" });
const setup = more => ({ "/state.json": {
  galaxia_camera: true, name: "tent", set_up: true, add_plugged: true, receive: false, to: null, receiver: { computer: "GALAXIA" },
  receiver_at: "10.0.100.20:8791", reached: true, waiting: false, code: "ABCD-EF23", found: [], cameras: [], health: {}, autostart: true,
  can_autostart: true, can_make_cards: false, ...more,
} });

for (const [what, state, title, text] of [
  ["no camera yet", { set_up: false }, "Plug in a camera", "another USB port"],
  ["cameras to choose from", { set_up: false, cameras: [usb("tent")] }, "Choose the cameras", "Tick those"],
  ["the wrong network", { reached: false, cameras: [sending("tent")], off_field: "This computer is on another network, as 192.168.1.4." },
    "Connect this computer to the field's network", "192.168.1.4"],
  ["no driver station PC yet", { reached: false, receiver_at: "", cameras: [sending("tent")] }, "Looking for the driver station PC", "start-receiver.bat"],
  ["a driver station PC that is off", { reached: false, cameras: [sending("tent")] }, "The driver station PC does not answer", "Is it on"],
  ["not let in", { waiting: true, cameras: [usb("tent", { on: true, state: "error", problem: "Not let in." })] }, "Let this computer in", "press Let it in"],
  ["one bad camera", { cameras: [sending("tent"), usb("tent-2", { on: true, state: "busy", problem: "Another program is using it." })] },
    "tent-2 does not work", "Another program is using it."],
  ["all well", { cameras: [sending("tent"), sending("tent-2")] }, "Everything works", "Both cameras are sending"],
  ["a driver station PC behind its firewall", { receive: true, health: { firewall_closed: true, problem: "x" } }, "Let the other computers' cameras in", "say yes"],
  ["a driver station PC without cameras", { receive: true, cameras: [usb("own")] }, "Everything works", "the other computers' cameras"],
]) {
  test(`setup page: ${what}`, async ({ page }) => {
    answers = setup(state);
    await page.goto("/setup");
    await expect(page.locator("#next-title")).toHaveText(title);
    await expect(page.locator("#next-text")).toContainText(text);
    await expect(page.locator("#next-code")).toBeVisible({ visible: !!state.waiting });
    if (state.waiting) await expect(page.locator("#next-code")).toHaveText("ABCD-EF23");
  });
}

test("setup page: field cameras are ticked, a laptop's own is not", async ({ page }) => {
  answers = setup({ set_up: false, cameras: [usb("tent"), usb("tent-2", { device: "Integrated Camera" })] });
  const looked = [];
  page.on("request", request => { if (request.url().includes("/look/")) looked.push(new URL(request.url()).pathname); });
  await page.goto("/setup");
  const use = page.locator("#use");
  await expect(use).toHaveText("Use this camera");
  await page.waitForTimeout(2500);  // The page has asked for its state again by then.
  expect(looked, "nobody's own camera is turned on without a press").toEqual(["/look/tent"]);
  await page.getByRole("checkbox", { name: "Use this camera" }).first().uncheck();
  await expect(use).toBeDisabled();
  await page.getByRole("checkbox", { name: "Use this camera" }).last().check();
  await use.click();
  await expect.poll(() => asked).toEqual([{ set_up: { tent: false, "tent-2": true } }]);
});

test("setup page: on a laptop no camera is turned on without a press, whatever its name", async ({ page }) => {
  answers = setup({ set_up: false, laptop: true, cameras: [usb("tent", { device: "HD Webcam" }), usb("tent-2", { device: "USB Camera" })] });
  const looked = [];
  page.on("request", request => { if (request.url().includes("/look/")) looked.push(new URL(request.url()).pathname); });
  await page.goto("/setup");
  await expect(page.locator("#next-text")).toContainText("press a black picture");
  await expect(page.locator("#use")).toBeDisabled();
  await page.waitForTimeout(2500);  // The page has asked for its state again by then.
  expect(looked).toEqual([]);
});

test("setup page: the firewall is opened by the one button", async ({ page }) => {
  answers = setup({ receive: true, health: { firewall_closed: true } });
  await page.goto("/setup");
  await page.getByRole("button", { name: "Let them in" }).click();
  await expect.poll(() => asked).toEqual([{ receive: true }]);
});

// --- The live stream page ---

const good = { state: "good", text: "OBS is connected." };
const stream = ({ obs, ...more }) => ({
  "/state.json": {
    obs: { connected: true, installed: true, scene: "", streaming: false, recording: false, ...obs }, ready: true, layout: "full", camera: "gate",
    auto: false, replaying: false, replay_ready: false, sound: [], service: { name: "YouTube", key_set: true }, checks: [good], test: { results: [] },
    health: { seconds: 65, kbps: 4000, dropped_percent: 0, slow_percent: 0, cpu_percent: 9, verdict: "good" },
    cameras: [{ name: "gate", label: "Gate", live: true, activity: 5, off: false }], fms: { address: "x", connected: true }, robot: { connected: false, tiles: [] },
    ...more,
  },
  "/config.json": { quality: "720p", keep_gb: 20, films: false, overlay_delay_ms: 400, title: { heading: "", text: "" }, auto: { hold_sec: 6, long_sec: 25 },
    replay: { seconds: 8, speed: "50" }, fms: { show: "fms", sound: false, record_matches: false, replay_at_end: false, address: "" }, robot: { show: true, address: "", tiles: [] } },
  "/topics.json": [],
});

for (const [what, state, verdict] of [
  ["all well", {}, "Ready to go live"],
  ["something to know", { checks: [good, { state: "note", text: "No FMS." }] }, "Ready to go live, 1 thing to know"],
  ["no key", { checks: [good, { state: "bad", text: "OBS has no stream key.", fix: "key" }] }, "Not ready: 1 thing missing"],
  ["live", { obs: { streaming: true } }, "Live, all is well"],
  ["live with trouble", { obs: { streaming: true }, health: { seconds: 5, kbps: 1, dropped_percent: 30, slow_percent: 0, cpu_percent: 9, verdict: "bad", advice: "Slow." } }, "Live, with trouble"],
]) {
  test(`stream page: ${what}`, async ({ page }) => {
    answers = stream(state);
    await page.goto("/stream");
    await expect(page.locator("#verdict")).toHaveText(verdict);
    await expect(page.locator("#start")).toBeHidden();
    await expect(page.locator("#preview")).toBeVisible();
  });
}

test("stream page: what is missing comes first, and its button leads to it", async ({ page }) => {
  answers = stream({ checks: [good, { state: "note", text: "Untested." }, { state: "bad", text: "OBS has no stream key.", fix: "key" }] });
  await page.goto("/stream");
  await expect(page.locator("#checks li").first()).toContainText("OBS has no stream key.");
  await page.getByRole("button", { name: "Give the key" }).click();
  await expect(page.getByLabel("Stream key")).toBeFocused();
  await expect(page.getByRole("button", { name: "Go live" })).toBeDisabled();
  expect(asked).toEqual([]);
});

test("stream page: without OBS there is one step to do and no empty picture", async ({ page }) => {
  answers = stream({ obs: { connected: false }, ready: false, checks: [{ state: "bad", text: "OBS is not connected.", fix: "open-obs" }] });
  await page.goto("/stream");
  await expect(page.locator("#start-step")).toHaveText("Step 2 of 3");
  await expect(page.locator("#preview")).toBeHidden();
  await expect(page.locator("#layouts")).toBeHidden();
});

test("stream page: an OBS that is open and asks something is not to be opened again", async ({ page }) => {
  answers = stream({ obs: { connected: false, open: true, problem: "OBS is open, but does not answer. Look at its window." }, ready: false });
  await page.goto("/stream");
  await expect(page.locator("#start-heading")).toHaveText("Look at OBS");
  await expect(page.locator("#start-text")).toContainText("Look at its window");
  await expect(page.locator("#start-button")).toBeHidden();
});

test("stream page: a camera that goes off while live is named", async ({ page }) => {
  const camera = (name, more) => ({ name, label: name, live: false, activity: 0, off: false, ...more });
  answers = stream({ obs: { streaming: true }, cameras: [camera("gate", { live: true }), camera("tent", { problem: "The camera is not plugged in." }), camera("spare", { state: "off" })] });
  await page.goto("/stream");
  await expect(page.locator("#health")).toContainText("Off now: tent.");
  await expect(page.locator(".cell").nth(1)).toContainText("The camera is not plugged in.");
});

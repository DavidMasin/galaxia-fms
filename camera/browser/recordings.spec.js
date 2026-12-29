// The Recordings tab of the cameras page in a real browser: what it says about recording every enable, the room for it, and
// a long list. The camera program does not run here; this file answers in its place, as in replay.spec.js.

const { expect, test } = require("@playwright/test");
const fs = require("node:fs");
const http = require("node:http");
const path = require("node:path");

const root = path.join(__dirname, "../..");
const types = { ".js": "text/javascript", ".css": "text/css", ".html": "text/html" };
let told, posted, asked;

const film = (i, more) => ({
  id: `film ${i}`, kind: "enable", match: "Robot enabled", started: new Date(Date.UTC(2027, 0, 9, 18, 0) - i * 90e3).toISOString(),
  seconds: 34, going_on: false, alliances: [], marks: [], kept: false,
  cameras: [{ name: "pi", file: `/recordings/film ${i}/pi.mp4`, bytes: 2 ** 27, starts_at: -3, seconds: 37 }], ...more,
});

const server = http.createServer((request, response) => {
  const url = new URL(request.url, "http://localhost"), address = decodeURIComponent(url.pathname);
  const json = what => { response.setHeader("Content-Type", "application/json"); response.end(JSON.stringify(what)); };
  if (request.method === "POST") {
    let body = "";
    request.on("data", piece => { body += piece; });
    request.on("end", () => {
      posted.push([address, JSON.parse(body)]);
      if (address === "/recordings/choices") told.enables_ask = "";
      json({});
    });
    return;
  }
  if (address === "/recordings.json") {
    asked.push(url.search);
    const newest = url.searchParams.get("newest");
    return json({ ...told, total: told.recordings.length, recordings: told.recordings.slice(0, newest ?? Infinity) });
  }
  const name = path.basename(address);
  const file = [address === "/" && "camera/page.html", `camera/static/${name}`, `look/${name}`, `look/fonts/${name}`]
    .filter(Boolean).map(one => path.join(root, one)).find(one => (name || address === "/") && fs.existsSync(one) && fs.statSync(one).isFile());
  if (!file) { response.statusCode = 404; return response.end("not here"); }
  response.setHeader("Content-Type", types[path.extname(file)] || "application/octet-stream");
  response.end(fs.readFileSync(file));
});

test.use({ baseURL: "http://localhost:18799" });
test.beforeAll(() => new Promise(done => server.listen(18799, "127.0.0.1", done)));
test.afterAll(() => { server.close(); server.closeAllConnections(); });
test.beforeEach(({ page }) => {
  posted = [];
  asked = [];
  told = {
    recordings: [film(0), film(1), film(2, { kind: "match", match: "Practice 3" })], recording: false, by_hand: false, problem: "",
    used_bytes: 60 * 2 ** 30, keep_bytes: 100 * 2 ** 30, free_bytes: 300 * 2 ** 30, kept_bytes: 0, room_seconds: 90000,
    choices: { enables: true, keep_days: 0 }, enables_problem: "", enables_waits: "", enables_ask: "", touches: 0, missed: [],
    evenings: { fit: 12.4, bytes: 8 * 2 ** 30 },
  };
  page.on("pageerror", problem => { throw problem; });
});

const open = async (page, address = "/") => {
  await page.goto(address);
  await page.locator("#views [data-view=recordings]").click();
  return page.locator("#recordings");
};

test("it says once that every enable is recorded, and takes no for an answer", async ({ page }) => {
  told.enables_ask = "new_on";
  const recordings = await open(page);
  await expect(recordings).toContainText("is now recorded by itself");
  await expect(recordings).toContainText("holds about 12 evenings like the last ones, at 8.0 GB each");
  await recordings.getByRole("button", { name: "Turn it off" }).click();
  await expect(recordings).not.toContainText("is now recorded by itself");
  expect(posted).toEqual([["/recordings/choices", { enables: false }]]);
});

test("settings from before leave it off, and the page asks", async ({ page }) => {
  Object.assign(told, { enables_ask: "old_off", choices: { enables: false, keep_days: 0 } });
  const recordings = await open(page);
  await expect(recordings).toContainText("this computer's settings are from when that was off");
  await recordings.getByRole("button", { name: "Record them" }).click();
  await expect.poll(() => posted).toEqual([["/recordings/choices", { enables: true }]]);
});

test("it says why an enable has no film", async ({ page }) => {
  Object.assign(told, {
    enables_problem: "The FMS does not answer, and it is what knows when the robot is enabled.", touches: 3,
    missed: [{ started: "2027-01-09T17:00:00Z", seconds: 14, why: "The camera program was not running" }],
  });
  const recordings = await open(page);
  await expect(recordings.locator(".problem")).toContainText("The robot is not recorded when it is enabled. The FMS does not answer");
  await expect(recordings).toContainText("3 enables of under a second today are on no film");
  await recordings.getByText("One enable has no film").click();
  await expect(recordings.locator("details")).toContainText("0:14: The camera program was not running.");
});

test("a short enable is small, and one without a film says why", async ({ page }) => {
  told.recordings = [
    film(0, { recovered: true, short: true, seconds: 5.4 }),
    film(1, { cameras: [], robot_data: true, no_film: "The camera program was not running" }),
    film(2),
  ];
  const recordings = await open(page), entries = recordings.locator(".list button");
  await expect(entries.nth(0)).toContainText("Enabled for less than a second");
  await expect(entries.nth(1)).toContainText("no film");
  await expect(entries.nth(1)).not.toContainText("0 cameras");
  const height = async i => (await entries.nth(i).locator("b").boundingBox()).height;
  expect(await height(0)).toBeLessThan(await height(2));
  await entries.nth(1).click();
  await expect(recordings.locator(".films")).toHaveText("No film: The camera program was not running.");
  if (process.env.PICTURE) await page.screenshot({ path: process.env.PICTURE });
});

test("a robot that is enabled does not stop somebody from recording by hand", async ({ page }) => {
  told.recording = true;
  told.recordings.unshift(film(-1, { going_on: true }));
  await open(page);
  await expect(page.locator("#record")).toHaveText("Record");
  await expect(page.locator("#record")).toBeEnabled();
  told.recordings[0].kind = "match";
  await expect(page.locator("#record")).toHaveText("Recording");
});

test("of hundreds only the newest are asked for, until somebody wants the others", async ({ page }) => {
  told.recordings = Array.from({ length: 450 }, (_, i) => film(i, i === 440 ? { kind: "match", match: "Practice 9" } : {}));
  const recordings = await open(page), entries = recordings.locator(".list button");
  await expect(entries).toHaveCount(201);
  expect(new Set(asked)).toEqual(new Set(["?newest=200"]));
  await recordings.getByRole("button", { name: "Show 250 older ones" }).click();
  await expect(entries).toHaveCount(450);
  await recordings.getByRole("combobox", { name: "Which recordings" }).selectOption("match");
  await expect(entries).toHaveCount(1);
  await expect(entries).toContainText("Practice 9");
});

test("a link leads to an old recording too", async ({ page }) => {
  told.recordings = Array.from({ length: 450 }, (_, i) => film(i, { match: `Robot enabled ${i}` }));
  await page.goto("/#recording=film%20430");
  await expect(page.locator("#recordings h2")).toHaveText("Robot enabled 430");
});

test("the space bar and Enter, which the Driver Station hears, press nothing here", async ({ page }) => {
  await open(page);
  await page.locator("#record").click();
  await expect.poll(() => posted.length).toBe(1);
  for (const key of ["Space", "Enter"]) await page.locator("#record").press(key);
  await page.waitForTimeout(300);
  expect(posted).toHaveLength(1);
});

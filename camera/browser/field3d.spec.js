// The field in 3D: what the page says before it is set up, and its example. The finding itself is tried by
// field-devices/tracker/try.py. The camera program's answers are made up here, so that nothing is downloaded.

const { expect, test } = require("@playwright/test");
const fs = require("node:fs");
const http = require("node:http");
const path = require("node:path");

const WEB = path.join(__dirname, "../../field-devices/tracker/web"), LOOK = path.join(__dirname, "../../look"), STATIC = path.join(__dirname, "../static");
const KINDS = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css" };
const start = { set_up: false, setting_up: "", on: false, problem: "", places: false, drawing: false, games: ["2026", "2027"], game: "2027", recording: "" };
const robot = { id: 1, name: null, sure: false, x: 4, y: 4, speed: 1.2, seen: true, trail: [[3, 4], [4, 4]] };
let status, state, asked;

const server = http.createServer(async (request, response) => {
  const { pathname } = new URL(request.url, "http://localhost");
  const json = value => { response.setHeader("Content-Type", "application/json"); response.end(JSON.stringify(value)); };
  if (request.method === "POST") {
    let body = "";
    for await (const part of request) body += part;
    asked.push([pathname, JSON.parse(body)]);
    return json(status);
  }
  if (pathname === "/field3d/status.json") return json(status);
  if (pathname === "/recordings.json") return json({ recordings: [{ id: "a", match: "Practice 3", started: "2026-12-30T18:00:00Z", cameras: [{ file: "x" }] }] });
  if (pathname === "/field3d/game.json") return json({ field: { drawn: true, corners: [[0, 0], [9, 0], [9, 6], [0, 6]] }, piece: { diameter: .24, colour: "#d62222" }, robot: { radius: .4, height: .6 } });
  if (pathname === "/field3d/state" && state) return json(state);
  const file = pathname === "/field3d" ? path.join(WEB, "field3d.html") : [WEB, LOOK, STATIC].map(folder => path.join(folder, path.basename(pathname))).find(fs.existsSync);
  if (!file) { response.statusCode = 404; return response.end(); }
  response.setHeader("Content-Type", KINDS[path.extname(file)] || "application/octet-stream");
  response.end(fs.readFileSync(file));
});

test.use({ baseURL: "http://localhost:18799" });
test.beforeAll(() => new Promise(done => server.listen(18799, "127.0.0.1", done)));
test.afterAll(() => { server.closeAllConnections(); return new Promise(done => server.close(done)); });
test.beforeEach(({ page }) => {
  [status, state, asked] = [{ ...start }, null, []];
  page.on("pageerror", error => { throw error; });
});

test("it says what to do next, one thing after the other", async ({ page }) => {
  await page.goto("/field3d");
  const title = page.locator("#start h2"), button = page.locator("#turn-on");
  await expect(title).toHaveText("Where do the cameras hang?");
  await expect(button).toBeHidden();
  status.places = true;
  await expect(button).toHaveText("Set it up and turn it on");
  await button.click();
  await expect(() => expect(asked).toEqual([["/field3d/do", { set_up: true, on: true }]])).toPass();
  status.setting_up = "Downloading its libraries, about 100 MB";
  await expect(page.locator("#start-text")).toContainText("Downloading");
  Object.assign(status, { setting_up: "", problem: "Python 3.12 or newer is not on this computer." });
  await expect(page.locator("#start-problem")).toContainText("Python 3.12");
  Object.assign(status, { set_up: true, on: true, problem: "" });
  await expect(title).toHaveText("Starting");
  state = { robots: [robot], balls: [[1, 1]], teams: [], cameras: [{ name: "pi", at: [0, 0, 3], live: true, late: .2 }], fms: "", match: { match: "Practice 3" }, over: false, began: 1 };
  await expect(page.locator("#start")).toBeHidden();
  await expect(page.locator(".tag:not(.camera)")).toHaveText("Robot  1.2 m/s");
  await expect(page.locator("#says")).toContainText("outline is not known");
});

test("two robots are named by hand", async ({ page }) => {
  Object.assign(status, { set_up: true, on: true, places: true, drawing: true });
  state = { robots: [robot], balls: [], teams: ["1690", "5987"], cameras: [], fms: "", match: {}, over: false, began: 1 };
  await page.goto("/field3d");
  await expect(page.locator(".tag")).toContainText("Which team?");
  await page.getByRole("button", { name: "Name 5987" }).click();
  await page.waitForTimeout(500);  // The robot glides to its place.
  const tag = await page.locator(".tag").boundingBox();
  await page.mouse.click(tag.x + tag.width / 2, tag.y + tag.height + 20);
  await expect(() => expect(asked).toEqual([["/field3d/name", { id: 1, team: "5987" }]])).toPass();
});

test("an example, a recording and another game", async ({ page }) => {
  Object.assign(status, { set_up: true, places: true });
  await page.goto("/field3d");
  await page.getByRole("button", { name: "Show an example" }).click();
  await expect(page.locator("#match")).toContainText("not a real field");
  await expect(page.locator(".tag")).toContainText("Example");
  await page.locator("#recording").selectOption("a");
  await expect(page.locator(".tag")).toHaveCount(0);
  await page.locator("#game").selectOption("2026");
  await expect(() => expect(asked).toEqual([["/field3d/do", { recording: "a" }], ["/field3d/do", { game: "2026" }]])).toPass();
});

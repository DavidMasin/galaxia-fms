// The list of recordings in a real browser, and what the driver station app shows in its place. The camera program does
// not run here; this file answers in its place, as in replay.spec.js.

const { expect, test } = require("@playwright/test");
const fs = require("node:fs");
const http = require("node:http");
const path = require("node:path");

const root = path.join(__dirname, "../..");
const types = { ".js": "text/javascript", ".css": "text/css", ".html": "text/html" };
const places = {
  "/recordings/library": "camera/library.html", "/recordings/library.js": "camera/library.js", "/recordings/library.css": "camera/library.css",
  "/recordings/review": "camera/replay.html", "/recordings/replay.js": "camera/replay.js",
  "/recordings.html": "cmd/galaxia-ds/ui/recordings.html", "/recordings.js": "cmd/galaxia-ds/ui/recordings.js", "/recordings.css": "cmd/galaxia-ds/ui/recordings.css",
  "/base.css": "fieldctl/ui/base.css",
};
const ADDRESS = "http://localhost:18799";
let library, posted, sent, view, noPictures;

const film = name => ({ name, file: `/films/${name}.mp4`, bytes: 1, starts_at: 0, seconds: 20 });
const recording = (id, day, time, more) => ({
  id, kind: "enable", match: "Robot enabled", started: `${day}T${time}:00`, day, seconds: 20, going_on: false, kept: false, robot_data: true,
  cameras: [film("tent"), film("gate")], teams: [], code: null, alerts: 0, battery_low: null, film: true, ...more,
});

const server = http.createServer((request, response) => {
  const [address, query] = [decodeURIComponent(request.url.split("?")[0]), new URLSearchParams(request.url.split("?")[1])];
  const json = what => { response.setHeader("Content-Type", "application/json"); response.end(JSON.stringify(what)); };
  if (request.method === "POST") {
    let body = "";
    request.on("data", piece => { body += piece; });
    request.on("end", () => {
      posted.push([address, JSON.parse(body)]);
      const id = address.split("/")[2];
      library = { ...library, version: library.version + "+", recordings: library.recordings.map(one => one.id === id ? { ...one, ...JSON.parse(body) } : one) };
      json({ ok: true, opened: true });
    });
    return;
  }
  if (address === "/recordings/library.json") {
    if (query.get("known") === library.version) { response.statusCode = 204; return response.end(); }
    sent++;
    return json(library);
  }
  if (address === "/api/recordings") return json(view);
  if (address.endsWith("/thumb.jpg")) {
    if (noPictures) { response.statusCode = 404; return response.end("not made yet"); }
    response.setHeader("Content-Type", "image/gif");
    return response.end(Buffer.from("R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7", "base64"));
  }
  const name = path.basename(address);
  const file = [places[address], `camera/static/${name}`, `look/${name}`, `look/fonts/${name}`]
    .filter(Boolean).map(one => path.join(root, one)).find(one => name && fs.existsSync(one));
  if (!file) { response.statusCode = 404; return response.end("not here"); }
  response.setHeader("Content-Type", types[path.extname(file)] || "application/octet-stream");
  response.end(fs.readFileSync(file));
});

test.use({ baseURL: ADDRESS });
test.beforeAll(() => new Promise(done => server.listen(18799, "127.0.0.1", done)));
test.afterAll(() => { server.close(); server.closeAllConnections(); });
test.beforeEach(({ page }) => {
  posted = [];
  sent = 0;
  noPictures = false;
  library = {
    version: "1", problem: "", enables_problem: "", used_bytes: 3 * 2 ** 30, keep_bytes: 50 * 2 ** 30, choices: { enables: true },
    doglog: { connected: true },
    recordings: [
      recording("e", "2027-01-05", "21:30", { going_on: true, film: false }),
      recording("d", "2027-01-05", "21:10", { alerts: 2, film: true, code: { version: "1a2b3c4d5e", branch: "arm", changed: true }, battery_low: 8.94,
        doglog: { state: "problem", problem: "The bucket is full" } }),
      recording("c", "2027-01-05", "20:40", { match: "<b>Odd</b>", kept: true, doglog: { state: "registered", id: "run 7", link: "https://doglog.studio/runs/7" } }),
      recording("b", "2027-01-03", "20:00", { kind: "match", match: "Practice", run: { id: 3, driver: "Noa", part: "Shift 1", note: "" }, cameras: [] }),
      recording("a", "2027-01-03", "19:00", { kind: "match", match: "Match 4", teams: [5987] }),
    ],
  };
  page.on("pageerror", problem => { throw problem; });
});

const card = (page, id) => page.locator(`.card[data-id="${id}"]`);

test("the recordings stand by evening, the newest first, with what is known of each", async ({ page }) => {
  await page.goto("/recordings/library");
  await expect(page.locator("h2")).toHaveText([/^Tuesday,? 5 January/, /^Sunday,? 3 January/]);
  await expect(page.locator("section").first().locator("header")).toContainText("3 recordings, 40 seconds of film");
  expect(await page.locator(".card").evaluateAll(all => all.map(one => one.dataset.id))).toEqual(["e", "d", "c", "b", "a"]);
  await expect(card(page, "d")).toContainText("2 cameras, 8.9 V lowest");
  await expect(card(page, "d")).toContainText("Code 1a2b3c4d + changes, arm");
  await expect(card(page, "d")).toContainText("2 alerts");
  await expect(card(page, "d")).toContainText("Not in DogLog: The bucket is full");
  await expect(card(page, "d").locator("img")).toBeVisible();
  await expect(card(page, "c")).toContainText("<b>Odd</b>");
  await expect(card(page, "c")).toContainText("In DogLog");
  await expect(card(page, "b")).toContainText("Practice, Shift 1");
  await expect(card(page, "b")).toContainText("No film. What the robot said is here.");
  // What is still being made opens when it has ended.
  await expect(card(page, "e")).toContainText("Recording now");
  await expect(card(page, "e").locator("a")).not.toHaveAttribute("href");
  // No grid in this camera program: one opens on the page of graphs, and the bar has no dead links.
  await expect(card(page, "d").locator("a")).toHaveAttribute("href", "/recordings/review?id=d");
  const bar = page.locator("viewer-bar");
  await expect(bar.getByText("All cameras")).not.toHaveAttribute("href");
  await expect(bar.getByText("Graphs")).toHaveAttribute("href", "/recordings/review");
});

test("nothing is sent twice, and nothing about DogLog is said before it is connected", async ({ page }) => {
  delete library.doglog;
  await page.goto("/recordings/library");
  await expect(page.locator(".card")).toHaveCount(5);
  await expect(page.locator("main")).not.toContainText("DogLog");
  const asked = page.waitForResponse(answer => answer.status() === 204);
  await asked;
  expect(sent).toBe(1);
  library = { ...library, version: "2", recordings: library.recordings.slice(1) };
  await expect(page.locator(".card")).toHaveCount(4);
});

test("search and filters narrow the list, and going back finds them again", async ({ page }) => {
  await page.goto("/recordings/library");
  await page.locator("#search").fill("noa shift");
  await expect(page.locator(".card")).toHaveCount(1);
  await expect(card(page, "b")).toBeVisible();
  await page.locator("#search").fill("5987");
  await expect(card(page, "a")).toBeVisible();
  await page.locator("#search").fill("");
  await page.getByRole("button", { name: "Matches" }).click();
  await expect(page.locator(".card")).toHaveCount(1);  // Practice runs are not among them.
  await page.getByRole("button", { name: "With alerts" }).click();
  await expect(page.locator("main")).toContainText("No recording fits.");
  await page.getByRole("button", { name: "Show all" }).click();
  await page.getByRole("button", { name: "★ Kept" }).first().click();
  await expect(page.locator(".card")).toHaveCount(1);
  await page.goto("about:blank");
  await page.goBack();
  await expect(page.locator(".card")).toHaveCount(1);
  await expect(page.locator("#kept")).toHaveAttribute("aria-pressed", "true");
});

test("two are chosen to compare, and one is kept", async ({ page }) => {
  await page.goto("/recordings/library");
  await card(page, "d").hover();
  await card(page, "d").getByRole("button", { name: "Compare" }).click();
  await expect(page.locator("#compare")).toContainText("Choose one more.");
  await card(page, "a").getByRole("button", { name: "Compare" }).click();
  await expect(page.locator("#compare a")).toHaveAttribute("href", "/recordings/review?id=d&with=a");
  await page.getByRole("button", { name: "Cancel" }).click();
  await expect(page.locator("#compare")).toBeHidden();
  await card(page, "a").getByRole("button", { name: "Keep" }).click();
  await expect(card(page, "a").getByRole("button", { name: "Kept" })).toBeVisible();
  expect(posted).toEqual([["/recordings/a/keep", { kept: true }]]);
});

test("keys go through the list, and the space bar does nothing here", async ({ page }) => {
  await page.goto("/recordings/library");
  await expect(page.locator(".card")).toHaveCount(5);
  await page.keyboard.press(" ");
  await page.keyboard.press("ArrowRight");
  await page.keyboard.press("ArrowRight");
  await expect(card(page, "d").locator("a")).toBeFocused();
  await page.keyboard.press("ArrowDown");  // To the evening before.
  await expect(card(page, "a").locator("a")).toBeFocused();
  await page.keyboard.press("s");
  await expect(card(page, "a").getByRole("button", { name: "Kept" })).toBeVisible();
  await expect(card(page, "a").locator("a")).toBeFocused();  // Also after the list was made again.
  await page.keyboard.press(" ");
  await expect(page).toHaveURL(/library$/);
  await page.keyboard.press("o");
  await expect(page).toHaveURL(/review\?id=a/);
  await page.goBack();
  await expect(card(page, "a")).toHaveClass(/last/);
});

test("DogLog is asked again, and a run opens in its program", async ({ page }) => {
  await page.goto("/recordings/library");
  await card(page, "d").hover();
  await card(page, "d").getByRole("button", { name: "Try again" }).click();
  await card(page, "c").hover();
  await card(page, "c").getByRole("button", { name: "Open in DogLog Studio" }).click();
  await expect.poll(() => posted).toEqual([["/recordings/d/doglog", {}], ["/recordings/c/studio", {}]]);
});

test("one goes on where one was", async ({ page }) => {
  await page.route("**/timeline.json", route => route.fulfill({ json: { place: { id: "a", at: 12.5 } } }));
  await page.goto("/recordings/library");
  await expect(page.locator("#go-on")).toHaveText("Go on at 19:00, Match 4");
  await expect(page.locator("#go-on")).toHaveAttribute("href", "/recordings/review?id=a&at=12.5");
});

test("a camera program that ends is said, and the list stays", async ({ page }) => {
  await page.goto("/recordings/library");
  await expect(page.locator(".card")).toHaveCount(5);
  await page.route("**/library.json*", route => route.abort());
  await expect(page.locator("#notice")).toHaveText("The camera program does not answer. The list comes back by itself when it runs again.");
  await expect(page.locator(".card")).toHaveCount(5);
  await page.unroute("**/library.json*");
  await expect(page.locator("#notice")).toBeHidden();
});

test("a picture that is not made yet comes later, and the cameras are named until then", async ({ page }) => {
  noPictures = true;
  await page.goto("/recordings/library");
  await expect(page.locator(".card")).toHaveCount(5);
  await page.waitForResponse(answer => answer.url().endsWith("thumb.jpg") && answer.status() === 404);
  await expect(card(page, "d").locator("img")).toHaveCount(0);
  await expect(card(page, "d").locator(".film")).toContainText("tent, gate");
  noPictures = false;
  await expect(card(page, "d").locator("img")).toBeVisible();  // It asks again by itself.
});

test("the driver station app says that no camera program runs, shows an older one's list, and goes on to the library", async ({ page }) => {
  view = { state: "off", address: "http://localhost:8791/" };
  await page.goto("/recordings.html");
  await expect(page.locator("h1")).toHaveText("The camera program is not running");
  await expect(page.locator("main")).toContainText("start-receiver.bat");
  view = { state: "old", address: "http://localhost:8791/", list: library.recordings };
  await expect(page.locator(".row")).toHaveCount(5);
  await expect(page.locator("a.row").first()).toHaveAttribute("href", "http://localhost:8791/recordings/review?id=d");
  await expect(page.locator("h2")).toHaveCount(2);
  view = { state: "ready", address: ADDRESS + "/recordings/library" };
  await expect(page).toHaveURL(ADDRESS + "/recordings/library");
  await expect(page.locator(".card")).toHaveCount(5);
});

test("the page of graphs has the way back to the list, and takes its recording along", async ({ page }) => {
  await page.goto("/recordings/review?id=d");
  const bar = page.locator("viewer-bar");
  await expect(bar.getByText("Graphs")).toHaveAttribute("aria-current", "page");
  await bar.getByText("Recordings").click();
  await expect(page).toHaveURL(/library$/);
});

test("what was pressed with the mouse is not pressed again by the emergency stop's key", async ({ page }) => {
  const active = () => page.evaluate(() => {
    let one = document.activeElement;
    while (one.shadowRoot?.activeElement) one = one.shadowRoot.activeElement;
    return one.className || one.localName;
  });
  await page.goto("/recordings/library");
  await card(page, "d").hover();
  await card(page, "d").locator(".keep").click();
  await expect.poll(() => posted.length).toBe(1);
  await expect.poll(active).toBe("body");
  await page.waitForTimeout(3500); // The list was asked for once more.
  await page.keyboard.press("Space");
  await page.keyboard.press("Enter");
  // The same in the bar, whose button is inside of it.
  const keys = page.getByRole("button", { name: "Keys" });
  await keys.click();
  await expect(keys).toHaveAttribute("aria-expanded", "true");
  await expect.poll(active).toBe("body");
  await page.keyboard.press("Space");
  await expect(keys).toHaveAttribute("aria-expanded", "true");
  expect(posted.length).toBe(1);
  // One still writes where one pressed, and the arrows go on from the card that was pressed last.
  await page.keyboard.press("ArrowRight");
  expect(await page.evaluate(() => document.activeElement.closest(".card").dataset.id)).toBe("d");
  await page.locator("#search").click();
  await page.keyboard.type("a b");
  await expect(page.locator("#search")).toHaveValue("a b");
  // Who goes to a button with Tab wants to press it by key.
  await keys.focus();
  await page.keyboard.press("Enter");
  await expect(keys).toHaveAttribute("aria-expanded", "false");
  expect(await active()).toBe("button");
});

test("without any picture the cards are low", async ({ page }) => {
  noPictures = true;
  await page.goto("/recordings/library");
  const film = card(page, "d").locator(".film");
  await expect.poll(async () => (await film.boundingBox()).height).toBeLessThan(70);
  noPictures = false;
  await expect(film.locator("img")).toBeVisible({ timeout: 8000 });
  expect((await film.boundingBox()).height).toBeGreaterThan(100);
});

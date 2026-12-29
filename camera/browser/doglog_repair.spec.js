// The part "In step?" of the DogLog page in a real browser, alone on a page of its own. This file answers in place of
// the camera program.

const { expect, test } = require("@playwright/test");
const fs = require("node:fs");
const http = require("node:http");
const path = require("node:path");

const root = path.join(__dirname, "../..");
const page_ = `<!DOCTYPE html><html lang="en"><title>DogLog</title><link rel="stylesheet" href="/static/tokens.css"><link rel="stylesheet" href="/static/page.css">
  <body style="overflow:auto"><div id="doglog-repair" style="padding:16px"></div><script type="module" src="/static/doglog_repair.js"></script>`;
let state, posted, refuse;

const server = http.createServer((request, response) => {
  const json = (code, what) => { response.writeHead(code, { "Content-Type": "application/json" }); response.end(JSON.stringify(what)); };
  if (request.method === "POST") {
    let body = "";
    request.on("data", piece => { body += piece; });
    request.on("end", () => { posted.push([path.basename(request.url), JSON.parse(body)]); if (refuse) json(409, { error: refuse }); else json(200, state); });
    return;
  }
  if (request.url === "/recordings/doglog/repair.json") return state ? json(200, state) : json(404, {});
  if (request.url === "/") { response.setHeader("Content-Type", "text/html"); return response.end(page_); }
  const name = path.basename(request.url);
  const file = ["camera/static", "look", "look/fonts"].map(folder => path.join(root, folder, name)).find(one => fs.existsSync(one));
  if (!file) { response.statusCode = 404; return response.end(); }
  response.setHeader("Content-Type", { ".js": "text/javascript", ".css": "text/css" }[path.extname(file)] || "application/octet-stream");
  response.end(fs.readFileSync(file));
});

test.use({ baseURL: "http://localhost:18796" });
test.beforeAll(() => new Promise(done => server.listen(18796, "127.0.0.1", done)));
test.afterAll(() => { server.close(); server.closeAllConnections(); });
test.beforeEach(() => {
  posted = [];
  refuse = "";
  state = {
    connected: true, busy: "", checked_at: "2026-12-29T20:00:00Z", push: { on: false, days: 0, sent: 0, waiting: 0 },
    report: {
      foreign: 2, findings: [
        { id: "add:galaxia/a/north.mp4:1", path: "galaxia/a/north.mp4", says: "DogLog does not list it.", fix: "Add it to DogLog's list." },
        { id: "send:a:2", recording: "a", says: "A file is missing.", fix: "Send what is missing again." },
        { id: "add:galaxia/b/north.mp4:4", path: "galaxia/b/north.mp4", says: "Somebody took it off DogLog's list.", fix: "Add it.", optional: true },
        { id: "offset:galaxia/a/south.mp4:3", path: "galaxia/a/south.mp4", says: "Somebody set it, so it stays." },
      ],
      rows: [
        { recording: "a", name: "<b>Robot</b> enabled", started: "2026-12-29T18:00:00Z", kept: true, state: "to mend", here_bytes: 5e8, wanted: 3, in_storage: 2, in_doglog: 1 },
        { name: "galaxia/2026-12-01/x", kept: false, state: "only in the cloud", here_bytes: 0, wanted: 0, in_storage: 2, in_doglog: 2 },
      ],
    },
  };
});

test("mends only what is ticked", async ({ page }) => {
  await page.goto("/");
  await expect(page.getByRole("checkbox")).toHaveCount(3);
  await expect(page.getByRole("checkbox").nth(2)).not.toBeChecked();
  await page.getByRole("checkbox").nth(1).uncheck();
  // The regular look must not bring the tick back.
  state = { ...state, checked_at: "2026-12-29T20:01:00Z" };
  await page.getByRole("button", { name: "Mend 1 chosen" }).click();
  await expect.poll(() => posted).toEqual([["repair", { ids: ["add:galaxia/a/north.mp4:1"] }]]);
  state = { ...state, repaired: { done: 0, asked: 0, changed: 1, failed: [{ id: "add:galaxia/a/north.mp4:1", why: "Invalid path." }] } };
  await expect(page.getByText("Not mended: galaxia/a/north.mp4. Invalid path.")).toBeVisible();
  await expect(page.getByRole("checkbox").nth(1)).not.toBeChecked();
});

test("chooses all when DogLog lists nothing any more", async ({ page }) => {
  state.report.note = "DogLog lists none of Galaxia's files.";
  await page.goto("/");
  await page.getByRole("button", { name: "Choose all" }).click();
  await expect(page.getByRole("checkbox").nth(2)).toBeChecked();
  await page.getByRole("button", { name: "Mend 3 chosen" }).click();
  await expect.poll(() => posted[0]?.[1].ids.length).toBe(3);
});

test("shows the recordings, and names as text", async ({ page }) => {
  await page.goto("/");
  await page.getByText("All 2 recordings").click();
  await expect(page.getByRole("row", { name: /<b>Robot<\/b> enabled.*2 of 3.*1 of 3.*to mend/ })).toBeVisible();
  await expect(page.getByRole("row", { name: /2026-12-01.*only in the cloud/ })).toBeVisible();
  await expect(page.getByText("2 other files")).toBeVisible();
});

test("sends older recordings and stops", async ({ page }) => {
  await page.goto("/");
  await page.getByRole("spinbutton").fill("7");
  state = { ...state, push: { on: true, days: 7, sent: 1, waiting: 4, now: "Robot enabled", why: "" } };
  await page.getByRole("button", { name: "Send older recordings" }).click();
  await expect(page.getByText("1 sent, 4 to go. Now: Robot enabled.")).toBeVisible();
  await page.getByRole("button", { name: "Stop sending older ones" }).click();
  await expect.poll(() => posted).toEqual([["push", { on: true, days: 7 }], ["push", { on: false }]]);
});

test("says why it is refused, and is not there on an older program", async ({ page }) => {
  refuse = "It is at work already.";
  await page.goto("/");
  await page.getByRole("button", { name: "Compare now" }).click();
  await expect(page.getByRole("alert")).toHaveText(refuse);
  state = { connected: false, problem: "DogLog is not connected on this computer yet.", busy: "", push: {} };
  await page.reload();
  await expect(page.getByRole("alert")).toHaveText(/not connected/);
  await expect(page.getByRole("button", { name: "Compare now" })).toBeDisabled();
  state = null;
  await page.reload();
  await expect(page.locator("#doglog-repair")).toBeHidden();
});

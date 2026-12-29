// The part of the DogLog page about the room in the cloud, in a real browser. The camera program does not run here; this
// file answers in its place, as in replay.spec.js.

const { expect, test } = require("@playwright/test");
const fs = require("node:fs");
const http = require("node:http");
const path = require("node:path");

const root = path.join(__dirname, "../..");
const types = { ".js": "text/javascript", ".css": "text/css" };
const GB = 1e9;
let told, posted, refuse;

const usual = () => ({
  size: "smaller", budget_gb: 9, only_kept: false, kinds: ["match", "enable", "hand"], connected: true, limit: 9 * GB, used: 7.2 * GB,
  kept: 1.4 * GB, logs: 0.1 * GB, other: 0.3 * GB, recordings: 212, only_there: 0, old_blur: 0, old_blur_lost: 0, evening_bytes: 1.3 * GB, measured: true,
  fit: 5, price: { now: 0, full: 0, free_gb: 10, per_gb: 0.0185, read: "29 December 2026", page: "https://developers.cloudflare.com/r2/pricing/" },
  here: [
    { id: "3", title: "Robot enabled", started: "2026-12-29T20:31:00Z", why: "It is on its way to DogLog." },
    { id: "2", title: "<b>Clip</b> of the climb", started: "2026-12-29T20:12:00Z", why: "Clips do not go to DogLog." },
    { id: "1", title: "Practice 4", started: "2026-12-12T18:02:00Z", why: "Its films left DogLog to make room for newer ones. Its log is still there." },
  ], more: 4,
});

const server = http.createServer((request, response) => {
  const json = (code, what) => { response.writeHead(code, { "Content-Type": "application/json" }); response.end(JSON.stringify(what)); };
  if (request.method === "POST") {
    let body = "";
    request.on("data", piece => { body += piece; });
    request.on("end", () => {
      const what = JSON.parse(body);
      posted.push([request.url, what]);
      if (request.url === "/doglog/room/blur") return json(200, { again: 2 });
      if (refuse && !what.sure) return json(409, refuse);
      Object.assign(told, what, { limit: what.budget_gb * GB });
      json(200, { ok: true });
    });
    return;
  }
  if (request.url === "/doglog/room.json") return told ? json(200, told) : json(500, {});
  if (request.url === "/") {
    response.setHeader("Content-Type", "text/html");
    return response.end(`<!DOCTYPE html><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>DogLog</title>
      <link rel="stylesheet" href="/static/tokens.css"><style>body { background: var(--bg); color: var(--text); font: 15px/1.45 var(--font); margin: 24px auto; padding: 0 16px; max-width: 760px }
      button, input { font: inherit; color: inherit; background: var(--panel-2); border: 1px solid var(--line-2); border-radius: 10px; padding: 7px 14px }
      button.main { background: var(--brand-fill); color: #fff } a { color: var(--brand-text) }</style>
      <div id="doglog-room"></div><script type="module" src="/static/doglog_room.js"></script>`);
  }
  const name = path.basename(request.url);
  const file = [`camera/static/${name}`, `look/${name}`, `look/fonts/${name}`].map(one => path.join(root, one)).find(one => fs.existsSync(one));
  if (!file) { response.statusCode = 404; return response.end(); }
  response.setHeader("Content-Type", types[path.extname(file)] || "application/octet-stream");
  response.end(fs.readFileSync(file));
});

test.beforeAll(async () => { await new Promise(done => server.listen(0, "127.0.0.1", done)); });
test.afterAll(() => server.close());
test.beforeEach(async ({ page }) => {
  told = usual(); posted = []; refuse = null;
  page.on("pageerror", problem => { throw problem; });
});
const open = page => page.goto(`http://127.0.0.1:${server.address().port}/`);
const room = page => page.locator("#doglog-room");

test("says how full it is, what it costs and what is only here", async ({ page }) => {
  await open(page);
  await expect(room(page)).toContainText("7.2 GB of 9.0 GB");
  await expect(room(page)).toContainText("films of 212 recordings in the cloud");
  await expect(room(page)).toContainText("Free");
  await expect(room(page)).toContainText("About 5 evenings fit at a time: your last evenings took up to 1.3 GB each. Cloudflare asks nothing for that.");
  await expect(room(page)).toContainText("0.3 GB is not from Galaxia. It counts, and Galaxia never touches it.");
  await expect(room(page).locator("li")).toHaveCount(3);
  await expect(room(page)).toContainText("<b>Clip</b> of the climb");
  await expect(room(page)).toContainText("And 4 older.");
  await expect(page.getByLabel("Clips")).not.toBeChecked();
  if (process.env.PICTURES) await page.screenshot({ path: path.join(process.env.PICTURES, "room.png"), fullPage: true });
});

test("more room says its price before it is saved", async ({ page }) => {
  await open(page);
  await page.getByLabel("Most room to use, in GB").fill("50");
  await expect(room(page)).toContainText("About 37 evenings fit at a time");
  await expect(room(page)).toContainText("Full, it costs $0.74 a month at Cloudflare.");
  await page.getByLabel("Clips").check();
  await page.getByText("As recorded", { exact: false }).first().click();
  await expect(room(page)).toContainText("Save to see how many evenings fit.");
  await page.getByRole("button", { name: "Save" }).click();
  await expect(room(page)).toContainText("Saved. It holds for what is sent from now on.");
  expect(posted).toEqual([["/doglog/room", { size: "whole", budget_gb: 50, only_kept: false, kinds: ["match", "enable", "hand", "clip"], sure: false }]]);
});

test("asks before films leave the cloud", async ({ page }) => {
  refuse = { error: "Films would leave the cloud.", leaving: 40, only_there: 3 };
  await open(page);
  await page.getByLabel("Most room to use, in GB").fill("5");
  await page.getByRole("button", { name: "Save" }).click();
  await expect(room(page)).toContainText("The films of 40 recordings would leave the cloud, the oldest first. Those of 3 are not on this computer any more, so they would be gone for good.");
  if (process.env.PICTURES) await page.screenshot({ path: path.join(process.env.PICTURES, "leaving.png"), fullPage: true });
  await page.getByRole("button", { name: "Leave it as it was" }).click();
  await expect(page.getByLabel("Most room to use, in GB")).toHaveValue("9");
  expect(posted).toHaveLength(1);
  await page.getByLabel("Most room to use, in GB").fill("5");
  await page.getByRole("button", { name: "Save" }).click();
  await page.getByRole("button", { name: "Let them leave" }).click();
  await expect(room(page)).toContainText("Saved. The films are leaving now.");
  expect(posted.at(-1)[1].sure).toBe(true);
});

test("offers to send again what has not the blur that is chosen now", async ({ page }) => {
  Object.assign(told, { old_blur: 3, old_blur_lost: 1 });
  await open(page);
  await expect(room(page)).toContainText("The films of 3 recordings in the cloud do not have the blur that is chosen now.");
  await expect(room(page)).toContainText("The films of 1 are not on this computer any more and cannot be sent again");
  if (process.env.PICTURES) await page.screenshot({ path: path.join(process.env.PICTURES, "blur.png"), fullPage: true });
  await page.getByRole("button", { name: "Send them again with the blur" }).click();
  await expect(room(page)).toContainText("2 recordings will be sent again.");
  expect(posted).toEqual([["/doglog/room/blur", {}]]);
});

test("without a storage nothing is promised, and it fits a phone", async ({ page }) => {
  Object.assign(told, { connected: false, used: 0, kept: 0, logs: 0, other: 0, recordings: 0, here: [], more: 0, measured: false, evening_bytes: 1.5 * GB });
  delete told.price;
  await page.setViewportSize({ width: 390, height: 844 });
  await open(page);
  await expect(room(page)).toContainText("No storage is connected yet, so every film is only on this computer.");
  await expect(room(page)).toContainText("About 6 evenings fit at a time: one with three cameras and 45 minutes of film takes up to 1.5 GB each.");
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
});

test("says when the program does not answer", async ({ page }) => {
  told = null;
  await open(page);
  await expect(room(page)).toContainText("The camera program does not answer.");
});

// The button "Open in DogLog Studio" and the strip that follows Studio, in a page of their own. This file answers in place
// of the camera program.

const { expect, test } = require("@playwright/test");
const fs = require("node:fs");
const http = require("node:http");
const path = require("node:path");

let command, answers, cursor, posted, asked;

const server = http.createServer((request, response) => {
  const json = (what, status = 200) => { response.writeHead(status, { "Content-Type": "application/json" }); response.end(JSON.stringify(what)); };
  if (request.method === "POST") {
    let body = "";
    request.on("data", piece => { body += piece; });
    request.on("end", () => { posted.push([request.url, JSON.parse(body)]); setTimeout(() => json(answers.shift()), 100); });
  } else if (request.url === "/recordings/studio.json") {
    if (command === null) json({}, 404); else json({ command });
  } else if (request.url === "/recordings/studio/cursor") {
    asked++;
    json(cursor());
  } else if (request.url === "/recordings/studio.js" || request.url === "/tokens.css") {
    const file = request.url === "/tokens.css" ? "look/tokens.css" : "camera/studio_open.js";
    response.setHeader("Content-Type", file.endsWith("css") ? "text/css" : "text/javascript");
    response.end(fs.readFileSync(path.join(__dirname, "../..", file)));
  } else {
    response.setHeader("Content-Type", "text/html");
    response.end(`<!DOCTYPE html><title>Page</title><link rel="stylesheet" href="/tokens.css"><input id="other">
      <script type="module" src="/recordings/studio.js"></script>
      <p><studio-button recording="first"></studio-button><p><studio-follow></studio-follow><script>
      document.querySelector("studio-button").at = () => 72.5;
      const viewer = window.viewer = { id: "first", at: 0, playing: false, done: [], open(id, { at }) { this.id = id; this.at = at; this.done.push("open " + id); },
        seek(at) { this.at = at; this.done.push("seek"); }, play() { this.playing = true; }, pause() { this.playing = false; } };
      setInterval(() => { if (viewer.playing) viewer.at += .05; }, 50);
      document.querySelector("studio-follow").viewer = viewer;</script>`);
  }
});

test.use({ baseURL: "http://localhost:18799" });
test.beforeAll(() => new Promise(done => server.listen(18799, "127.0.0.1", done)));
test.afterAll(() => { server.close(); server.closeAllConnections(); });
test.beforeEach(({ page }) => {
  [command, answers, posted, asked, cursor] = [true, [], [], 0, () => ({ why: "Nothing" })];
  page.on("pageerror", problem => { throw problem; });
});

const open = page => page.getByRole("button", { name: "Open in DogLog Studio" });
const follow = page => page.getByRole("button", { name: "Follow Studio" });

test("one press opens the recording at the second one is looking at", async ({ page }) => {
  answers = [{ opened: true, moved: true, about: true }, { opened: true, moved: false, why: "Another log is on top" }];
  await page.goto("/");
  await page.locator("#other").focus();
  await open(page).click();
  await expect(open(page)).toBeDisabled();
  await expect(page.locator("studio-button")).toContainText("Open in Studio at about 1:12.");
  expect(posted).toEqual([["/recordings/studio", { recording: "first", at: 72.5 }]]);
  await expect(page.locator("#other")).toBeFocused();
  // The Driver Station's keys do not press it.
  await open(page).focus();
  await page.keyboard.press("Space");
  await page.keyboard.press("Enter");
  expect(posted).toHaveLength(1);
  await open(page).click();
  await expect(page.locator("studio-button")).toContainText("Another log is on top");
  await page.evaluate(() => document.querySelector("studio-button").setAttribute("recording", ""));
  await expect(open(page)).toBeDisabled();
  await expect(page.locator("studio-button")).not.toContainText("Another");
});

test("without Studio here the browser's link opens", async ({ page, context }) => {
  command = false;
  answers = [{ opened: false, link: "http://localhost:18799/runs/abc", why: "It opens in the browser" }];
  await page.goto("/");
  const other = context.waitForEvent("page");
  await open(page).click();
  expect((await other).url()).toContain("/runs/abc");
  await expect(page.getByRole("link", { name: "Open it in the browser" })).toHaveAttribute("rel", "noopener noreferrer");
  await expect(follow(page)).toBeHidden();
});

test("an older camera program shows nothing", async ({ page }) => {
  command = null;
  await page.goto("/");
  await page.waitForTimeout(300);
  await expect(open(page)).toBeHidden();
  await expect(follow(page)).toBeHidden();
});

test("the films follow Studio, and nobody asks when it is off", async ({ page }) => {
  let began = Date.now(), place = () => 20;
  cursor = () => ({ recording: "second", at: place(), about: false });
  await page.goto("/");
  await page.waitForTimeout(1200);
  expect(asked).toBe(0);
  await follow(page).click();
  const viewer = () => page.evaluate(() => ({ id: window.viewer.id, at: window.viewer.at, playing: window.viewer.playing }));
  await expect.poll(viewer).toEqual({ id: "second", at: 20, playing: false });
  began = Date.now();
  place = () => 20 + (Date.now() - began) / 1000;
  await expect.poll(async () => (await viewer()).playing).toBe(true);
  await page.waitForTimeout(2500);
  expect(Math.abs((await viewer()).at - place())).toBeLessThan(.6);
  place = () => 5;
  await expect.poll(viewer).toEqual({ id: "second", at: 5, playing: false });
  const count = asked, from = Date.now();
  await page.waitForTimeout(3000);
  expect(asked - count).toBeLessThanOrEqual(Math.ceil((Date.now() - from) / 1000) + 1);
  await follow(page).click();
  await page.waitForTimeout(200);
  const last = asked;
  await page.waitForTimeout(1500);
  expect(asked).toBe(last);
});

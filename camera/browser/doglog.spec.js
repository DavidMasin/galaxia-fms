// The page "DogLog" in a real browser, from nothing set up to a recording that did not arrive. The camera program does not
// run here; this file answers in its place, as in replay.spec.js. What the program itself does is in doglog_page_test.go.

const { expect, test } = require("@playwright/test");
const fs = require("node:fs");
const http = require("node:http");
const path = require("node:path");

const root = path.join(__dirname, "../..");
const types = { ".js": "text/javascript", ".css": "text/css", ".html": "text/html", ".woff2": "font/woff2" };
const places = { "/doglog": "camera/doglog_page.html", "/doglog/page.js": "camera/doglog_page.js" };
const account = "0123456789abcdef0123456789abcdef", secret = "ab".repeat(32);
const titles = { reach: "The storage answers", cors: "Studio's website may use the bucket", open: "The token opens the bucket",
  write: "A small file goes there", key: "Studio has put DogLog's key into the bucket", cloud: "DogLog's Cloud knows the key",
  run: "A test run goes to DogLog" };
let state, recordings, blur, posted, refuse;

const checked = faults => {
  let ended = false;
  const steps = Object.entries(titles).map(([id, title]) => {
    if (ended) return { id, title, state: "waiting" };
    ended = faults[id]?.state === "failed";
    return { id, title, state: "ok", ...faults[id] };
  });
  return { running: false, ok: !ended, steps };
};
let nextCheck;

const server = http.createServer((request, response) => {
  const address = decodeURIComponent(request.url.split("?")[0]);
  const json = (what, code = 200) => {
    response.writeHead(code, { "Content-Type": "application/json" });
    response.end(JSON.stringify(what));
  };
  if (request.method === "POST") {
    let body = "";
    request.on("data", piece => { body += piece; });
    request.on("end", () => {
      const what = JSON.parse(body), { settings } = state;
      posted.push([address, what]);
      if (refuse) return json({ error: refuse }, 409);
      if (address === "/doglog/storage") {
        settings.storage = { kind: "s3", endpoint: `https://${what.account}.r2.cloudflarestorage.com`, bucket: what.bucket, root: what.root };
        Object.assign(state, { credentials: true, storage_name: `Cloudflare R2, bucket ${what.bucket}` });
      } else if (address === "/doglog/check") {
        state.check = checked(nextCheck);
        if (state.check.ok) settings.checked_at = "2027-01-01T10:00:00Z";
      } else if (address === "/doglog/switch") {
        Object.assign(settings, what);
      } else if (address === "/doglog/details") {
        Object.assign(settings, what);
      } else if (address === "/doglog/forget") {
        Object.assign(state, empty());
      }
      json(address.startsWith("/doglog/") ? state : { ok: true });
    });
    return;
  }
  if (address === "/doglog.json") return json(state);
  if (address === "/recordings.json") return json(recordings);
  if (address === "/blur.json" && blur) return json(blur);
  if (address === "/cameras.json") return json({ cameras: [{ name: "field-pc" }, { name: "noas-laptop" }] });
  const file = places[address] ?? address.replace(/^\/static\//, "camera/static/");
  const full = [file, file.replace("camera/static/", "look/")].map(name => path.join(root, name)).find(name => fs.existsSync(name));
  if (!full || address === "/") { response.statusCode = 404; return response.end(); }
  response.setHeader("Content-Type", types[path.extname(full)] ?? "application/octet-stream");
  response.end(fs.readFileSync(full));
});

const empty = () => ({ can: true, settings: { on: false, paused: false, storage: { kind: "" } }, credentials: false, storage_name: "",
  check: { running: false, ok: false, steps: null } });

let address, problems;
test.beforeAll(async () => {
  await new Promise(done => server.listen(0, "127.0.0.1", done));
  address = `http://localhost:${server.address().port}/doglog`;
});
test.afterAll(() => server.close());
test.beforeEach(({ page }) => {
  state = empty();
  recordings = { recordings: [] };
  blur = null;
  posted = [];
  refuse = "";
  nextCheck = {};
  problems = [];
  page.on("pageerror", problem => problems.push(problem.message));
});
test.afterEach(() => expect(problems).toEqual([]));

test("from nothing to sending", async ({ page }) => {
  await page.goto(address);
  await expect(page.getByRole("heading", { name: "Not set up" })).toBeVisible();
  await expect(page.locator("#step-team")).toHaveClass(/next/);
  await expect(page.locator("#check")).toBeDisabled();
  await expect(page.locator("#on")).toBeDisabled();

  // The bucket and its token are good, and Studio is not connected yet: that is the next thing to do.
  nextCheck = { key: { state: "failed", says: "DogLog's key is not in the bucket yet.", fix: "Open Studio as an admin." } };
  await page.getByLabel("Account ID").fill(account);
  await page.getByLabel("Bucket", { exact: true }).fill("robot-logs");
  await page.getByLabel("Access Key ID", { exact: true }).fill(account);
  await page.getByLabel("Secret Access Key").fill(secret);
  await page.getByRole("button", { name: "Save and check" }).click();
  await expect(page.locator("#step-token")).toHaveClass(/done/);
  await expect(page.locator("#step-cors")).toHaveClass(/done/);
  await expect(page.locator("#step-studio")).toHaveClass(/next/);
  await expect(page.locator("#step-studio .fault")).toContainText("Open Studio as an admin.");
  await expect(page.locator("#studio-r2")).toContainText(account);
  await expect(page.locator("#studio-r2")).toContainText("robot-logs");
  await expect(page.getByLabel("Secret Access Key")).toHaveValue("");
  expect(posted.map(([where]) => where)).toEqual(["/doglog/storage", "/doglog/check"]);
  expect(posted[0][1]).toEqual({ account, bucket: "robot-logs", root: "", access_key_id: account, secret_access_key: secret });

  nextCheck = {};
  await page.getByRole("button", { name: "Check everything" }).click();
  await expect(page.locator("#step-on")).toHaveClass(/next/);
  await expect(page.locator(".fault")).toHaveCount(0);

  // What DogLog sees is there to read, and to change, before anything goes up.
  await page.getByLabel("Camera noas-laptop").fill("Stands");
  await page.getByLabel("Team number").fill("5987");
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await expect(page.getByText("Saved.")).toBeVisible();
  expect(posted.at(-1)).toEqual(["/doglog/details", { team: 5987, event: "", notes: false, camera_names: { "field-pc": "", "noas-laptop": "Stands" } }]);

  // A program without the part that sends says so, and does not say that all is there.
  await page.getByRole("button", { name: "Send recordings to DogLog" }).click();
  await expect(page.getByRole("heading", { name: "This version cannot send yet" })).toBeVisible();
  await expect(page.locator("#watch")).toBeHidden();
  recordings.doglog = { connected: true, paused: false, waiting: 0, problem: "" };
  await expect(page.getByRole("heading", { name: "Everything is in DogLog" })).toBeVisible();
  await expect(page.locator("#steps")).toBeHidden();
});

test("what does not arrive, and a pause", async ({ page }) => {
  Object.assign(state.settings, { on: true, checked_at: "2027-01-01T10:00:00Z", storage: { kind: "s3", endpoint: "https://nas.example.com", bucket: "logs" } });
  Object.assign(state, { credentials: true, storage_name: "bucket logs" });
  recordings = { doglog: { connected: true, waiting: 1, problem: "" }, recordings: [
    { id: "2027-01-01 10-00-00 a", title: "<b>odd</b>", doglog: { state: "problem", problem: "The film is gone from this computer." } },
    { id: "b", doglog: { state: "waiting" } }, { id: "c", doglog: { state: "registered" } }, { id: "d" } ] };
  await page.goto(address);
  await expect(page.getByRole("heading", { name: "1 of the recordings did not arrive" })).toBeVisible();
  await expect(page.locator("#waiting li")).toHaveCount(2);
  await expect(page.locator("#waiting li").first()).toContainText("<b>odd</b> The film is gone from this computer.");
  await page.getByRole("button", { name: "Try again" }).click();
  await expect.poll(() => posted.at(-1)?.[0]).toBe("/recordings/2027-01-01 10-00-00 a/doglog");
  await page.getByRole("button", { name: "Pause" }).click();
  await expect(page.getByRole("heading", { name: "Paused" })).toBeVisible();
  await page.getByRole("button", { name: "Go on sending" }).click();
  await expect(page.getByRole("heading", { name: "Paused" })).toBeHidden();

  // A storage with an address of its own is another choice in Studio. Forgetting it asks once more.
  await page.getByText("How it is set up").click();
  await expect(page.locator("#studio-other")).toContainText("https://nas.example.com");
  await expect(page.locator("#studio-r2")).toBeHidden();
  await page.getByRole("button", { name: "Forget the storage and its token" }).click();
  expect(posted.some(([where]) => where === "/doglog/forget")).toBe(false);
  await page.getByRole("button", { name: "Yes, forget them" }).click();
  await expect(page.getByRole("heading", { name: "Not set up" })).toBeVisible();
});

test("says which films go blurred, and that faces are missed", async ({ page }) => {
  blur = { cameras: {} };
  await page.goto(address);
  await expect(page.locator("#blurred")).toHaveText("No camera is set to be blurred.");
  state.settings.camera_names = { "noas-laptop": "Stands" };
  blur = { cameras: { "noas-laptop": { faces: true, areas: [{}] }, "field-pc": { faces: false, areas: [] } } };
  await page.reload();
  await expect(page.locator("#blurred")).toHaveText("Blurred before they go: Stands (faces and chosen areas). "
    + "Films of other cameras go as they are. Some faces are missed: turned away, covered or very small.");
});

test("a refusal stays on the page, and what was typed too", async ({ page }) => {
  refuse = "The two are the wrong way round.";
  await page.goto(address);
  await page.getByLabel("Account ID").fill(account);
  await page.getByLabel("Secret Access Key").fill(secret);
  await page.getByRole("button", { name: "Save and check" }).click();
  await expect(page.getByRole("alert")).toHaveText(refuse);
  await expect(page.getByLabel("Account ID")).toHaveValue(account);
  await expect(page.getByLabel("Secret Access Key")).toHaveValue(secret);
  expect(posted).toHaveLength(1);
});

test("a version that cannot send, and a telephone's width", async ({ page }) => {
  state.can = false;
  await page.setViewportSize({ width: 390, height: 800 });
  await page.goto(address);
  await expect(page.getByRole("heading", { name: "This version cannot send to DogLog yet" })).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
});

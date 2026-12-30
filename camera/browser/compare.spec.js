// The page that compares one autonomous over the code versions, in a real browser with made-up runs. The camera program does
// not run here; this file answers in its place, as in replay.spec.js. The clock of the films is a small one of this test's,
// with the shape of the one in player.js, or none at all as in a version from before it.

const { expect, test } = require("@playwright/test");
const fs = require("node:fs");
const http = require("node:http");
const path = require("node:path");

const root = path.join(__dirname, "../..");
const types = { ".js": "text/javascript", ".css": "text/css", ".html": "text/html" };
const places = { "/recordings/compare": "camera/compare.html", "/recordings/compare.js": "camera/compare.js" };
let answer, posted, withClock, asked;

const CLOCK = `
export const covers = (film, at) => at >= film.starts + film.first && at <= film.starts + film.last;
export class FilmClock {
  constructor({ ontick }) { this.tick = ontick; this.at = 0; this.speed = 1; this.playing = false;
    setInterval(() => { if (this.playing) this.at = Math.min(this.at + 0.05 * this.speed, this.to); this.tick(this.at); }, 50); }
  load(films, from, to, at) { this.films = films; this.from = from; this.to = to; this.at = at; window.films = films; }
  seek(at) { this.at = at; this.tick(at); }
  play() { this.playing = true; } pause() { this.playing = false; } run(speed) { this.speed = speed; }
  step(direction) { this.seek(this.at + direction / 25); }
}`;

const run = (n, more) => ({
  id: `r${n}@0`, recording: `film ${n}`, started: `2027-01-05T18:0${n}:00Z`, evening: "2027-01-05", films: 1, kept: false, robot: `r${n}`,
  robot_at: 0, at: 3 + n / 10, seconds: 14 + n / 10, team: 5987, name: "Two piece", sure: "likely", why: "It was chosen on the dashboard.",
  worked: "", worked_by: "", battery: 12.5, code: {}, ...more,
});
const code = (key, runs, more) => ({
  key, known: true, words: key, project: "", version: key, branch: "main", changed: false, changedTold: true, built: "", message: "", note: "", runs, ...more });

function made() {
  return {
    autos: [{ key: "5987:Two piece", team: 5987, name: "Two piece", runs: 4, last: "" }, { key: "5987:", team: 5987, name: "", runs: 1, last: "" }],
    auto: "5987:Two piece", reading: 0, without: 0, older: 0, problem: "", break: null,
    codes: [
      code("not known", [run(4)], { known: false, version: "", branch: "" }),
      code("bbbb", [run(3)], { changed: true, built: "18:55", message: "<b>Tune</b> the arm", note: "Arm faster" }),
      code("aaaa", [run(1), run(2)]),
    ],
  };
}

const server = http.createServer((request, response) => {
  const address = new URL(request.url, "http://localhost"), file = decodeURIComponent(address.pathname);
  const json = what => { response.setHeader("Content-Type", "application/json"); response.end(JSON.stringify(what)); };
  if (request.method === "POST") {
    let body = "";
    request.on("data", piece => { body += piece; });
    request.on("end", () => {
      const { run: id, ...what } = JSON.parse(body);
      posted.push([file, id, what]);
      for (const { runs } of answer.codes) for (const one of runs) if (one.id === id) Object.assign(one, what, { worked_by: "here" });
      json({ ok: true });
    });
    return;
  }
  if (file === "/recordings/compare.json") return json(answer);
  if (file === "/recordings.json") {
    return json({ recordings: [1, 2, 3, 4].map(n => ({ id: `film ${n}`, seconds: 25, cameras: n === 4 ? [] : [
      { name: "tent", file: `/recordings/film ${n}/tent.mp4`, starts_at: -1, seconds: n === 3 ? 6 : 26 }] })) });
  }
  if (file === "/recordings/compare/curves.json") {
    const runs = address.searchParams.getAll("run"), name = address.searchParams.get("name") || "/Arm/Angle";
    asked.push([name, runs]);
    return json({ name, kind: "number", names: [{ name: "/Arm/Angle", kind: "number" }, { name: "/Arm/Speed", kind: "number" }], missing: 0, problem: "",
      curves: runs.map(run => ({ run, times: [-1, 5], values: [0, 10 * Number(run[1])], until: 15 })) });
  }
  if (file === "/static/player.js") { response.setHeader("Content-Type", "text/javascript"); return response.end(withClock ? CLOCK : "export {};"); }
  const name = path.basename(file);
  const found = [places[file], `camera/static/${name}`, `look/${name}`, `look/fonts/${name}`]
    .filter(Boolean).map(one => path.join(root, one)).find(one => name && fs.existsSync(one));
  if (!found) { response.statusCode = 404; return response.end("not here"); }
  response.setHeader("Content-Type", types[path.extname(found)] || "application/octet-stream");
  response.end(fs.readFileSync(found));
});

test.use({ baseURL: "http://localhost:18797", viewport: { width: 1366, height: 768 } });
test.beforeAll(() => new Promise(done => server.listen(18797, "127.0.0.1", done)));
test.afterAll(() => { server.close(); server.closeAllConnections(); });
test.beforeEach(({ page }) => {
  answer = made();
  posted = [];
  asked = [];
  withClock = true;
  page.on("pageerror", problem => { throw problem; });
});

const chosen = page => page.locator(".run[aria-pressed=true] .letter");
const cards = page => page.locator("#cards .card");

test("a box for each code, and the newest beside the last one with other code", async ({ page }) => {
  await page.goto("/recordings/compare");
  await expect(page.locator(".code h2")).toHaveText(["Not known which code", "bbbb on main", "aaaa on main"]);
  await expect(page.locator(".code").nth(1)).toContainText("Changes not committed");
  await expect(page.locator(".code").nth(1)).toContainText("<b>Tune</b> the arm");
  await expect(chosen(page)).toHaveText(["B", "A"]);
  await expect(cards(page)).toHaveCount(2);
  await expect(page.locator("#legend")).toContainText("2 other runs");
  await expect(page.locator("#broke")).toBeDisabled();
});

test("a program that does not tell its changes is not taken for the same", async ({ page }) => {
  answer.codes = [code("one", [run(3)], { changedTold: false, built: "18:46" }), code("two", [run(1), run(2)], { known: false, changedTold: false })];
  await page.goto("/recordings/compare");
  await expect(page.locator(".code").nth(0)).toContainText("Built 18:46. The program does not say whether it had changes");
  await expect(page.locator(".code").nth(1)).toContainText("These runs can have different code.");
  await expect(page.locator(".tag")).toHaveCount(0);
});

test("the films and the curves begin with autonomous", async ({ page }) => {
  await page.goto("/recordings/compare?run=r1@0&run=r3@0");
  await expect(page.locator("#films video")).toHaveCount(2);
  // Autonomous began 3.1 and 3.3 seconds into the recordings, and the films a second before those.
  const starts = await page.evaluate(() => window.films.map(film => Math.round(film.starts * 10) / 10));
  expect(starts).toEqual([-4.1, -4.3]);
  expect(await page.evaluate(() => window.films[0].video.src)).toContain("/recordings/grid/film/film%201/tent.mp4");
  const plot = page.locator("#plot");
  await plot.focus();
  for (let i = 0; i < 6; i++) await page.keyboard.press("ArrowRight");
  await expect(page.locator("#time")).toHaveText("6.0 s of autonomous");
  await expect(page.locator("#cards .value")).toHaveText(["10", "30"]);
  await expect(page.locator("figure .gap").nth(0)).toBeHidden();
  await expect(page.locator("figure .gap").nth(1)).toContainText("No film after"); // That camera stopped.
  // The space bar is the Driver Station's.
  await page.keyboard.press(" ");
  await page.waitForTimeout(300);
  await expect(page.locator("#play")).toHaveText("Play");
  await page.keyboard.press("k");
  await expect(page.locator("#play")).toHaveText("Pause");
});

test("up to three runs, in the order they were made", async ({ page }) => {
  await page.goto("/recordings/compare?run=r2@0");
  await expect(chosen(page)).toHaveText(["A"]);
  await page.locator(".run").nth(1).click();
  await page.locator(".run").nth(3).click();
  await expect(chosen(page)).toHaveText(["C", "B", "A"]);
  await page.locator(".run").nth(0).click();
  await expect(chosen(page)).toHaveCount(3);
  await expect(page).toHaveURL(/run=r1%400&run=r3%400&run=r4%400/);
});

test("somebody says what worked, and one press finds what broke it", async ({ page }) => {
  await page.goto("/recordings/compare?run=r1@0&run=r4@0");
  await cards(page).nth(0).getByRole("button", { name: /^Worked/ }).click();
  await expect(cards(page).nth(0).getByRole("button", { name: /^Worked/ })).toHaveAttribute("aria-pressed", "true");
  answer.break = { good: "r1@0", bad: "r3@0", unmarked: ["r2@0"], works_again: false, same: "no", words: ["It worked with aaaa. It did not with bbbb."],
    codes: [{ at: "2027-01-05T18:02:30Z", words: "bbbb on main", message: "<i>Tune</i>", note: "Arm faster" }] };
  await cards(page).nth(1).getByRole("button", { name: "Did not work" }).click();
  expect(posted).toEqual([["/recordings/compare/mark", "r1@0", { worked: "yes" }], ["/recordings/compare/mark", "r4@0", { worked: "no" }]]);
  await expect(page.locator("#broke")).toBeEnabled();
  await page.locator("#broke").click();
  await expect(page.locator("#found")).toContainText("It did not with bbbb.");
  await expect(page.locator("#found li")).toContainText("<i>Tune</i>. Arm faster");
  await expect(page).toHaveURL(/run=r1%400&run=r3%400$/);
  await page.getByRole("button", { name: "Look at it" }).click();
  await expect(cards(page)).toHaveCount(3);
});

test("a person says which autonomous it was", async ({ page }) => {
  await page.goto("/recordings/compare?run=r1@0");
  await expect(cards(page)).toContainText("Two piece (likely)");
  await page.getByRole("button", { name: "Another one?" }).click();
  await page.getByLabel("Which autonomous it was").fill("Three piece");
  await page.getByRole("button", { name: "Save" }).click();
  await expect.poll(() => posted).toEqual([["/recordings/compare/mark", "r1@0", { name: "Three piece" }]]);
});

test("another value stays the next time", async ({ page }) => {
  await page.goto("/recordings/compare");
  await expect(page.locator("#value")).toHaveValue("/Arm/Angle");
  await page.locator("#value").fill("/Arm/Speed");
  await page.locator("#value").press("Enter");
  await expect.poll(() => asked.at(-1)[0]).toBe("/Arm/Speed");
  await page.reload();
  await expect(page.locator("#value")).toHaveValue("/Arm/Speed");
});

test("without the clock two runs are shown by the replay page", async ({ page }) => {
  withClock = false;
  await page.goto("/recordings/compare?run=r1@0&run=r3@0");
  await expect(page.locator("#films iframe")).toHaveAttribute("src", /review\?id=film\+1&at=3\.1&with=film\+3/);
  await expect(page.locator("#play")).toBeHidden();
  await page.locator("#plot").press("ArrowRight");
  await expect(page.locator("#time")).toHaveText("1.0 s of autonomous");
});

test("nothing recorded, and an autonomous without films", async ({ page }) => {
  answer = { ...made(), autos: [], auto: "", codes: [], without: 3 };
  await page.goto("/recordings/compare");
  await expect(page.locator("#empty")).toContainText("No autonomous has been recorded yet");
  await expect(page.locator("#empty")).toContainText("3 recordings have nothing from the robot");
  answer = made();
  answer.codes = answer.codes.slice(0, 1);
  await expect(page.locator("#films")).toHaveText("No camera filmed these. The robot's values are below.", { timeout: 9000 });
});

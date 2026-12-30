// The small pictures of films, on the real camera program: made by themselves, shown at any moment, and there also
// beside as many open films as a browser has connections.

const { expect, test } = require("@playwright/test");
const { execFileSync } = require("node:child_process");
const fs = require("node:fs");
const path = require("node:path");
const { Stack } = require("./stack");

const stack = new Stack();
let id;

const list = async () => (await fetch(`${stack.address}/recordings.json`)).json();
const post = (what, body = {}) => fetch(`${stack.address}/recordings/${what}`,
  { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });

test.beforeAll(async () => {
  test.setTimeout(180_000);
  await stack.start();
  // All three cameras are there, and have been for some seconds.
  await expect.poll(async () => {
    const { cameras = [] } = await fetch(`${stack.address}/cameras.json`).then(answer => answer.json(), () => ({}));
    return cameras.length;
  }, { timeout: 60_000 }).toBeGreaterThanOrEqual(3);
  await expect.poll(async () => (await post("start", { name: "Drive" })).status, { timeout: 60_000 }).toBe(200);
  await new Promise(done => setTimeout(done, 6000));
  await post("stop");
  await expect.poll(async () => (await list()).recordings[0].going_on).toBe(false);
  id = (await list()).recordings[0].id;
});
test.afterAll(() => stack.stop());

test("small pictures come by themselves, and show the moment that is asked for", async ({ page }) => {
  await expect.poll(async () => (await fetch(`${stack.address}/recordings/${encodeURIComponent(id)}/thumb.jpg`)).status).toBe(200);
  await page.goto(`${stack.address}/recordings/review?id=${encodeURIComponent(id)}`);
  const seen = await page.evaluate(async id => {
    const { previews } = await import("/recordings/preview.js");
    const small = await previews(id), film = small.films[0], camera = film.camera;
    const box = document.createElement("div");
    box.style.width = "320px";
    document.body.append(box);
    const at = film.starts_at + film.times[1] + 0.1;
    const shown = small.show(box, camera, at);
    const each = film.pictures[0][1], here = small.step(camera, at, 0);
    return {
      state: small.state, shown, high: box.clientHeight, position: box.style.backgroundPosition, columns: film.columns,
      forward: (small.step(camera, here, 1) - here) / each, back: (small.step(camera, here, -1) - here) / each,
      whole: small.whole(camera, at) - film.starts_at - film.whole[1], each,
      before: small.step(camera, film.starts_at, -1), outside: small.show(box, camera, 1e6), none: box.style.backgroundImage,
      nobody: small.whole("no such camera", at), missing: (await previews("no such recording")).show(box, camera, at),
    };
  }, id);
  expect(seen).toMatchObject({ state: "ready", shown: true, high: 180, before: null, outside: false, none: "", nobody: null, missing: false });
  expect(seen.position).toBe(`${100 / (seen.columns - 1)}% 0%`.replace(/\d+\.\d+/, number => String(+Number(number).toPrecision(6))));
  expect(seen.forward).toBeCloseTo(1, 3);
  expect(seen.back).toBeCloseTo(-1, 3);
  expect(seen.whole).toBeCloseTo(seen.each / 2, 3);
});

test("something else loads beside six open films", async ({ page }) => {
  // Films of some minutes: a short one is read to its end, and holds no connection then.
  const folder = path.join(stack.folder, fs.readdirSync(stack.folder, { recursive: true }).find(name => path.basename(name) === id)), long = path.join(stack.folder, "long.mp4");
  for (const film of fs.readdirSync(folder).filter(name => name.endsWith(".mp4"))) {
    execFileSync("ffmpeg", ["-v", "error", "-y", "-stream_loop", "60", "-i", path.join(folder, film), "-c", "copy",
      "-movflags", "+faststart", long]);
    fs.copyFileSync(long, path.join(folder, film));
  }
  await page.goto(`${stack.address}/recordings/preview.js`);  // An empty page of the same address.
  const answered = await page.evaluate(async id => {
    const { films } = await (await fetch(`/recordings/${encodeURIComponent(id)}/strip`)).json();
    await Promise.all(Array.from({ length: 6 }, (_, i) => new Promise(done => {
      const video = document.createElement("video");
      Object.assign(video, { muted: true, preload: "auto", oncanplay: done, src: `${films[i % films.length].file}?${i}` });
      document.body.append(video);
    })));
    return Promise.race([fetch("/recordings.json").then(answer => answer.ok), new Promise(done => setTimeout(done, 8000, "late"))]);
  }, id);
  expect(answered).toBe(true);
});

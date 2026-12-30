// The page that OBS shows on the live stream: what somebody chose to blur is never seen there, not even for a moment.

const { expect, test } = require("@playwright/test");
const { Stack } = require("./stack");

let stack;
test.beforeAll(async () => { stack = new Stack(); await stack.start(); });
test.afterAll(() => stack.stop());

const look = page => page.evaluate(() => {
  const place = document.querySelector("body > div"), video = place.querySelector("video");
  return { seen: getComputedStyle(place).visibility !== "hidden", playing: !video.hidden && video.videoWidth > 0,
    place: place.getBoundingClientRect().toJSON(), video: { width: video.videoWidth, height: video.videoHeight },
    covers: [...place.querySelectorAll("canvas")].map(canvas => ({ ...canvas.getBoundingClientRect().toJSON(),
      blocks: Math.max(canvas.width, canvas.height), drawn: canvas.getContext("2d").getImageData(0, 0, 1, 1).data[3] === 255 })) };
});

test("areas are covered, wherever the picture lies in the page, and nothing is seen before", async ({ page }) => {
  let answer = { status: 500, body: "" };
  await page.route("**/blur.json", route => route.fulfill({ contentType: "application/json", ...answer }));
  await page.setViewportSize({ width: 600, height: 600 });
  await page.goto(`${stack.address}/view/demo-1`);
  await expect.poll(async () => (await look(page)).playing, { timeout: 30_000 }).toBe(true);
  expect((await look(page)).seen).toBe(false);

  const areas = [{ x: .4, y: .1, width: .2, height: .3 }, { x: .5, y: .5, width: .1, height: .1 }];
  answer = { status: 200, body: JSON.stringify({ cameras: { "demo-1": { areas }, "demo-2": { areas: [areas[0]] } } }) };
  await expect.poll(async () => (await look(page)).seen).toBe(true);
  for (const fit of ["cover", "contain"]) {
    await page.evaluate(fit => document.body.style.setProperty("--fit", fit), fit);
    await page.waitForTimeout(200);
    const now = await look(page), scale = Math[fit === "cover" ? "max" : "min"](600 / now.video.width, 600 / now.video.height);
    expect(now.covers).toHaveLength(2);
    now.covers.forEach((cover, i) => {
      const left = 300 + (areas[i].x - .5) * now.video.width * scale, top = 300 + (areas[i].y - .5) * now.video.height * scale;
      expect(Math.abs(cover.left - left)).toBeLessThan(2);
      expect(Math.abs(cover.top - top)).toBeLessThan(2);
      expect(Math.abs(cover.right - left - areas[i].width * now.video.width * scale)).toBeLessThan(2);
      expect(cover.blocks).toBeLessThanOrEqual(8);
      expect(cover.drawn).toBe(true);
    });
  }
  answer = { status: 500, body: "" };
  await page.waitForTimeout(1500);
  expect((await look(page)).covers).toHaveLength(2);
  answer = { status: 200, body: JSON.stringify({ cameras: {} }) };
  await expect.poll(async () => (await look(page)).covers.length).toBe(0);
});

test("a camera program that cannot blur shows its pictures", async ({ page }) => {
  await page.route("**/blur.json", route => route.fulfill({ status: 404 }));
  await page.goto(`${stack.address}/view/demo-1`);
  await expect.poll(async () => { const now = await look(page); return now.playing && now.seen; }, { timeout: 30_000 }).toBe(true);
});

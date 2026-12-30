// The page where somebody chooses what is blurred in the recordings, and what comes of it in a film.

const { expect, test } = require("@playwright/test");
const { Stack } = require("./stack.js");

const stack = new Stack();
const json = async path => (await fetch(stack.address + path)).json();
const post = (path, body) => fetch(stack.address + path, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });

test.beforeAll(async () => {
  test.setTimeout(300_000);
  await stack.start();
  await expect(async () => expect((await json("/cameras.json")).cameras.filter(camera => camera.live).length).toBe(3)).toPass({ timeout: 60_000 });
});
test.afterAll(() => stack.stop());

test("an area is drawn, moved, saved, and in the film", async ({ page }) => {
  test.setTimeout(90_000);
  const errors = [];
  page.on("pageerror", error => errors.push(error));
  await page.goto(stack.address + "/blur?camera=demo-1");
  const picture = page.locator("#picture");
  await expect(picture.locator("img")).toBeVisible({ timeout: 15_000 });
  const box = await picture.boundingBox();
  const at = (x, y) => [box.x + box.width * x, box.y + box.height * y];
  await page.mouse.move(...at(.5, .5));
  await page.mouse.down();
  await page.mouse.move(...at(.8, .9), { steps: 4 });
  await page.mouse.up();
  await expect(page.locator("#saved")).toHaveText("Saved");
  let { areas } = (await json("/blur.json")).cameras["demo-1"];
  expect(areas).toHaveLength(1);
  expect(areas[0].x).toBeCloseTo(.5, 1);
  expect(areas[0].width).toBeCloseTo(.3, 1);

  await page.mouse.move(...at(.6, .7));  // Inside of it: moves it.
  await page.mouse.down();
  await page.mouse.move(...at(.5, .6), { steps: 4 });
  await page.mouse.up();
  await expect.poll(async () => (await json("/blur.json")).cameras["demo-1"].areas[0].x).toBeCloseTo(.4, 1);
  await expect(page.locator("#cameras button[aria-pressed=true]")).toContainText("1 area");

  // The question about the livestream comes with the faces, and starts at no.
  await expect(page.locator("#live-row")).toBeHidden();
  await page.locator("#faces").check();
  await expect(page.locator("#live-row")).toBeVisible();
  await expect(page.locator("#found")).toContainText("no face found", { timeout: 15_000 });
  await expect.poll(async () => (await json("/blur.json")).cameras["demo-1"]).toMatchObject({ faces: true, faces_live: false });

  // Another camera has its own.
  await page.locator("#cameras button").nth(1).click();
  await expect(page.locator(".area")).toHaveCount(0);
  await expect(page.locator("#faces")).not.toBeChecked();

  expect((await post("/recordings/start", { name: "Blur" })).status).toBe(200);
  await page.waitForTimeout(3000);
  await post("/recordings/stop", {});
  await expect.poll(async () => (await json("/recordings.json")).recordings[0].cameras.find(camera => camera.name === "demo-1").blur?.state,
    { timeout: 40_000 }).toBe("ready");
  const cameras = (await json("/recordings.json")).recordings[0].cameras;
  expect(cameras.find(camera => camera.name === "demo-2").blur).toBeUndefined();
  // Sharp edges are everywhere in the test picture, but not in the area.
  const film = cameras.find(camera => camera.name === "demo-1").file;
  const area = (await json("/blur.json")).cameras["demo-1"].areas[0];
  const edges = address => page.evaluate(async ({ address, area }) => {
    const video = Object.assign(document.createElement("video"), { muted: true, src: address });
    await new Promise(done => { video.onloadeddata = done; video.currentTime = 1; });
    await new Promise(done => { if (!video.seeking) done(); else video.onseeked = done; });
    const canvas = Object.assign(document.createElement("canvas"), { width: video.videoWidth, height: video.videoHeight });
    const context = canvas.getContext("2d");
    context.drawImage(video, 0, 0);
    const { data, width } = context.getImageData(area.x * canvas.width + 8, area.y * canvas.height + 8, area.width * canvas.width - 16, area.height * canvas.height - 16);
    let most = 0;
    for (let i = 4; i < data.length; i += 4) if (i / 4 % width) most = Math.max(most, Math.abs(data[i] - data[i - 4]));
    return most;
  }, { address, area });
  expect(await edges(film)).toBeLessThan(30);
  expect(await edges(film.split("?")[0] + "?whole=1")).toBeGreaterThan(80);
  expect(errors).toEqual([]);
});

test("another computer is not shown a camera whose areas cannot be covered", async ({ page }) => {
  const area = { x: .1, y: .1, width: .3, height: .3 };
  expect((await post("/blur/cameras/demo-1", { areas: [area] })).status).toBe(200);
  expect((await post("/blur/cameras/demo-2", { areas: [] })).status).toBe(200);
  await page.route("**/static/blur_cover.js", route => route.abort());
  // The test can only be on this computer, so the page is made to take its name for another's.
  await page.route("**/static/page.js", async route => {
    const answer = await route.fetch(), was = await answer.text(), body = was.replace('["localhost", "127.0.0.1"]', "[]");
    expect(body).not.toBe(was);
    await route.fulfill({ response: answer, body });
  });
  await page.goto(stack.address);
  const tile = name => page.locator("#cameras .tile").filter({ has: page.locator(".name", { hasText: new RegExp(`^${name}$`) }) });
  await expect(tile("demo-2").locator("video")).toBeVisible();
  await expect(tile("demo-1")).toContainText("this page cannot do that");
  await expect(tile("demo-1").locator("video")).toBeHidden();
});

test("the page says that a camera which is gone still has blur", async ({ page }) => {
  await post("/blur/cameras/was-here", { faces: true });
  await page.goto(stack.address + "/blur");
  await expect(page.locator("#gone")).toContainText("was-here, not here now");
});

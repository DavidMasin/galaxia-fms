// The cameras page in a real browser, with simulated cameras: what a person sees there, and who may stop the robot.
//
// Run with, in this folder: npm ci && npx playwright install chromium && npm test
// setup_and_stream.spec.js has the other two pages. This file needs Go and ffmpeg, and the follow program must not be running on this computer.

const { expect, test: base } = require("@playwright/test");
const { CAMERAS, DROPS, SLOW, Stack } = require("./stack.js");

const ALL = [...CAMERAS, DROPS];
const stack = new Stack();

const test = base.extend({
  // The page, opened, with every camera on it. An error in its scripts fails the test.
  cameras: async ({ page }, use) => {
    const errors = [];
    page.on("pageerror", error => errors.push(error));
    await page.goto(stack.address);
    for (const name of ALL) await expectLive(page, name);
    await use(page);
    expect(errors).toEqual([]);
  },
});

test.beforeAll(async () => {
  test.setTimeout(300_000);  // It builds the camera program.
  await stack.start();
  await expect(async () => {
    const { cameras } = await (await fetch(stack.address + "/cameras.json")).json();
    expect(cameras.filter(camera => camera.live).map(camera => camera.name).sort()).toEqual([...ALL].sort());
  }).toPass({ timeout: 60_000 });
});

test.afterAll(() => stack.stop());

test.afterEach(async ({}, info) => {
  if (info.status !== info.expectedStatus) await info.attach("camera program", { body: stack.log, contentType: "text/plain" });
});

const tile = (page, name) => page.locator("#cameras .tile").filter({ has: page.locator(".name", { hasText: new RegExp(`^${name}$`) }) });

// What a tile shows now, small: the pixels of its video or of its still picture. null while it shows neither.
const pixels = (page, name) => tile(page, name).evaluate(element => {
  const shown = [...element.querySelectorAll("video, img")].filter(media => !media.hidden).at(-1);
  if (!shown || !(shown.videoWidth || shown.naturalWidth)) return null;
  const canvas = Object.assign(document.createElement("canvas"), { width: 64, height: 36 });
  const context = canvas.getContext("2d");
  context.drawImage(shown, 0, 0, 64, 36);
  return [...context.getImageData(0, 0, 64, 36).data].join();
});

// Live is more than a label: the video is on the screen, and what it shows moves.
async function expectLive(page, name) {
  const one = tile(page, name);
  await expect(one.locator("video")).toBeVisible();
  await expect(one.locator(".off")).toBeHidden();
  await expect(one.locator(".facts")).toContainText(/720p, [1-9]\d* fps/);
  const before = await pixels(page, name);
  expect(before).not.toBeNull();
  await expect.poll(() => pixels(page, name)).not.toBe(before);
}

test("every camera's tile is live", async ({ cameras: page }) => {
  await expect(page.locator("#cameras .tile")).toHaveCount(ALL.length);
  await expect(page.locator("#empty")).toBeHidden();
  await expect(page).toHaveTitle("Field cameras");
});

test("a camera that drops out is shown as off, and comes back by itself", async ({ cameras: page }) => {
  const gate = tile(page, DROPS);
  await stack.pullThePlug();
  try {
    await expect(gate.locator(".off")).toBeVisible();
    await expect(gate.locator(".off b")).toHaveText(/^Off since \d\d:\d\d$/);
    await expect(gate.locator(".off span")).toContainText("is not heard from");
    // Its last picture must not stay there and be taken for the field now.
    await expect(gate.locator("video")).toBeHidden();
    expect(await pixels(page, DROPS)).toBeNull();
    await expect(page).toHaveTitle("(1 off) Field cameras");
    for (const name of CAMERAS) await expectLive(page, name);
  } finally {
    stack.plugIn();
  }
  await expectLive(page, DROPS);
  await expect(page).toHaveTitle("Field cameras");
});

test("a recording says when a camera was away, and has its films from before and after", async ({ cameras: page }) => {
  test.setTimeout(120_000);
  await page.getByRole("button", { name: "Record", exact: true }).click();
  await expect(page.getByRole("button", { name: "Stop recording" })).toBeVisible();
  await page.waitForTimeout(4000);
  await stack.pullThePlug();
  await expect(tile(page, DROPS).locator(".off")).toBeVisible();
  // The page passes over a gap of up to 3 seconds, and a quick computer has the camera back within that.
  await page.waitForTimeout(3000);
  stack.plugIn();
  await expectLive(page, DROPS);
  await page.waitForTimeout(3000);
  await page.getByRole("button", { name: "Stop recording" }).click();
  await page.locator("#views [data-view=recordings]").click();
  const recordings = page.locator("#recordings"), entry = recordings.locator(".list button").first();
  await expect(entry).toContainText(`${ALL.length} cameras`, { timeout: 20_000 });
  await expect(entry.locator(".broken")).toHaveText(`Not whole: ${DROPS}`);
  await expect(recordings.getByRole("link", { name: "Open the recordings page" })).toHaveAttribute("href", "/recordings/library");
  await entry.click();
  const away = recordings.locator(".marks .broken");
  await expect(away).toHaveText(new RegExp(`^${DROPS}: No film from \\d:\\d\\d to \\d:\\d\\d$`));
  const figure = recordings.locator("figure").filter({ hasText: DROPS });
  await expect(figure.getByRole("link")).toHaveText(["Save film 1", "Save film 2"]);
  await expect(figure.locator(".gap")).toBeHidden();
  const [from, to] = (await away.textContent()).match(/\d:\d\d/g).map(time => Number(time[0]) * 60 + Number(time.slice(2)));
  await recordings.getByRole("slider").fill(String((from + to) / 2));
  await expect(figure.locator(".gap")).toHaveText(/^No film from \d:\d\d to \d:\d\d: nothing came from this camera\.$/);
  await away.click();
  await expect(figure.locator(".gap")).toBeHidden();
  await recordings.getByRole("button", { name: "Delete" }).click();
  await page.locator("#dialog").getByRole("button", { name: "Delete" }).click();
  await expect(recordings).toContainText("No recordings yet");
});

test("a camera that falls behind is marked late, and the healthy ones beside it are not", async ({ cameras: page }) => {
  test.skip(process.platform === "win32", "the slow computer's ffmpeg is a shell script");
  // Some of what is to be seen lasts only two or three seconds. So the page is looked at ten times a second, all along,
  // and what was seen is checked at the end.
  await page.evaluate(slow => {
    window.seen = [];
    window.wronglyMarked = [];
    setInterval(() => {
      for (const tile of document.querySelectorAll("#cameras .tile")) {
        const text = selector => tile.querySelector(selector)?.textContent ?? null;
        const now = {
          behind: tile.classList.contains("behind"), late: text(".late:not([hidden])"), hidden: text(".off:not([hidden]) b"), why: text(".off:not([hidden]) span"),
          dimmed: getComputedStyle(tile.querySelector(".stage")).filter.includes("brightness"),
          picture: !!tile.querySelector("video:not([hidden]), img:not([hidden])"),
        };
        const name = tile.querySelector(".name").textContent;
        if (name === slow) {
          if (JSON.stringify(now) !== JSON.stringify(window.seen.at(-1))) window.seen.push(now);
        } else if (now.behind || now.late || now.hidden) window.wronglyMarked.push({ name, ...now });
      }
    }, 100);
  }, SLOW);
  const slow = tile(page, SLOW);
  try {
    stack.plugInSlow();
    await expect(slow.locator(".off b")).toHaveText("Starting again", { timeout: 40_000 });
    await expect(slow.locator(".off span")).toContainText("came too late");
    // Nothing is to be seen then, rather than an old picture.
    await expect(slow.locator(".off")).toBeVisible();
    expect(await pixels(page, SLOW)).toBeNull();
    // Started again it is back at now, with no mark left on it.
    await expectLive(page, SLOW);
    await expect(slow.locator(".late")).toBeHidden();
    await expect(slow).not.toHaveClass(/\bbehind\b/);

    const { seen, wronglyMarked } = await page.evaluate(() => ({ seen: window.seen, wronglyMarked: window.wronglyMarked }));
    await test.info().attach("the slow camera's tile", { body: JSON.stringify(seen, null, 1), contentType: "application/json" });
    expect(wronglyMarked).toEqual([]);
    // First it goes on sending and its picture moves. Only the mark says that this is not the field now.
    const marked = seen.findIndex(now => /^[1-3]\.\d s late$/.test(now.late) && now.behind && now.dimmed && now.picture && !now.hidden);
    // From about 3 seconds on it still sends, but its picture is hidden behind how late it is, and why.
    const tooOld = seen.findIndex(now => /^\d+ s late$/.test(now.hidden) && now.why && !now.picture);
    const again = seen.findIndex(now => now.hidden === "Starting again" && !now.picture);
    expect(marked, "marked while it is a little late").toBeGreaterThan(-1);
    expect(tooOld, "hidden after that").toBeGreaterThan(marked);
    expect(again, "started again after that").toBeGreaterThan(tooOld);
    // The receiver and the page each look once a second, so it can be a little over 3.
    const shown = seen.filter(now => now.picture && !now.hidden).map(now => parseFloat(now.late?.replace("At least ", "") ?? 0));
    expect(Math.max(...shown), "seconds late, of what was shown").toBeLessThan(5);
  } finally {
    await stack.removeSlow();
  }
  await expect(slow).toHaveCount(0);
});

test("looking back shows what was, and leads back to live", async ({ cameras: page }) => {
  // Something to look back at: a picture is kept every second.
  await expect.poll(async () => {
    const history = await (await fetch(stack.address + "/history.json")).json();
    return Math.min(...CAMERAS.map(name => history[name]?.length ?? 0));
  }).toBeGreaterThan(6);

  await page.getByRole("button", { name: "Pause" }).click();
  await expect(page.locator("#ago")).toHaveText(/^\d\d:\d\d:\d\d, \d+ s ago$/);
  const [name] = CAMERAS, picture = tile(page, name).locator("img:visible");
  await expect(picture).toHaveAttribute("src", /^blob:/);
  await expect(tile(page, name).locator("video")).toBeHidden();
  const last = await pixels(page, name);
  await page.waitForTimeout(1500);
  expect(await pixels(page, name), "a paused picture stands still").toBe(last);

  const when = () => page.locator("#when").evaluate(slider => Number(slider.value));
  const end = await when();
  for (let i = 0; i < 4; i++) await page.keyboard.press("ArrowLeft");
  await expect.poll(when).toBeCloseTo(end - 4, 0);
  await expect.poll(() => pixels(page, name), "an earlier moment has another picture").not.toBe(last);
  const earlier = await pixels(page, name);
  expect(earlier).not.toBeNull();

  await page.getByRole("button", { name: "Play", exact: true }).click();
  await expect.poll(() => pixels(page, name), "playing goes on from there").not.toBe(earlier);

  await page.getByRole("button", { name: "Back to live" }).click();
  await expect(page.locator("#ago")).toHaveText("Live");
  for (const name of ALL) await expectLive(page, name);
});

test("Stop reaches the follow program, and the page says when it did not", async ({ cameras: page }) => {
  stack.orders = [];
  const stop = page.getByRole("button", { name: "Stop the robot" }), failed = page.locator("#not-stopped");
  await stop.click();
  await expect.poll(() => stack.orders).toEqual(['{"do":"stop"}']);
  await expect(failed).toBeHidden();

  stack.followAnswers = false;
  try {
    await stop.click();
    await expect(failed).toBeVisible();
    await expect(failed).toContainText("Stop did not arrive");
  } finally {
    stack.followAnswers = true;
  }
  await page.getByRole("button", { name: "Try again" }).click();
  await expect(failed).toBeHidden();
});

test("Stop is refused from another origin", async ({ page }) => {
  stack.orders = [];
  await page.goto(stack.otherAddress);
  const act = stack.address + "/follow/act";
  // What a page can send to another site without asking first. The browser hides the answer from it, not from the test.
  for (const type of ["text/plain", "application/x-www-form-urlencoded"]) {
    const answered = page.waitForResponse(act);
    await page.evaluate(([act, type]) => fetch(act, {
      method: "POST", mode: "no-cors", headers: { "Content-Type": type }, body: '{"do":"stop"}',
    }), [act, type]);
    expect((await answered).status(), type).toBe(403);
  }
  // As JSON, which the follow program wants, the browser asks first and gets no permission.
  const sent = page.evaluate(act => fetch(act, {
    method: "POST", headers: { "Content-Type": "application/json" }, body: '{"do":"stop"}',
  }), act);
  await expect(sent).rejects.toThrow("Failed to fetch");
  // The same from a program that names another page as its origin.
  const forged = await page.request.post(act, { headers: { Origin: stack.otherAddress }, data: { do: "stop" } });
  expect(forged.status()).toBe(403);
  expect(stack.orders).toEqual([]);

  // Nothing but the origin was wrong with it.
  const own = await page.request.post(act, { headers: { Origin: stack.address }, data: { do: "stop" } });
  expect(own.status()).toBe(200);
  expect(stack.orders).toHaveLength(1);
});

test("it works out which way to tilt a camera", async ({ cameras: page }) => {
  const advice = await page.evaluate(async () => {
    const { advise } = await import("/static/aim.js");
    // 3 m high, 10 degrees down, along a strip of floor from 2 to 8 metres away. The picture is 30 degrees high.
    const down = 10 * Math.PI / 180, S = Math.sin(down), C = Math.cos(down);
    const camera = { position: [0, 0, 3], rotation: [[0, -S, C], [-1, 0, 0], [0, -C, -S]], focal: 360 / Math.tan(Math.PI / 12), size: [1280, 720], known: true, tilt: 0, pan: 0 };
    const cameras = { a: camera, b: { ...camera, position: [0, 4, 3], known: false } };
    // The drawing is turned by a quarter against the measured places.
    const field = { perimeter: [[2, -.5], [8, -.5], [8, .5], [2, .5]].map(([x, y]) => ({ x: 5 - y, y: 1 + x })), cameras: { a: { x: 5, y: 1 }, b: { x: 1, y: 1 } } };
    const turned = degrees => ({ cameras: { ...cameras, a: { ...camera, tilt: degrees } } });
    return { floor: advise({ cameras }, field, false), people: advise({ cameras }, field, true), half: advise(turned(12), field, false).a,
      there: advise(turned(25.5), field, false).a, tooFar: advise(turned(40), field, false).a };
  });
  // The far end is 20.6 degrees below the horizon, and a person's head there 7.8.
  expect(advice.floor.a.turn).toBeGreaterThan(24);
  expect(advice.floor.a.turn).toBeLessThan(27);
  expect(advice.floor.a.best).toBeGreaterThan(advice.floor.a.now);
  expect(advice.people.a.turn).toBeGreaterThan(11);
  expect(advice.people.a.turn).toBeLessThan(14.5);
  expect(advice.half.turn).toBeCloseTo(advice.floor.a.turn - 12, 5);
  expect(advice.there.turn).toBe(0);
  expect(advice.tooFar.turn).toBeLessThan(-12);
  expect(advice.floor.b.problem).toContain("cannot tell");
});

test("the measured places are given in the page, and each camera then says what to do", async ({ cameras: page }) => {
  await page.getByRole("button", { name: "Aim the cameras" }).click();
  await expect(page.locator("#aim-says")).toContainText("positions.json");
  const S = .5, C = Math.sqrt(.75), rotation = [[0, -S, C], [-1, 0, 0], [0, -C, -S]];
  const one = y => ({ position: [0, y, 3], rotation, focal: 1300, size: [1280, 720] });
  const file = (name, what) => ({ name, mimeType: "application/json", buffer: Buffer.from(JSON.stringify(what)) });
  const [first, second] = CAMERAS;
  await page.getByRole("button", { name: "Measured places" }).click();
  await page.locator("dialog input[type=file]").setInputFiles(file("wrong.json", { hello: 1 }));
  await page.getByRole("button", { name: "Use them" }).click();
  await expect(page.locator("dialog .problem")).toContainText("wrong.json: this is neither");
  await page.locator("dialog input[type=file]").setInputFiles([
    file("positions.json", { level: true, cameras: { [first]: one(0), [second]: one(3) } }),
    file("field-map.json", { perimeter: [[1, -2], [9, -2], [9, 5], [1, 5]].map(([x, y]) => ({ x, y })), cameras: { [first]: { x: 0, y: 0 }, [second]: { x: 0, y: 3 } } }),
  ]);
  await page.getByRole("button", { name: "Use them" }).click();
  await expect(page.locator("dialog")).toBeHidden();
  await expect(tile(page, DROPS).locator(".aim")).toHaveText("Its place is not measured");

  // How a simulated camera is turned cannot be told from its test picture, so that is said here in its place.
  let tilt = 0;
  await page.route("**/aim.json", async route => {
    const state = await (await route.fetch()).json();
    for (const camera of Object.values(state.cameras)) Object.assign(camera, { known: true, tilt, pan: 0 });
    await route.fulfill({ json: state });
  });
  const says = tile(page, first).locator(".aim");
  tilt = -20;
  await expect(says).toContainText(/↓ Tilt down \d+°Sees \d+% of the field, could see \d+%/);
  tilt = 25;
  await expect(says).toContainText("↑ Tilt up");
  tilt = 25 - Number((await says.textContent()).match(/up (\d+)/)[1]);
  await expect(says).toContainText("✓ Leave it like this");
  await page.getByRole("button", { name: "Done" }).click();
  await expect(says).toBeHidden();
  await page.unrouteAll({ behavior: "ignoreErrors" });
});

test("a new camera computer is let in by a press", async ({ cameras: page }) => {
  // Computers on this machine need no key, so the receiver's answers are changed on their way to the page.
  let asking = [{ id: "abc", name: "TENT-PC", from: "10.0.100.7", code: "ABCD-EF23", cameras: ["tent"], sending: false, replaces: "", elsewhere: "" }];
  const said = [];
  await page.route("**/cameras.json", async route => {
    const response = await route.fetch();
    await route.fulfill({ response, json: { ...await response.json(), asking } });
  });
  await page.route("**/api/computers/*", async route => {
    said.push([route.request().method(), new URL(route.request().url()).pathname, route.request().postDataJSON()]);
    asking = [];
    await route.fulfill({ status: 204 });
  });
  const question = page.locator("#asking");
  await expect(question).toContainText("TENT-PC (10.0.100.7) wants to send pictures: tent.");
  await expect(question.locator("output")).toHaveText("ABCD-EF23");
  // Somebody who uses the name of a computer that is let in already does not get the ordinary button.
  asking = [{ ...asking[0], replaces: "TENT-PC" }];
  await expect(question).toContainText("TENT-PC is already let in with another key");
  await expect(question.getByRole("button", { name: "Replace the key" })).toHaveClass("danger");
  asking = [{ ...asking[0], replaces: "" }];
  await question.getByRole("button", { name: "Let it in" }).click();
  await expect(question).toBeHidden();
  expect(said).toEqual([["POST", "/api/computers/abc", { let_in: true }]]);
});

test("the recording light says whether a film is being made, and never takes the keyboard", async ({ cameras: page }) => {
  const light = page.locator("rec-light"), says = light.locator("[role=status]");
  await expect(says).toHaveText(/^Records only by hand|^Nothing starts by itself|^Ready/);
  await page.locator("#play").focus();
  await page.locator("#record").click();
  await expect(says).toHaveText(new RegExp(`^Recording, ${ALL.length} cameras`), { timeout: 10_000 });
  await page.locator("#play").focus();
  await light.locator("button").click();
  expect(await page.evaluate(() => document.activeElement.id)).toBe("play");
  await page.waitForTimeout(1600);  // The button waits so long after a press.
  await page.locator("#record").click();
  await expect(says).toHaveText(new RegExp(`^Saved: .*${ALL.length} cameras`), { timeout: 10_000 });
  await expect(says).not.toHaveText(/^Saved/, { timeout: 15_000 });

  // Without the camera program an old word must not stay.
  await page.route("**/rec-light.json", route => route.abort());
  await expect(says).toHaveText("Not recording. The camera program does not answer", { timeout: 5_000 });
  await page.unroute("**/rec-light.json");
  // And one from before the light has none.
  await page.route("**/rec-light.json", route => route.fulfill({ status: 404 }));
  await expect(light).toBeHidden();
});

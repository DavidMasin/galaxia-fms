// The cameras' page: the wall of cameras, looking back, the map, the follow program and what the FMS and the stream say.
import { $, ask, clock, getJSON, kept, leaveDriverStationKeys, make, notice, repeat, send } from "/static/common.js";
import { advise } from "/static/aim.js";
import { FieldMap } from "/static/map.js";
import { Player } from "/static/player.js";
import { Recordings } from "/static/recordings.js";

const tiles = new Map();  // Camera's name -> its tile.
let order = [];           // The names as they are shown.
let big = kept.get("big", null), view = kept.get("view", "both");
let computers = [];       // Those with cameras, as the receiver lists them.
let settings = false;     // Whether the receiver can change cameras.
let stream = null, follow = null, seesProgram = false, corners = null, past = null;
const trail = [];         // What the follow program said in the last two minutes, for the map while looking back.

const map = new FieldMap($("map"), name => { if (tiles.has(name)) { if (view === "map") show("both"); enlarge(name); } });
const recordings = new Recordings($("recordings"));

// --- What is shown ---

function show(what) {
  view = document.body.dataset.view = what;
  kept.set("view", what);
  for (const button of $("views").children) button.setAttribute("aria-pressed", button.dataset.view === what);
  $("field").hidden = what === "recordings";
  $("recordings").hidden = what !== "recordings";
  recordings.shown(what === "recordings");
  arrange();
}

function enlarge(name) {
  const changed = name !== big;
  big = name;
  kept.set("big", big);
  if (changed) for (const tile of tiles.values()) tile.zoom(1);
  arrange();
}

// Tiles are placed by hand and never moved to another parent: a video that is moved stops.
function arrange() {
  const box = $("cameras"), W = box.clientWidth, H = box.clientHeight, gap = 8, wide = 16 / 9;
  $("empty").hidden = order.length > 0;
  const put = (name, x, y, w, h) => {
    const tile = tiles.get(name);
    Object.assign(tile.element.style, { left: x + "px", top: y + "px", width: w + "px", height: h + "px" });
    tile.element.classList.toggle("big", name === big);
  };
  if (W && H && order.length) {
    const others = tiles.has(big) ? order.filter(name => name !== big) : order;
    if (others.length === order.length) {
      grid(others, 0, 0, W, H);
    } else if (!others.length) {
      put(big, 0, 0, W, H);
    } else {
      // The others go beside the big one or under it, whichever leaves it larger.
      // Many of them take a second or third line, so that none is too small to see something in.
      const lines = width => {
        for (let count = 1; ; count++) if (count === 3 || width(count) >= 150) return [count, width(count)];
      };
      const inLine = (count, long, size) => (long - gap * (count - 1)) / count * size;
      const [columns, side] = lines(c => Math.min((W * .28 - gap * (c - 1)) / c, inLine(Math.ceil(others.length / c), H, wide)));
      const [rows, under] = lines(r => Math.min((H * .4 - gap * (r - 1)) / r * wide, H * .22 * wide, inLine(Math.ceil(others.length / r), W, 1)));
      const sideAll = columns * (side + gap), underAll = rows * (under / wide + gap);
      if (Math.min(W - sideAll, H * wide) >= Math.min(W, (H - underAll) * wide)) {
        put(big, 0, 0, W - sideAll, H);
        others.forEach((name, i) => put(name, W - sideAll + gap + i % columns * (side + gap), Math.floor(i / columns) * (side / wide + gap), side, side / wide));
      } else {
        const perRow = Math.ceil(others.length / rows);
        put(big, 0, 0, W, H - underAll);
        others.forEach((name, i) => put(name, i % perRow * (under + gap), H - underAll + gap + Math.floor(i / perRow) * (under / wide + gap), under, under / wide));
      }
    }
  }
  function grid(names, left, top, W, H) {
    let best = { w: 0 };
    for (let columns = 1; columns <= names.length; columns++) {
      const rows = Math.ceil(names.length / columns);
      const w = Math.min((W - gap * (columns - 1)) / columns, (H - gap * (rows - 1)) / rows * wide);
      if (w > best.w) best = { w, columns, rows };
    }
    const h = best.w / wide, Y = top + (H - best.rows * h - gap * (best.rows - 1)) / 2;
    names.forEach((name, i) => {
      const row = Math.floor(i / best.columns), inRow = Math.min(best.columns, names.length - row * best.columns);
      const X = left + (W - inRow * best.w - gap * (inRow - 1)) / 2;
      put(name, X + (i % best.columns) * (best.w + gap), Y + row * (h + gap), best.w, h);
    });
  }
  play();
}

// Video only for what can be seen: each camera takes this computer's work too.
function play() {
  const seen = !document.hidden && (view === "cameras" || view === "both");
  for (const tile of tiles.values()) tile.wanted(seen && !past);
}

// --- One camera ---

class Tile {
  constructor(name) {
    this.name = name;
    this.stage = make("div", { className: "stage" });
    this.shift = [0, 0];
    this.scale = 1;
    this.holder = make("div");
    this.stage.append(this.holder);
    this.still = make("img", { alt: "", hidden: true });  // A past picture, or what the follow program sees.
    this.off = make("div", { className: "off" });
    this.number = make("span", { className: "number" });
    this.air = make("span", { className: "on-air", hidden: true }, "On air");
    this.moved = make("div", { className: "moved", hidden: true }, make("b", {}, "Has it moved?"), make("span"),
      make("button", { onclick: () => compare(this.camera) }, "Compare"));
    this.late = make("span", { className: "late", hidden: true });
    this.aim = make("div", { className: "aim", hidden: true });
    this.label = make("span", { className: "name" });
    this.facts = make("span", { className: "facts" });
    this.toAir = make("button", { hidden: true, title: "Show this camera in the stream" }, "Put on air");
    this.more = make("button", { hidden: true }, "Settings");
    const save = make("button", { title: "Save this picture as a file" }, "Save picture");
    this.element = make("div", { className: "tile" }, this.stage, this.off, this.number, this.air, this.late, this.moved, this.aim,
      make("div", { className: "bar" }, this.label, this.facts, this.toAir, save, this.more));
    this.holder.style.cssText = "position:absolute;inset:0;transform-origin:0 0";
    this.player = new Player(this.holder, name);
    this.holder.append(this.still);
    // Somebody at another computer does not see the areas that are blurred in the recordings. The faces they do.
    if (!["localhost", "127.0.0.1"].includes(location.hostname)) {
      this.holder.style.visibility = "hidden";
      import("/static/blur_cover.js").then(({ cover }) => cover(this.holder, name, this.player), () => this.withoutCover());
    }
    $("cameras").append(this.element);
    save.onclick = () => this.save();
    this.more.onclick = () => change(this.camera);
    this.toAir.onclick = () => send("http://localhost:8792/command", { command: "camera", camera: name })
      .catch(problem => notice("The stream program did not take it: " + problem.message));
    this.mouse();
  }

  // Nothing here can cover an area: only a camera that has none is shown.
  withoutCover() {
    const instead = make("div", { className: "off", hidden: true }, make("b", {}, "Not shown"),
      make("span", {}, "Parts of this camera's picture are to be blurred, and this page cannot do that."));
    this.stage.after(instead);
    repeat(async () => {
      let areas;
      try { areas = (await getJSON("/blur.json")).cameras[this.name]?.areas || []; } catch { }
      this.holder.style.visibility = areas?.length === 0 ? "" : "hidden";
      instead.hidden = areas?.length === 0 || !this.off.hidden;
      return 2000;
    });
  }

  wanted(yes) {
    this.off.hidden = !!past || !!this.camera?.live;
    if (yes && this.camera?.live && !seesProgram) this.player.start(); else this.player.stop();
    if (yes && seesProgram) this.watchProgram();
  }

  // The follow program's own pictures, with what it found drawn on them.
  async watchProgram() {
    if (this.watching) return;
    this.watching = true;
    while (seesProgram && !past && !document.hidden) {
      const next = new Image();
      next.src = `/follow/picture/${encodeURIComponent(this.name)}?${Date.now()}`;
      const came = await next.decode().then(() => true, () => false);
      if (!seesProgram || past) break;
      this.still.hidden = !came;
      if (came) this.still.src = next.src;
      await new Promise(done => setTimeout(done, came ? 60 : 1000));
    }
    if (!past) this.still.hidden = true;
    this.watching = false;
  }

  // How old what the tile shows is, in milliseconds. A camera can go on sending and still be a minute behind.
  measureLate(camera) {
    const now = Date.now();
    if (!camera.live || past) return { ms: 0 };
    if (camera.video_zero && this.player.showing === "video") {
      // From the moment it was taken to the screen, with what this page adds. The camera's own share is not in it.
      this.measured = { ms: now - Date.parse(camera.video_zero) - this.player.video.currentTime * 1000, at: now };
      return this.measured;
    }
    // Pictures say nothing about their age. They come from the same program as the video, so they are as late as it was,
    // also for the seconds after it broke off and before the camera is started again.
    // They come once a second, so a second is nothing to warn about.
    const quiet = now - Date.parse(camera.last_seen) - 1500;
    const before = this.measured && now - this.measured.at < 10000 ? this.measured.ms : 0;
    return { ms: Math.max((camera.late_ms || 0) - 1000, quiet || 0, before), least: true };
  }

  update(camera, number) {
    this.camera = camera;
    this.player.hasVideo = camera.video !== false;
    const label = camera.label || camera.name;
    this.label.textContent = label;
    this.number.textContent = number < 10 ? number : "";
    this.number.hidden = number > 9;
    this.more.hidden = !settings;
    const ready = !!stream?.obs?.connected && stream.ready !== false;
    // The stream can also show all cameras, or a title or a replay and none.
    const alone = stream?.camera === camera.name && !["all", "title", "replay"].includes(stream.layout);
    const air = ready && (alone || stream.layout === "all");
    const keptOff = stream?.cameras?.some(one => one.name === camera.name && one.off);  // Off the stream, by its page.
    this.toAir.hidden = !ready || alone || keptOff || !camera.live;
    this.air.hidden = !air;
    this.air.textContent = stream?.obs?.streaming ? "On air" : "In OBS";
    this.element.classList.toggle("air", air);
    this.moved.hidden = !camera.check;
    this.moved.children[1].textContent = camera.check || "";
    this.element.classList.toggle("check", !!camera.check);
    const facts = [];
    if (camera.live && !past) {
      if (this.player.showing === "video") facts.push(`${this.player.video.videoHeight}p, ${this.player.rate} fps`);
      else if (this.player.showing === "picture") facts.push("1 picture a second, no video");
      if (this.scale > 1) facts.push(`${this.scale.toFixed(1)}×`);
    }
    if (camera.live && !past && camera.kbps) facts.push(`${(camera.kbps / 1000).toFixed(1)} Mbit/s`);
    if (!camera.live) this.measured = null;
    const late = this.measureLate(camera), seconds = (late.ms / 1000).toFixed(late.ms < 9950 ? 1 : 0);
    this.isLate = late.ms > 1000;
    this.late.hidden = !this.isLate;
    this.late.textContent = `${late.least ? "At least " : ""}${seconds} s late`;
    this.element.classList.toggle("behind", this.isLate);
    if (!this.isLate && !late.least && late.ms > 0) facts.push(`${seconds} s late`);
    const trouble = camera.live && (camera.problem || camera.warning);
    this.element.classList.toggle("trouble", !!camera.live && !!(trouble || this.isLate));
    this.element.classList.toggle("dark", !camera.live && camera.state !== "off");
    this.element.classList.toggle("resting", camera.state === "off");
    if (trouble) facts.unshift(trouble);
    this.facts.textContent = facts.join(" · ");
    this.facts.classList.toggle("trouble", !!trouble);
    if (!camera.live) {
      const since = camera.since || camera.last_seen, seen = since && !since.startsWith("0001");
      // Also when it goes on sending: a picture this old is hidden, or somebody takes it for the field now.
      const tooOld = camera.late_ms > 3000 && !/started again/.test(camera.problem);
      const title = camera.state === "off" ? "Turned off" : camera.state === "unplugged" ? "Not plugged in" : tooOld ? `${Math.round(camera.late_ms / 1000)} s late` : camera.state === "starting" ? camera.problem ? "Starting again" : "Starting" : seen ? `Off since ${clock(since).slice(0, 5)}` : "Off";
      const what = camera.state === "unplugged" ? "Plug it in again. It then comes back by itself." : camera.problem || (camera.state ? "" : "Check that its computer is on and its USB cable is in.");
      const fixes = this.fixes(camera);
      const shown = [title, what, ...fixes.map(fix => fix.text)].join("\n");
      if (this.off.dataset.shown === shown) return;  // A button that is replaced every second loses its click.
      this.off.dataset.shown = shown;
      this.off.replaceChildren(make("b", {}, title), make("span", {}, what), make("div", {}, ...fixes.map(fix => fix.go ?
        make("a", { className: "button", href: fix.go, target: "_blank", rel: "noopener" }, fix.text) :
        make("button", { type: "button", onclick: fix.act }, fix.text))));
    }
  }

  // What a person can do about a camera that shows nothing, from this page.
  fixes(camera) {
    const computer = computers.find(one => one.id === camera.computer_id);
    if (!settings || !computer?.live || camera.kind === "phone") return [];
    const ask = what => async event => {
      event.target.disabled = true;
      try { await send("/api/cameras/" + encodeURIComponent(camera.name), what); } catch (problem) { notice(problem.message); }
      setTimeout(() => { event.target.disabled = false; }, 4000);
    };
    if (camera.state === "off") return [{ text: "Turn it on", act: ask({ on: true }) }];
    if (camera.state === "unplugged") return [];
    const fixes = camera.state === "starting" ? [] : [{ text: "Start it again", act: ask({ restart: true }) }];
    if (isHere(computer)) fixes.push({ text: "Open the setup page", go: "http://localhost:8793" });
    return fixes;
  }

  get media() { return this.still.hidden ? this.player.media : this.still; }

  save() {
    const media = this.media;
    if (!media) return notice("There is no picture to save.");
    const canvas = make("canvas", { width: media.videoWidth || media.naturalWidth, height: media.videoHeight || media.naturalHeight });
    canvas.getContext("2d").drawImage(media, 0, 0);
    const when = new Date(past ? past.at : Date.now());
    const day = [when.getFullYear(), when.getMonth() + 1, when.getDate()].map(n => String(n).padStart(2, "0")).join("-");
    canvas.toBlob(blob => {
      const link = make("a", { href: URL.createObjectURL(blob), download: `${this.name} ${day} ${clock(when).replaceAll(":", ".")}.jpg` });
      link.click();
      setTimeout(() => URL.revokeObjectURL(link.href), 10000);
    }, "image/jpeg", 0.92);
  }

  // --- Zooming, and marking corners ---

  zoom(scale, x = 0, y = 0) {
    const box = this.stage.getBoundingClientRect(), old = this.scale;
    this.scale = Math.min(Math.max(scale, 1), 8);
    const ratio = this.scale / old;
    this.shift = [x - (x - this.shift[0]) * ratio, y - (y - this.shift[1]) * ratio];
    this.move(0, 0, box);
  }

  move(dx, dy, box = this.stage.getBoundingClientRect()) {
    const hold = (value, size) => Math.min(0, Math.max(value, size - size * this.scale));
    this.shift = [hold(this.shift[0] + dx, box.width), hold(this.shift[1] + dy, box.height)];
    this.holder.style.transform = this.scale > 1 ? `translate(${this.shift[0]}px, ${this.shift[1]}px) scale(${this.scale})` : "";
    this.element.classList.toggle("zoomed", this.scale > 1);
    this.drawCorners();
  }

  mouse() {
    let from = null, moved = false;
    this.stage.onwheel = event => {
      if (this.name !== big) return;
      event.preventDefault();
      const box = this.stage.getBoundingClientRect();
      this.zoom(this.scale * Math.exp(-event.deltaY / 400), event.clientX - box.left, event.clientY - box.top);
    };
    this.stage.onpointerdown = event => {
      from = [event.clientX, event.clientY];
      moved = false;
      this.stage.setPointerCapture(event.pointerId);
    };
    this.stage.onpointermove = event => {
      if (!from) return;
      const dx = event.clientX - from[0], dy = event.clientY - from[1];
      if (!moved && Math.hypot(dx, dy) < 5) return;
      moved = true;
      from = [event.clientX, event.clientY];
      if (this.scale > 1) this.move(dx, dy);
    };
    this.stage.onpointerup = () => { from = null; };
    this.stage.onclick = event => {
      if (moved) return;
      if (corners) return this.mark(event);
      if (this.name !== big) enlarge(this.name); else if (this.scale > 1) this.zoom(1); else enlarge(null);
    };
  }

  // Where the picture itself is in the tile: it keeps its shape, so there can be bars beside it.
  picture() {
    const media = this.media;
    if (!media) return null;
    const box = media.getBoundingClientRect(), w = media.videoWidth || media.naturalWidth, h = media.videoHeight || media.naturalHeight;
    const k = Math.min(box.width / w, box.height / h);
    return { left: box.left + (box.width - w * k) / 2, top: box.top + (box.height - h * k) / 2, width: w * k, height: h * k };
  }

  mark(event) {
    const place = this.picture();
    if (!place) return;
    const x = (event.clientX - place.left) / place.width, y = (event.clientY - place.top) / place.height;
    if (x < 0 || x > 1 || y < 0 || y > 1) return;
    corners.push([this.name, x, y]);
    drawCorners();
  }

  drawCorners() {
    for (const old of this.element.querySelectorAll(".corner")) old.remove();
    const place = corners && this.picture(), box = this.element.getBoundingClientRect();
    if (!place) return;
    corners.forEach(([name, x, y], i) => {
      if (name !== this.name) return;
      const corner = make("i", { className: "corner" }, String(i + 1));
      corner.style.left = place.left - box.left + x * place.width + "px";
      corner.style.top = place.top - box.top + y * place.height + "px";
      this.element.append(corner);
    });
  }
}

function drawCorners() {
  for (const tile of tiles.values()) tile.drawCorners();
  $("mark-undo").disabled = !corners?.length;
  $("mark-save").disabled = !(corners?.length > 2);
}

function mark(on) {
  corners = on ? [] : null;
  $("marking").hidden = !on;
  document.body.classList.toggle("marking", on);
  if (on && (view === "map" || view === "recordings")) show("both");
  if (on && past) goLive();
  drawCorners();
}

// --- The cameras, from the receiver ---

// What the page says while there is no camera. computers are those that report without having one.
function nothing(title, text, computers) {
  $("empty").querySelector("h2").textContent = title;
  $("empty").querySelector("p").textContent = text;
  $("first").hidden = !computers;
  $("heard").replaceChildren(...(computers || []).filter(computer => computer.live).map(computer =>
    make("li", {}, `${computer.name} is here${computer.problem ? ": " + computer.problem : ", but it has no camera that works."}`)));
}

// The setup page answers only on its own computer.
const isHere = computer => /^(127\.|::1)/.test(computer.from);

// One line about something that is wrong: who, what, and a button where there is something to press.
function problemLine(who, what, ...buttons) {
  return make("li", {}, make("b", {}, who), make("span", {}, what), ...buttons);
}

function showCount(cameras) {
  const used = cameras.filter(camera => camera.state !== "off"), live = used.filter(camera => camera.live).length;
  const trouble = used.some(camera => camera.warning || camera.problem || camera.check || tiles.get(camera.name)?.isLate);
  $("count").hidden = !used.length;
  $("count").className = !live ? "none" : live < used.length || trouble ? "some" : "";
  const text = live < used.length ? `${live} of ${used.length} cameras live` : `${live === 1 ? "1 camera" : `All ${live} cameras`} live`;
  if ($("count").textContent !== text) $("count").textContent = text;
}

repeat(async () => {
  let list;
  try {
    list = await getJSON("/cameras.json");
  } catch {
    nothing("The camera program on this computer has stopped", "It starts again by itself within half a minute, and so does this page. If not, run start-receiver.bat in galaxia-cameras.");
    for (const tile of tiles.values()) { tile.player.stop(); tile.element.remove(); }
    tiles.clear();
    order = [];
    document.title = "(stopped) Field cameras";
    $("count").hidden = $("problems").hidden = true;
    arrange();
    return 1000;
  }
  if (list.asking?.length) nothing("A computer with cameras is waiting", "Compare its code above with the one on its own screen, and press Let it in.");
  else nothing("Waiting for the first camera", "", list.computers || []);
  settings = "computers" in list;
  computers = list.computers || [];
  $("add").hidden = !settings;
  $("aim").hidden = !list.cameras.length;
  const problems = computers.filter(computer => computer.live && computer.problem).map(computer =>
    // The firewall is always this computer's.
    problemLine(computer.name, computer.problem, ...(isHere(computer) || /firewall/i.test(computer.problem) ?
      [make("a", { className: "button", href: "http://localhost:8793", target: "_blank", rel: "noopener" }, "Open the setup page")] : [])));
  showAsking(list.asking || []);
  // The receiver waits some seconds for a silent camera; one that was turned off is not coming.
  for (const camera of list.cameras) if (camera.state === "off") camera.live = false;
  const cameras = list.cameras.sort((a, b) => (a.order || 99) - (b.order || 99) || a.name.localeCompare(b.name, "en", { numeric: true }));
  const names = cameras.map(camera => camera.name);
  for (const [name, tile] of tiles) if (!names.includes(name)) { tile.player.stop(); tile.element.remove(); tiles.delete(name); }
  for (const camera of cameras) {
    if (!tiles.has(camera.name)) tiles.set(camera.name, new Tile(camera.name));
    const tile = tiles.get(camera.name);
    tile.update(camera, names.indexOf(camera.name) + 1);
    map.live[camera.name] = camera.live;
    map.labels[camera.name] = camera.label;
    map.doubt[camera.name] = !!camera.check;
  }
  for (const camera of list.cameras) {
    // The page itself sees at once that a camera is late; the camera program waits some seconds, to be sure.
    const says = !camera.live ? camera.state === "starting" && camera.problem : camera.warning ||
      tiles.get(camera.name)?.isLate && "It is late: what it shows is not the field now.";
    if (says) problems.push(problemLine(camera.label || camera.name, says));
  }
  if (recordings.problem) problems.push(problemLine("Recordings", recordings.problem));
  $("problems").hidden = !problems.length;
  // Only when it changed: a link that is replaced every second loses its click and the keyboard's place.
  if (problems.map(line => line.textContent).join("") !== $("problems").textContent) $("problems").replaceChildren(...problems);
  showCount(cameras);
  const changed = names.join() !== order.join();
  order = names;
  if (changed) arrange(); else play();
  const off = cameras.filter(camera => !camera.live && camera.state !== "off").length;
  document.title = off ? `(${off} off) Field cameras` : "Field cameras";
  return 1000;
});

// Computers that want to send pictures and that nobody has let in, or that have their own key now and had none before.
function showAsking(asking) {
  const text = JSON.stringify(asking);
  if (text === $("asking").dataset.shown) return;  // A button that is replaced every second loses its click.
  $("asking").dataset.shown = text;
  $("asking").hidden = !asking.length;
  $("asking").replaceChildren(...asking.map(one => {
    const who = one.name ? `${one.name} (${one.from})` : `A computer at ${one.from}`;
    const what = one.cameras.length ? `: ${one.cameras.join(", ")}` : "";
    // Anybody on the network can say any name. What only the right computer has is the code.
    const doubt = one.replaces || one.elsewhere;
    const says = [];
    if (one.replaces) says.push(`${one.replaces} is already let in with another key, and this would replace it. Do that only if you have just set ${one.replaces} up again.`);
    if (one.elsewhere) says.push(`Cameras of the same name come from ${one.elsewhere}, which is another computer.`);
    if (!one.code) says.push("It runs an older camera program, which has no key. If you let it in, anybody on the field's network can send pictures under these names. Better put the new program on it.");
    else if (one.sending) says.push("Pictures under these names come from its address already, without a key. Once it is let in, they need its key.");
    else if (!doubt) says.push("Let it in only if you have just set it up.");
    if (one.code) says.push("Its own setup page has to show the same code.");
    const answer = letIn => send("/api/computers/" + encodeURIComponent(one.id), { let_in: letIn })
      .catch(problem => notice(problem.message));
    return make("div", {}, one.code ? make("output", { title: "Its code" }, one.code) : "",
      make("p", {}, make("b", {}, `${who} wants to send pictures${what}. `), says.join(" ")),
    make("button", { className: doubt || !one.code ? "danger" : "main", onclick: () => answer(true) }, one.replaces ? "Replace the key" : "Let it in"),
    make("button", { onclick: () => answer(false) }, "Not now"));
  }));
}

async function change(camera) {
  const path = "/api/cameras/" + encodeURIComponent(camera.name);
  const act = (text, what) => make("button", {
    type: "button", onclick: async () => {
      try {
        await send(path, what);
        $("dialog").close();
      } catch (problem) { $("dialog").querySelector(".problem").textContent = problem.message; }
    },
  }, text);
  const buttons = [];
  // One that an older program sends says no kind, and cannot be told anything from here.
  // Neither can a phone: the person who holds it starts and stops it.
  const canTell = camera.kind && camera.kind !== "phone";
  if (canTell) buttons.push(camera.state === "off" ? act("Turn on", { on: true }) : act("Turn off", { on: false }));
  if (canTell && camera.state !== "off") buttons.push(act("Start it again", { restart: true }));
  if (camera.can_lock && camera.live) {
    buttons.push(camera.locked ? act("Unlock exposure and focus", { lock: false }) : act("Lock exposure and focus", { lock: true }));
  }
  buttons.push(make("a", { className: "button", href: "/blur?camera=" + encodeURIComponent(camera.name) }, "Blur parts or faces"));
  buttons.push(make("button", { type: "button", onclick: () => remove(camera, path) }, "Remove"));
  if (camera.key === "own") buttons.push(make("button", { type: "button", onclick: () => takeKeyBack(camera) }, "Take its key back"));
  if (camera.check) buttons.unshift(make("button", { type: "button", onclick: () => {
    $("dialog").close();
    setTimeout(() => compare(camera));  // After the first dialog's own end.
  } }, "Has it moved?"));
  const facts = [["Model", camera.device], ["Connected to", camera.computer || camera.from], ["Name for programs", camera.name],
                 ["Key", { own: "Its computer has its own", none: "None yet, so anybody on the field's network can send pictures under its name" }[camera.key]],
                 ["Picture", camera.width && `${camera.width} × ${camera.height}`],
                 ["Exposure and focus", camera.locked && "Locked, they stay as they are"]].filter(([, value]) => value);
  const was = order.indexOf(camera.name) + 1;
  await ask(camera.label || camera.name, [
    make("dl", {}, ...facts.flatMap(([key, value]) => [make("dt", {}, key), make("dd", {}, value)])),
    make("label", {}, "What to call it", make("input", { name: "label", value: camera.label || "", placeholder: camera.name, maxLength: 60 })),
    make("label", {}, "Its place in the order", make("input", { name: "order", type: "number", min: 1, max: order.length, value: was })),
    make("div", { className: "buttons" }, ...buttons),
  ], {
    check: async form => {
      const label = form.get("label").trim(), place = Number(form.get("order"));
      if (label !== (camera.label || "")) await send(path, { label });
      if (place !== was) {
        // The others move over, so every camera gets its number.
        const names = order.filter(name => name !== camera.name);
        names.splice(Math.max(place - 1, 0), 0, camera.name);
        for (const [i, name] of names.entries()) await send("/api/cameras/" + encodeURIComponent(name), { order: i + 1 });
      }
    },
  });
}

// What the camera should see and what it sees now, one after the other in one place: a shift jumps to the eye.
function compare(camera) {
  const picture = make("img", { alt: "" }), says = make("figcaption"), name = encodeURIComponent(camera.name);
  const addresses = { Before: `/right-place/${name}?${Date.now()}`, Now: "" };
  let shows = "Now", by = null;
  const change = async () => {
    const next = shows === "Now" ? "Before" : "Now", image = new Image();
    image.src = addresses[next] || `/picture/${name}?${Date.now()}`;
    if (!await image.decode().then(() => true, () => false)) {
      says.textContent = next === "Now" ? "It sends no picture now." : "There is no picture from before.";
      if (next === "Before") picture.src = `/picture/${name}?${Date.now()}`;
      return;
    }
    shows = next;
    picture.src = image.src;
    says.textContent = next;
  };
  change();
  by = setInterval(change, 900);
  const same = "It looks at the same place";
  ask(`Has ${camera.label || camera.name} moved?`, [
    make("p", {}, camera.check),
    make("figure", { className: "compare" }, picture, says),
    make("p", {}, `If the floor and the walls stay where they are, press "${same}". If they jump, turn the camera back until they fit, ` +
      "or measure the cameras' places again (positions\\measure.bat). Until then its place on the map, and where the robot is driven by it, can be wrong."),
  ], { yes: same, check: () => send("/api/cameras/" + name, { checked: true }) }).finally(() => clearInterval(by));
}

function takeKeyBack(camera) {
  $("dialog").close();
  // After the first dialog's own end.
  setTimeout(() => ask(`Take the key back from ${camera.computer}?`, [make("p", {},
    "No camera on that computer shows any more, until you let it in again. Do this when the computer is lost or given away.")],
  { yes: "Take it back", danger: true, check: () => send("/api/computers/" + encodeURIComponent(camera.computer_id), {}, "DELETE") }));
}

function remove(camera, path) {
  $("dialog").close();
  // After the first dialog's own end.
  setTimeout(() => ask(`Remove ${camera.label || camera.name}?`, [make("p", {}, camera.kind === "network"
    ? "Its address is forgotten. To have it back, add it again."
    : "It leaves this page, the stream and the recordings. A camera that is plugged in can be added again on its own computer.")],
    { yes: "Remove", danger: true, check: () => send(path, {}, "DELETE") }));
}

$("add").onclick = () => ask("Add a camera", [
  make("p", {}, "A USB camera: plug it into a computer that runs the camera program. It shows up here by itself, or is added at http://localhost:8793 on that computer."),
  make("p", {}, make("a", { href: "/phone", target: "_blank", rel: "noopener" }, "Use a phone as a camera"), ": it shows a code to scan, and needs no app."),
  make("p", {}, "A network camera: ", make("a", { href: "http://localhost:8793", target: "_blank", rel: "noopener" }, "the camera setup page"), " can find it on the network."),
  make("p", {}, "If you know it, give the video address of a network camera or of a phone's camera app."),
  make("label", {}, "Address", make("input", { name: "url", required: true, placeholder: "rtsp://10.0.100.60/stream" })),
  make("label", {}, "Short name, if you want to choose it", make("input", { name: "name", pattern: "[a-z0-9][a-z0-9\\-]{0,29}", placeholder: "gate", title: "Small letters, digits and dashes" })),
], { yes: "Add", check: form => send("/api/cameras", { url: form.get("url").trim(), name: form.get("name").trim() }) });

// --- Looking back ---

async function lookBack() {
  if (past) return;
  let list;
  try { list = await getJSON("/history.json"); } catch (problem) { return notice("Looking back does not work: " + problem.message); }
  const all = Object.values(list).flat().map(picture => picture.at);
  if (!all.length) return notice("There are no kept pictures yet.");
  past = { list, first: Math.min(...all), last: Math.max(...all), at: Math.max(...all), pictures: new Map(), playing: false, trail: [...trail] };
  document.body.classList.add("past");
  $("live").hidden = false;
  play();
  goTo(past.at);
  // The receiver deletes them after two minutes. Taking them in now, the oldest first, lets one look for as long as needed.
  const mine = past, waiting = Object.entries(list).flatMap(([name, pictures]) => pictures.map(p => ({ name, ...p }))).sort((a, b) => a.at - b.at);
  await Promise.all([1, 2, 3, 4].map(async () => {
    while (waiting.length && past === mine) {
      const { name, file } = waiting.shift();
      await pictureOf(mine, name, file);
    }
  }));
}

function pictureOf(from, name, file) {
  const path = `/history/${name}/${file}`;
  if (!from.pictures.has(path)) {
    from.pictures.set(path, fetch(path).then(async answer => answer.ok ? URL.createObjectURL(await answer.blob()) : null, () => null));
  }
  return from.pictures.get(path);
}

function goTo(at) {
  const mine = past;
  mine.at = Math.min(Math.max(at, mine.first), mine.last);
  $("when").max = (mine.last - mine.first) / 1000;
  $("when").value = (mine.at - mine.first) / 1000;
  $("ago").textContent = `${clock(mine.at)}, ${Math.round((Date.now() - mine.at) / 1000)} s ago`;
  $("play").textContent = mine.playing ? "Pause" : "Play";
  for (const tile of tiles.values()) {
    const picture = mine.list[tile.name]?.findLast(p => p.at <= mine.at + 500);
    const wanted = tile.wantedPast = picture && mine.at - picture.at < 3000 ? picture.file : null;
    if (!wanted) { tile.still.hidden = true; continue; }
    pictureOf(mine, tile.name, wanted).then(address => {
      if (past !== mine || tile.wantedPast !== wanted) return;
      tile.still.hidden = !address;
      if (address) tile.still.src = address;
    });
  }
  const then = mine.trail.findLast(entry => entry.at <= mine.at);
  map.tell(then && mine.at - then.at < 2000 ? then.status : null, true);
}

async function goLive() {
  if (!past) return;
  const old = past;
  past = null;
  document.body.classList.remove("past");
  $("live").hidden = true;
  $("play").textContent = "Pause";
  $("ago").textContent = "Live";
  $("when").value = $("when").max;
  for (const tile of tiles.values()) tile.still.hidden = true;
  play();
  for (const address of old.pictures.values()) address.then(url => url && URL.revokeObjectURL(url));
}

setInterval(() => {
  if (!past) return;
  if (past.playing) {
    if (past.at >= past.last) past.playing = false;
    goTo(past.at + (past.playing ? 250 : 0));
  } else map.dots.forEach(dot => { dot.seen = performance.now(); });
}, 250);

function playOrPause() {
  if (!past) return lookBack();
  past.playing = !past.playing;
  goTo(past.playing && past.at >= past.last ? past.first : past.at);
}

$("play").onclick = playOrPause;
$("live").onclick = goLive;
$("when").oninput = async () => {
  const part = $("when").value / $("when").max;
  if (!past) await lookBack();
  if (past) { past.playing = false; goTo(past.first + part * (past.last - past.first)); }
};

// --- Which way to tilt the cameras ---

let aiming = false, advice = {}, said = "";

function aim(yes) {
  aiming = yes;
  said = "";
  $("aiming").hidden = !yes;
  document.body.classList.toggle("aiming", yes);
  if (yes) { goLive(); if (corners) mark(false); if (view === "map" || view === "recordings") show("cameras"); }
  if (!yes) for (const tile of tiles.values()) tile.aim.hidden = true;
}

const percent = part => `${Math.round(part * 100)}%`;

function showAdvice(tile, one) {
  // A picture that is blurred while the camera is turned says nothing. What was said before it stays for a moment.
  const now = Date.now(), before = advice[tile.name];
  if (one.problem && before && !before.problem && now - before.at < 3000) one = before;
  else one.at = now;
  advice[tile.name] = one;
  const degrees = Math.max(Math.round(Math.abs(one.turn)), 1), way = one.turn > 0 ? "down" : "up";
  const title = one.problem || (one.turn ? `${way === "down" ? "↓" : "↑"} Tilt ${way} ${degrees}°` : "✓ Leave it like this");
  const sees = one.problem ? "" : one.turn ? `Sees ${percent(one.now)} of the field, could see ${percent(one.best)}` : `Sees ${percent(one.now)} of the field, about the most it can`;
  tile.aim.hidden = !!past || !tile.camera?.live;
  tile.aim.className = "aim" + (one.problem ? " unknown" : one.turn ? "" : " good");
  tile.aim.replaceChildren(make("b", {}, title), make("span", {}, sees));
  if (tile.name !== big || !$("aim-aloud").checked) return;
  // Without the degrees, which change all the time while somebody turns it.
  const words = one.problem ? "I cannot tell" : !one.turn ? "Good, leave it like this" : `${degrees > 5 ? "" : "A little "}${way}`;
  if (words !== said) { speechSynthesis.cancel(); speechSynthesis.speak(new SpeechSynthesisUtterance(words)); }
  said = words;
}

repeat(async () => {
  if (!aiming) return 300;
  let state;
  try { state = await getJSON("/aim.json"); } catch { return 1000; }
  if (!aiming) return 300;
  const field = state.drawing || map.field, measured = Object.keys(state.cameras).length;
  $("aim-says").textContent = !measured ? "First give the file with the measured places, positions.json, while the cameras still hang as they were measured."
    : !field ? "The drawing of the field is missing too: give the file field-map.json."
    : "Turn one slowly and wait a second after each move. Afterwards measure the places again, for the map and the follow program.";
  const all = measured && field ? advise(state, field, $("aim-people").checked) : {};
  for (const tile of tiles.values()) {
    if (measured && field) showAdvice(tile, all[tile.name] || { problem: "Its place is not measured" });
    else tile.aim.hidden = true;
  }
  return 800;
});

$("aim").onclick = () => aim(!aiming);
$("aim-done").onclick = () => aim(false);
$("aim-people").checked = kept.get("aim-people", false);
$("aim-people").onchange = () => kept.set("aim-people", $("aim-people").checked);
$("aim-files").onclick = () => ask("The measured places", [
  make("p", {}, "positions.json, from measuring the cameras' places, and field-map.json, the drawing of the field. The cameras must still hang as they were measured: how they are turned is counted from now."),
  make("label", {}, "Files", make("input", { name: "files", type: "file", accept: ".json", multiple: true, required: true })),
], {
  yes: "Use them",
  check: async form => {
    for (const file of form.getAll("files")) {
      let what;
      try { what = JSON.parse(await file.text()); } catch { throw new Error(`${file.name} cannot be read.`); }
      try { await send("/api/aim", what); } catch (problem) { throw new Error(`${file.name}: ${problem.message}`); }
    }
  },
});

// --- The follow program ---

const robot = (() => {
  const says = make("p", { className: "says" }), facts = make("dl"), log = make("ul");
  const area = make("button", { onclick: () => mark(true) }, "Mark the area");
  const again = make("button", { onclick: () => act({ do: "again" }) }, "Find the robot again");
  const sees = make("button", { onclick: () => {
    seesProgram = !seesProgram;
    sees.setAttribute("aria-pressed", seesProgram);
    sees.textContent = seesProgram ? "Show plain video" : "Show what it sees";
    play();
  } }, "Show what it sees");
  const aloud = make("input", { type: "checkbox", checked: kept.get("aloud", false), onchange: () => kept.set("aloud", aloud.checked) });
  const running = make("div", {}, says, facts, make("div", { className: "buttons" }, sees, area, again),
    make("label", {}, aloud, "Say its messages aloud on this page too"),
    make("p", { className: "hint" }, "Stop the robot ends the driving by the cameras. The real stop is letting go of L1."), log);
  const absent = make("div", {}, make("h2", {}, "The follow program is not running"),
    make("p", {}, "Start start-looking.bat to see people and the robot on the map. The cameras work without it."));
  $("robot").replaceChildren(running, absent);
  let spoken = null;
  return status => {
    running.hidden = !status;
    absent.hidden = !!status;
    if (!status) { spoken = null; return; }
    says.textContent = (status.look_only ? "Only looking. " : "") + status.says;
    const lines = [["Robot", status.connected ? "connected" : "not connected", status.connected],
                   ["Its place", status.robot ? "found" : "not found yet", !!status.robot],
                   ["L1 on the controller", status.held ? "held" : "not held", status.held],
                   ["Area", status.area ? "marked" : "not marked", !!status.area],
                   ["Speech", status.voice, status.voice.startsWith("on")],
                   ["Looks at", `${status.speed} pictures a second`, status.speed > 5]];
    facts.replaceChildren(...lines.flatMap(([key, value, good]) =>
      [make("dt", {}, key), make("dd", { className: good ? "good" : "bad" }, value)]));
    const last = status.log.map(line => line.join("  ")).reverse();
    if (last.join() !== log.dataset.last) {
      log.dataset.last = last.join();
      log.replaceChildren(...last.map(line => make("li", {}, line)));
    }
    if (spoken !== null && aloud.checked) {
      for (const [number, text] of status.spoken) if (number > spoken) speechSynthesis.speak(new SpeechSynthesisUtterance(text));
    }
    spoken = status.spoken.at(-1)?.[0] ?? 0;
  };
})();

async function act(what) {
  try {
    await send("/follow/act", what);
    return true;
  } catch (problem) {
    notice(problem.message);
    return false;
  }
}

// A Stop that did not arrive is said in red, and stays there until one does or a person has closed it.
async function stop() {
  $("stop").textContent = "Stopping";
  try {
    await send("/follow/act", { do: "stop" });
    $("not-stopped").hidden = true;
  } catch {
    $("not-stopped").hidden = false;
  }
  $("stop").textContent = "Stop the robot";
}

let missed = 0;
repeat(async () => {
  let status = null;
  try { status = await getJSON("/follow/status.json", 2500); } catch { }
  // One late answer is no reason to take the Stop button away.
  if (!status && follow && ++missed < 3) return 200;
  const began = status && !follow;
  missed = 0;
  follow = status;
  $("stop").hidden = !status;
  document.body.classList.toggle("no-map", !status && !map.field);
  if (began) getJSON("/follow/field-map.json").then(field => map.setField(field), () => {});
  if (!status && seesProgram) { seesProgram = false; play(); }
  robot(status);
  if (status) {
    const now = Date.now();
    if (!trail.length || now - trail.at(-1).at > 200) trail.push({ at: now, status });
    while (trail.length && now - trail[0].at > 125000) trail.shift();
  }
  if (!past) map.tell(status);
  $("map-says").textContent = past ? (map.status ? "" : "The map was not kept for this moment") : map.says(!!status);
  $("drawing").hidden = !status;
  $("drawing").textContent = map.field ? "Change the drawing" : "Add the drawing";
  return status ? 100 : 3000;
});

$("stop").onclick = $("stop-again").onclick = stop;
$("stop-seen").onclick = () => { $("not-stopped").hidden = true; };
$("mark-undo").onclick = () => { corners.pop(); drawCorners(); };
$("mark-cancel").onclick = () => mark(false);
$("mark-save").onclick = async () => { if (await act({ do: "area", corners })) mark(false); };
$("drawing").onclick = () => ask("The drawing of the field", [
  make("p", {}, "In the field camera map, press Copy map as JSON and paste it here."),
  make("textarea", { name: "map", ariaLabel: "The map as JSON" }),
], {
  yes: "Use it",
  check: async form => {
    let drawn;
    try { drawn = JSON.parse(form.get("map")); } catch { throw new Error("That is not a copied map."); }
    await send("/follow/act", { do: "map", map: drawn });
    map.setField(await getJSON("/follow/field-map.json"));
  },
});

// --- The match, the recordings and the stream: each only when its program answers ---

repeat(async () => {
  let match = null;
  try { match = await getJSON("/fms.json"); } catch { }
  const box = $("match");
  const shown = !!(match?.connected || match?.practice);  // The practice timer runs without the FMS.
  box.hidden = !shown;
  if (!match) return 10000;
  if (shown) {
    box.replaceChildren(make("span", {}, [match.match, match.state].filter(Boolean).join(", ")));
    if (match.running && match.seconds_left != null) box.append(make("b", {}, `${Math.floor(match.seconds_left / 60)}:${String(Math.floor(match.seconds_left) % 60).padStart(2, "0")}`));
    for (const alliance of match.alliances || []) {
      const side = make("span", { className: "side", title: (alliance.teams || []).filter(Boolean).join(", ") }, `${alliance.name} `, make("b", {}, String(alliance.score ?? 0)));
      side.style.setProperty("--side", alliance.color || "#888");
      box.append(side);
    }
    for (const robot of match.robots || []) {
      if (!robot.team) continue;
      const state = robot.stopped ? "stopped" : robot.bypassed ? "bypassed" : !robot.connected ? "not connected" : robot.enabled ? "enabled" : "ready";
      const volts = robot.connected && robot.battery ? `${robot.battery.toFixed(1)} V` : "";
      const word = volts && !robot.stopped ? volts : state;
      const good = robot.connected && !robot.stopped && !(robot.battery && robot.battery < 11);
      box.append(make("span", { className: `robot ${robot.bypassed ? "" : good ? "good" : "bad"}`, title: `${robot.station}: ${state}${volts && ", battery " + volts}` },
        make("b", {}, String(robot.team)), " " + word));
    }
  }
  return 500;
});

let recordBusy = false;

// The FMS's page links to a recording as #recording=<id>.
function openLinked() {
  const id = new URLSearchParams(location.hash.slice(1)).get("recording");
  if (!id) return;
  show("recordings");
  const found = recordings.openById(id);
  if (!found && recordings.askForAll()) return; // It may be an older one. The next answer has them all.
  history.replaceState(null, "", location.pathname);
  if (!found) notice("That recording is not on this computer any more.");
}
addEventListener("hashchange", () => { if (!$("record").hidden) openLinked(); });

repeat(async () => {
  let list = null;
  try { list = await getJSON("/recordings.json" + recordings.query()); } catch { }
  $("views").querySelector("[data-view=recordings]").hidden = $("record").hidden = $("clip").hidden = !list;
  if (!list) { if (view === "recordings") show("both"); return 10000; }
  recordings.tell(list);
  openLinked();
  // A match is recorded by itself. The button is for a recording by hand.
  const going = list.by_hand ?? list.recordings.some(recording => recording.going_on);
  const match = !!list.recording && !going && list.recordings.some(({ going_on, kind }) => going_on && kind === "match");
  $("record").classList.toggle("on", going || match);
  $("record").disabled = match || recordBusy;
  $("record").textContent = match ? "Recording" : going ? "Stop recording" : "Record";
  $("record").onclick = async () => {
    $("record").disabled = recordBusy = true;
    try {
      await (going ? send("/recordings/stop") : send("/recordings/start", { name: "" }));
      notice("");
    } catch (problem) { notice("Recording: " + problem.message); }
    setTimeout(() => { $("record").disabled = recordBusy = false; }, 1500);
  };
  return 1500;
});

$("clip").onclick = async () => {
  $("clip").disabled = true;
  try {
    await send("/recordings/clip", { seconds: 30 });
    $("clip").textContent = "Saved";
  } catch (problem) { notice("The clip was not saved: " + problem.message); }
  setTimeout(() => { $("clip").textContent = "Save last 30 s"; $("clip").disabled = false; }, 2500);
};

repeat(async () => {
  // Set at the end only: the tiles are drawn while this waits.
  stream = await getJSON("http://localhost:8792/state.json", 2500).catch(() => null);
  const link = $("stream");
  link.hidden = !stream?.obs?.connected;  // Until then the bar above says enough.
  if (!stream) return 8000;
  link.textContent = stream.obs?.streaming ? "Streaming live" : stream.obs?.connected && stream.ready !== false ? "OBS is ready" : "Set up the stream";
  return 1000;
});

// --- Keys ---

document.addEventListener("keydown", event => {
  if (event.ctrlKey || event.altKey || event.metaKey || $("dialog").open || event.target.matches("input:not([type=range]):not([type=checkbox]), textarea")) return;
  const digit = /^[1-9]$/.test(event.key) && order[event.key - 1];
  if (view === "recordings" && recordings.key(event)) return event.preventDefault();
  if (event.key === "m") show(view === "both" ? "cameras" : "both");
  else if (event.key === "f") fullScreen();
  else if (event.key === "Escape" && corners) mark(false);
  else if (event.key === "Escape" && aiming) aim(false);
  else if (view === "recordings") return;
  else if (digit) enlarge(digit === big ? null : digit);
  else if (event.key === "0" || event.key === "Escape") enlarge(null);
  else if (event.key.toLowerCase() === "k" && !event.target.matches("input")) playOrPause();
  else if (event.key === "l") goLive();
  else if (event.key === "ArrowLeft" || event.key === "ArrowRight") {
    const step = event.key === "ArrowLeft" ? -1000 : 1000;
    if (past) { past.playing = false; goTo(past.at + step); } else if (step < 0) lookBack(); else return;
  } else return;
  event.preventDefault();
});

function fullScreen() {
  if (document.fullscreenElement) document.exitFullscreen(); else document.documentElement.requestFullscreen().catch(() => {});
}

$("help").onclick = () => ask("Keys", [make("dl", {}, ...[
  ["1 to 9", "One camera large; the same key again shows all"], ["0 or Esc", "All cameras"],
  ["Wheel, drag", "Zoom into the large camera and move around"], ["K", "Pause and look back, or play"],
  ["← →", "One second back or on"], ["L", "Back to live"], ["M", "Map beside the cameras, or not"], ["X", "Mark this moment in what is being recorded"], ["F", "Full screen"],
].flatMap(([key, what]) => [make("dt", {}, key), make("dd", {}, what)]))], { yes: "Close", only: true });

leaveDriverStationKeys(document);
for (const button of $("views").children) button.onclick = () => show(button.dataset.view);
new ResizeObserver(() => { arrange(); drawCorners(); }).observe($("cameras"));
document.addEventListener("visibilitychange", play);
show(["cameras", "both", "map"].includes(view) ? view : "both");

// The live stream's page. Names from cameras, OBS, the FMS and the robot are always put in as text.
"use strict";

const byId = (id) => document.getElementById(id);
const all = (selector) => document.querySelectorAll(selector);
let state = null;
let config = null;
let topics = [];
let testing = false;

function say(text) {
  byId("message").textContent = text;
  byId("message").hidden = !text;
}

async function post(path, body) {
  const response = await fetch(path, {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body),
  });
  const text = await response.text();
  if (response.ok) return JSON.parse(text);
  let problem = text;
  try { problem = JSON.parse(text).error; } catch {}
  throw new Error(problem);
}

const sentence = (text) => text.charAt(0).toUpperCase() + text.slice(1) + (/[.!?]$/.test(text) ? "" : ".");

async function command(body, button) {
  if (button) button.disabled = true;
  try {
    draw(await post("/command", body));
    say("");
    return true;
  } catch (error) {
    say(sentence(error.message));
    return false;
  } finally {
    if (button) button.disabled = false;
  }
}

function setChildren(parent, count, create) {
  while (parent.children.length > count) parent.lastElementChild.remove();
  while (parent.children.length < count) parent.append(create());
  return parent.children;
}

function drawLights() {
  const match = state.fms.match && state.fms.match.connected;
  const lights = [
    ["OBS", state.obs.connected], ["Cameras", state.cameras.some((camera) => camera.live)],
    ["FMS", state.fms.connected || match, true], ["Robot", state.robot.connected, true],
  ];
  const items = setChildren(byId("lights"), lights.length, () => document.createElement("li"));
  lights.forEach(([name, good, optional], i) => {
    items[i].textContent = name + (good ? "" : optional ? " not there" : " not connected");
    items[i].className = good ? "good" : optional ? "" : "bad";
  });
  const air = byId("onair");
  air.classList.toggle("on", state.obs.streaming);
  air.textContent = state.obs.streaming ? "Live" : state.obs.recording ? "Recording, not live" : "Not live";
}

// The one thing to do next, while something is still missing.
function drawStart() {
  let heading = "", text = "", label = "", action = "", step = 1;
  if (!state.obs.installed) {
    heading = "Install OBS Studio";
    text = "The live stream is made with OBS Studio, a free program, and it is not on this computer. Download it, " +
      "install it with the choices it suggests, and come back to this page. It goes on by itself.";
    [label, action] = ["Open obsproject.com", "https://obsproject.com/download"];
  } else if (state.obs.open) {
    step = 2;
    heading = state.obs.problem.includes("starting") ? "OBS is starting" : "Look at OBS";
    text = state.obs.problem + " This page goes on by itself.";
  } else if (!state.obs.connected) {
    step = 2;
    heading = "Open OBS";
    text = (state.obs.problem ? state.obs.problem + " " : "") + "This opens OBS on this computer and connects to it.";
    [label, action] = ["Open OBS", "open-obs"];
  } else if (!state.ready && (state.obs.streaming || state.obs.recording)) {
    step = 3;
    heading = "OBS is busy";
    text = "OBS is streaming or recording with scenes of your own. Stop that in OBS first; then this page can set it up.";
  } else if (!state.ready) {
    step = 3;
    heading = "Set up OBS";
    text = "This makes a scene for each camera, the overlays and the replay in a scene collection and a profile called " +
      "Galaxia. Your own scenes and settings stay as they are; you find them in OBS under Scene Collection and Profile.";
    [label, action] = ["Set up OBS", "set-up"];
  }
  byId("start").hidden = !heading;
  // OBS that went away during a stream is not a first step any more.
  byId("start-step").textContent = state.obs.problem && state.obs.problem.includes("during the stream") ? "" : "Step " + step + " of 3";
  document.body.classList.toggle("no-obs", !state.obs.connected);
  byId("start-heading").textContent = heading;
  byId("start-text").textContent = text;
  byId("start-button").hidden = !label;
  byId("start-button").textContent = label;
  byId("start-button").dataset.command = action;
}

function drawCameras() {
  const tiles = setChildren(byId("cameras"), state.cameras.length, () => {
    const tile = document.createElement("button");
    tile.className = "camera";
    const picture = document.createElement("img"), line = document.createElement("span");
    picture.alt = "";
    picture.onerror = () => { picture.style.visibility = "hidden"; };
    picture.onload = () => { picture.style.visibility = "visible"; };
    line.append(document.createElement("b"), document.createElement("small"));
    tile.append(picture, document.createElement("i"), line);
    tile.onclick = () => command({ command: "camera", camera: tile.dataset.name });
    const cell = document.createElement("div"), label = document.createElement("label"), box = document.createElement("input");
    cell.className = "cell";
    label.className = "keep-off";
    box.type = "checkbox";
    box.onchange = () => command({ command: "off-stream", camera: tile.dataset.name, on: box.checked });
    label.append(box, "Keep off the stream");
    const why = document.createElement("p");
    why.className = "why";
    cell.append(tile, label, why);
    return cell;
  });
  state.cameras.forEach((camera, i) => {
    const [tile, label, why] = tiles[i].children, [picture, activity, line] = tile.children;
    tile.dataset.name = camera.name;
    tile.disabled = !state.ready || camera.off;
    if (label.firstChild !== document.activeElement) label.firstChild.checked = camera.off;
    why.textContent = camera.live ? "" : camera.state === "off" ? "Turned off on the cameras page." : camera.problem ||
      (camera.faces ? camera.off ? "Kept off, as its faces are to be blurred, and live nothing does that." :
        "Viewers see faces: live nothing blurs them." : "");
    why.hidden = !why.textContent;
    tile.setAttribute("aria-pressed", camera.name === state.camera);
    if (camera.live) picture.src = "/camera/" + encodeURIComponent(camera.name) + "?" + Date.now();
    else picture.style.visibility = "hidden";
    activity.style.width = camera.activity + "%";
    line.children[0].textContent = camera.label;
    line.children[1].textContent = !camera.live ? "off" : i < 9 ? String(i + 1) : "";
    line.children[1].className = camera.live ? "" : "off";
  });
  byId("camera-problem").textContent = state.camera_problem || (state.cameras.length ? "" : "No camera has reported yet.");
  byId("camera-problem").hidden = !byId("camera-problem").textContent;
}

const fixes = {
  "open-obs": "Open OBS", "set-up": "Set up OBS", "test-upload": "Test it", key: "Give the key", cameras: "Look at them", quality: "Choose the quality",
};

function fix(what, button) {
  if (what === "cameras") return window.open("http://localhost:8791", "galaxia-8791");
  if (what === "test-upload") return byId("test-upload").click();
  const panel = { key: "key-panel", quality: "picture-panel" }[what];
  if (!panel) return command({ command: what }, button);
  byId(panel).open = true;
  byId(panel).scrollIntoView({ block: "center" });
  byId(panel).querySelector(what === "key" ? "[name=key]" : "[data-setting=quality]").focus();
}

// The whole of it in a few words: may one go live, or how does it go.
function drawVerdict() {
  const missing = state.checks.filter((check) => check.state === "bad").length;
  const notes = state.checks.filter((check) => check.state === "note").length;
  const things = (count) => count === 1 ? "1 thing" : count + " things";
  const [text, look] = state.obs.streaming ? state.health.verdict === "bad" ? ["Live, with trouble", "bad"] :
      state.health.verdict === "poor" ? ["Live, not quite well", "note"] : ["Live, all is well", "good"] :
    missing ? ["Not ready: " + things(missing) + " missing", "bad"] :
    notes ? ["Ready to go live, " + things(notes) + " to know", "note"] : ["Ready to go live", "good"];
  if (byId("verdict").textContent !== text) byId("verdict").textContent = text;
  byId("verdict").className = look;
}

function drawStream() {
  drawVerdict();
  const items = setChildren(byId("checks"), state.checks.length, () => {
    const item = document.createElement("li"), button = document.createElement("button");
    button.onclick = () => fix(button.dataset.fix, button);
    item.append(document.createElement("span"), button);
    return item;
  });
  // What is missing comes first.
  const weight = { bad: 0, note: 1, good: 2 };
  const sorted = [...state.checks].sort((a, b) => weight[a.state] - weight[b.state]);
  sorted.forEach((check, i) => {
    const [text, button] = items[i].children;
    text.textContent = check.text;
    items[i].className = check.state;
    button.hidden = !fixes[check.fix];
    button.textContent = fixes[check.fix] || "";
    button.dataset.fix = check.fix || "";
  });
  byId("checks").hidden = state.obs.streaming;
  const health = byId("health"), now = state.health;
  health.hidden = !state.obs.streaming;
  health.className = now.verdict;
  const minutes = Math.floor(now.seconds / 60), seconds = String(now.seconds % 60).padStart(2, "0");
  health.textContent = (now.advice || "The stream is healthy.") + " " + minutes + ":" + seconds + ", " +
    (now.kbps / 1000).toFixed(1) + " Mbit/s, " + now.dropped_percent.toFixed(1) + "% dropped, OBS uses " +
    now.cpu_percent.toFixed(0) + "% of the processor.";
  // The list of checks is away while streaming, and a camera can still go off.
  const dark = state.cameras.filter((camera) => !camera.live && !camera.off && camera.state !== "off").map((camera) => camera.label);
  if (dark.length) health.textContent += " Off now: " + dark.join(", ") + ".";

  const live = byId("live");
  live.textContent = state.obs.streaming ? "End stream" : "Go live";
  live.className = state.obs.streaming ? "end" : "main";
  live.disabled = !state.obs.streaming && state.checks.some((check) => check.state === "bad");
  const record = byId("record");
  record.textContent = state.obs.recording ? "Stop recording" : "Record";
  record.disabled = !state.obs.connected;
  byId("test-upload").hidden = state.obs.streaming;
  const test = state.test, tried = setChildren(byId("test-results"), test.results.length, () => document.createElement("li"));
  test.results.forEach((result, i) => {
    tried[i].textContent = result.text;
    tried[i].className = result.state;
  });
  byId("test-results").hidden = state.obs.streaming;
  byId("test-everything").hidden = state.obs.streaming;
  byId("test-running").hidden = state.obs.streaming;
  byId("test-everything").disabled = !state.ready || !!test.running;
  byId("test-running").textContent = test.running ? "Trying: " + test.running + ". This takes about a minute, and nobody sees it." :
    test.results.length ? "What the last check found:" : "";
  if (!testing) byId("upload").textContent = "";
  const chapters = byId("chapters").querySelector("textarea");
  byId("chapters").hidden = !state.chapters;
  if (chapters.value !== (state.chapters || "")) chapters.value = state.chapters || "";
  byId("file").textContent = state.obs.last_file ? "Last recording: " + state.obs.last_file : "";
}

function drawSound() {
  const rows = setChildren(byId("sound"), state.sound.length, () => {
    const row = document.createElement("label"), box = document.createElement("input");
    row.className = "switch";
    box.type = "checkbox";
    box.onchange = () => command({ command: "mute", input: row.dataset.name, on: !box.checked });
    row.append(box, document.createElement("span"));
    return row;
  });
  state.sound.forEach((input, i) => {
    rows[i].dataset.name = input.name;
    rows[i].children[0].checked = !input.muted;
    rows[i].children[1].textContent = "Viewers hear " + input.name;
  });
}

function draw(latest) {
  state = latest;
  drawLights();
  drawStart();
  drawCameras();
  drawStream();
  drawSound();
  for (const button of all("[data-layout]")) {
    button.setAttribute("aria-pressed", button.dataset.layout === state.layout);
    button.disabled = !state.ready;
  }
  byId("auto").checked = state.auto;
  const replay = byId("replay");
  replay.setAttribute("aria-pressed", state.replaying);
  replay.disabled = !state.replay_ready || state.replaying;
  replay.title = state.replay_ready ? "" : "Replays work while streaming or recording";
  byId("fms-state").textContent = (state.fms.connected ? "Connected to the FMS at " :
    state.fms.sign_in ? "A sign-in is wanted by the FMS at " : "No FMS at ") + state.fms.address +
    (state.fms.drives_obs ? ". The FMS drives OBS itself, so it does the match recordings and scenes." : ".");
  byId("last-film").textContent = state.film_problem || (state.last_film ? "Last film: " + state.last_film : "");
  byId("robot-state").textContent = state.robot.connected ? state.robot.problem || "The robot is connected." :
    (state.robot.problem || "Give a team number to read the robot's values.") + " Nothing is shown while it is off.";
  for (const row of byId("tiles").children) {
    const tile = state.robot.tiles.find((one) => one.topic === row.dataset.topic);
    row.querySelector(".now").textContent = !tile || !tile.kind ? "no value" :
      tile.kind === "number" ? tile.value.toFixed(tile.decimals) + " " + tile.unit :
      tile.value === true ? "Yes" : tile.value === false ? "No" : String(tile.value);
  }
}

const field = (name) => name.split(".").reduce(([, value], part) => [value, value[part], part], [null, config]);

function drawConfig() {
  for (const input of all("[data-setting]")) {
    if (input === document.activeElement) continue;
    const value = field(input.dataset.setting)[1];
    if (input.type === "checkbox") input.checked = value; else input.value = value;
  }
  const form = byId("title");
  if (!form.contains(document.activeElement)) {
    form.heading.value = config.title.heading;
    form.text.value = config.title.text;
  }
  drawTiles();
}

async function saveConfig() {
  try {
    config = await post("/config", config);
    say("");
  } catch (error) {
    say(sentence(error.message));
    config = await (await fetch("/config.json")).json();
  }
  drawConfig();
}

const opened = new Set();

function drawTiles() {
  byId("tiles").replaceChildren(...config.robot.tiles.map((tile, i) => {
    const row = document.createElement("details"), head = document.createElement("summary");
    const topic = document.createElement("div"), fields = document.createElement("div");
    row.className = "tile-row";
    row.dataset.topic = tile.topic;
    row.open = opened.has(tile.topic);
    row.ontoggle = () => { if (row.open) opened.add(tile.topic); else opened.delete(tile.topic); };
    topic.className = "topic";
    topic.textContent = tile.topic;
    const now = document.createElement("b");
    now.className = "now";
    head.append(tile.label, now);
    fields.className = "fields";
    const add = (label, key, kind) => {
      const wrap = document.createElement("label"), input = document.createElement(kind === "select" ? "select" : "input");
      if (kind === "select") {
        for (const [value, text] of [["number", "Number"], ["bar", "With a bar"], ["graph", "With a graph"]]) {
          input.append(new Option(text, value));
        }
      } else {
        input.type = kind;
        if (kind === "number") input.step = "any";
      }
      input.value = tile[key];
      input.onchange = () => {
        tile[key] = kind === "number" ? Number(input.value) : input.value;
        saveConfig();
      };
      wrap.append(label, input);
      fields.append(wrap);
    };
    add("Name", "label", "text");
    add("Unit", "unit", "text");
    add("Shown as", "style", "select");
    add("Decimals", "decimals", "number");
    if (tile.style !== "number") {
      add("Lowest", "min", "number");
      add("Highest", "max", "number");
    }
    const buttons = document.createElement("div");
    buttons.className = "row";
    const button = (text, act) => {
      const one = document.createElement("button");
      one.textContent = text;
      one.onclick = () => { act(); saveConfig(); };
      buttons.append(one);
      return one;
    };
    button("Move up", () => config.robot.tiles.splice(i - 1, 0, ...config.robot.tiles.splice(i, 1))).disabled = i === 0;
    button("Remove", () => config.robot.tiles.splice(i, 1));
    row.append(head, topic, fields, buttons);
    return row;
  }));
}

async function loadTopics() {
  topics = await (await fetch("/topics.json")).json();
  byId("topics").replaceChildren(...topics.map((topic) => new Option(topic.type + " " + topic.unit, topic.name)));
}

function addTopic() {
  const input = byId("topic-search"), topic = topics.find((one) => one.name === input.value);
  if (!topic) return;
  input.value = "";
  if (config.robot.tiles.some((tile) => tile.topic === topic.name)) return;
  config.robot.tiles.push({
    topic: topic.name, label: topic.label, unit: "", decimals: topic.type === "int" ? 0 : 1, style: "number", min: 0, max: 0,
  });
  saveConfig();
}

let previewing = false;
function preview() {
  if (previewing || document.hidden) return;
  const image = byId("preview").querySelector("img");
  if (!state || !state.obs.connected) { image.hidden = true; return; }
  previewing = true;
  const next = new Image();
  next.onload = () => { image.src = next.src; image.hidden = false; previewing = false; };
  next.onerror = () => { previewing = false; };
  next.src = "/preview.jpg?" + Date.now();
}

async function refresh() {
  try {
    const response = await fetch("/state.json");
    draw(await response.json());
    if (!config) {
      config = await (await fetch("/config.json")).json();
      drawConfig();
    }
    if (byId("message").dataset.gone) { say(""); delete byId("message").dataset.gone; }
  } catch {
    say("The live stream's program on this computer has stopped. OBS goes on with what it is doing.");
    byId("message").dataset.gone = "1";
  }
}

for (const button of all("[data-layout]")) {
  button.onclick = () => command({ command: "layout", layout: button.dataset.layout }, button);
}
byId("start-button").onclick = (event) => {
  const action = event.target.dataset.command;
  if (action.startsWith("https:")) window.open(action, "_blank", "noopener");
  else command({ command: action }, event.target);
};
byId("replay").onclick = () => command({ command: "replay" });
byId("auto").onchange = (event) => command({ command: "auto", on: event.target.checked });
byId("record").onclick = (event) => command({ command: "record", on: !state.obs.recording }, event.target);
byId("test-everything").onclick = (event) => command({ command: "test-everything" }, event.target);
byId("test-upload").onclick = async (event) => {
  testing = true;
  byId("upload").textContent = "Sending test data for ten seconds. Nothing goes to your channel.";
  await command({ command: "test-upload" }, event.target);
  testing = false;
  draw(state);
};
byId("copy-chapters").onclick = async (event) => {
  await navigator.clipboard.writeText(state.chapters);
  event.target.textContent = "Copied";
  setTimeout(() => { byId("copy-chapters").textContent = "Copy chapters"; }, 2000);
};
byId("refresh").onclick = (event) => command({ command: "refresh" }, event.target);
byId("again").onclick = (event) => command({ command: "set-up" }, event.target);
byId("live").onclick = () => {
  if (state.obs.streaming) {
    byId("confirm").querySelector("h2").textContent = "End the stream?";
    byId("confirm").querySelector("p").hidden = true;
    byId("confirm").querySelector("[value=yes]").textContent = "End stream";
  } else {
    byId("confirm").querySelector("h2").textContent = "Go live?";
    byId("confirm").querySelector("p").hidden = false;
    byId("confirm").querySelector("[value=yes]").textContent = "Go live";
    byId("confirm-service").textContent = state.service.name;
  }
  byId("confirm").dataset.command = state.obs.streaming ? "end-stream" : "go-live";
  byId("confirm").showModal();
};
for (const button of byId("confirm").querySelectorAll("button")) {
  button.onclick = () => {
    byId("confirm").close();
    if (button.value === "yes") command({ command: byId("confirm").dataset.command, confirm: true }, byId("live"));
  };
}
byId("service").elements.service.onchange = (event) => { byId("server-row").hidden = event.target.value !== "custom"; };
byId("service").onsubmit = async (event) => {
  event.preventDefault();
  const form = event.target.elements;
  const done = await command({ command: "service", service: form.service.value, server: form.server.value, key: form.key.value });
  if (done) form.key.value = "";
};
byId("title").onsubmit = async (event) => {
  event.preventDefault();
  const form = event.target.elements;
  await command({ command: "title", heading: form.heading.value, text: form.text.value, minutes: Number(form.minutes.value) });
  config = await (await fetch("/config.json")).json();
};
byId("robot-panel").ontoggle = loadTopics;
byId("topic-search").onfocus = loadTopics;
byId("topic-search").onchange = addTopic;
for (const input of all("[data-setting]")) {
  input.onchange = () => {
    const [parent, value, key] = field(input.dataset.setting);
    parent[key] = input.type === "checkbox" ? input.checked : typeof value === "number" ? Number(input.value) : input.value;
    saveConfig();
  };
}
document.addEventListener("keydown", (event) => {
  if (event.ctrlKey || event.altKey || event.metaKey || event.repeat || byId("confirm").open || !state) return;
  if (event.target.closest("input:not([type=checkbox]), select, textarea")) return;
  const key = event.key.toLowerCase(), layout = { f: "full", s: "insets", g: "all", t: "title" }[key];
  const camera = state.cameras[Number(key) - 1];
  if (layout) command({ command: "layout", layout });
  else if (camera) command({ command: "camera", camera: camera.name });
  else if (key === "r") command({ command: "replay" });
  else if (key === "a") command({ command: "auto", on: !state.auto });
});
refresh();
setInterval(refresh, 1000);
setInterval(preview, 500);

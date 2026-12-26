// The page of galaxia-device-setup: choosing a kit, its parts list and wiring, loading a board and trying it.
"use strict";

const $ = id => document.getElementById(id);
const STATIONS = ["R1", "R2", "R3", "B1", "B2", "B3"];
const KEPT = "galaxia-device-setup"; // What the last board was given, so that the next one needs less typing.

let catalog = null;
let kit = null;       // The kit on the page.
let parts = [];       // Its parts, each with `on` for the optional ones.
let plan = null;
let mode = "real";    // Or "pretend".
let pretending = false;
let loadingPort = "";
let livePort = "";    // The port whose board answers with settings.
let look = null;

// Small helpers

function element(tag, options = {}, ...children) {
  const node = document.createElement(tag);
  for (const [key, value] of Object.entries(options)) {
    if (key in node) node[key] = value; else node.setAttribute(key, value);
  }
  node.append(...children);
  return node;
}

async function call(path, body) {
  const answer = await fetch(path, body === undefined ? {} : {
    method: "POST", headers: {"Content-Type": "application/json"}, body: JSON.stringify(body),
  });
  const text = await answer.text();
  let data;
  try { data = JSON.parse(text); } catch { throw new Error(text || "this program gave no answer"); }
  if (!answer.ok) throw new Error(data.error);
  return data;
}

async function askReal(request, port = $("port").value) {
  const data = await call("/api/board", {port, request});
  if (!data.ok) throw new Error(data.error);
  return data;
}

async function askPretend(request) {
  const data = await call("/api/pretend", {request});
  if (!data.ok) throw new Error(data.error);
  return data;
}

function say(error) {
  $("problem").textContent = error ? sentence(error.message) : "";
  $("problem").hidden = !error;
}

function sentence(text) {
  text = text.charAt(0).toUpperCase() + text.slice(1);
  return /[.!?]$/.test(text) ? text : text + ".";
}

function kept() {
  try { return JSON.parse(localStorage.getItem(KEPT)) || {}; } catch { return {}; }
}

function keep(values) {
  try { localStorage.setItem(KEPT, JSON.stringify({...kept(), ...values})); } catch { /* it only saves typing */ }
}

// The list of kits

function drawCatalog() {
  for (const group of catalog.groups) {
    const cards = element("div", {className: "cards"});
    for (const one of catalog.kits.filter(one => one.group === group)) {
      cards.append(element("a", {className: "card", href: "#" + one.id},
        element("strong", {textContent: one.title}), element("span", {textContent: one.summary})));
    }
    $("groups").append(element("h2", {textContent: group}), cards);
  }
}

function route() {
  const id = decodeURIComponent(location.hash.slice(1));
  kit = catalog.kits.find(one => one.id === id) || null;
  $("choose").hidden = kit !== null;
  $("kit").hidden = kit === null;
  if (pretending) stopPretending();
  livePort = "";
  say();
  if (kit) openKit();
  document.title = kit ? kit.title + " - Galaxia device setup" : "Galaxia device setup";
  scrollTo(0, 0);
}

// One kit

const BOARDS = {
  devkit: "ESP32 DevKit (Wi-Fi, USB socket)", eth: "WT32-ETH01 (network cable)",
};

function board() { return document.querySelector("#boards input:checked").value; }

function openKit() {
  $("title").textContent = kit.title;
  $("summary").textContent = kit.summary;
  $("without").textContent = kit.withoutFms;
  $("build").replaceChildren(...kit.build.map(text => element("li", {textContent: text})));
  if (kit.case) $("build").append(element("li", {textContent: "Printed case: " + kit.case + "."}));
  const last = kept();
  $("boards").replaceChildren(element("legend", {textContent: "Board"}), ...kit.boards.map((id, i) => {
    const pick = element("input", {type: "radio", name: "board", value: id, checked: i === 0});
    pick.addEventListener("change", boardChanged);
    const best = i === 0 && kit.boards.length > 1 ? " - recommended" : "";
    return element("label", {className: "choice"}, pick, BOARDS[id] + best);
  }));
  const places = {
    station: STATIONS, alliance: ["red", "blue"], field: ["field"], "": ["", "field", "red", "blue", ...STATIONS],
  }[kit.place || ""];
  const names = {red: "Red alliance", blue: "Blue alliance", field: "The field", "": "Not one place"};
  $("place").replaceChildren(...places.map(id => element("option", {
    value: id, textContent: names[id] ?? (id[0] === "R" ? "Red" : "Blue") + " station " + id[1] + " (" + id + ")",
  })));
  $("ssid").value = last.ssid ?? "galaxia-devices";
  $("pass").value = last.pass ?? "galaxia-field";
  $("fms").value = last.fms ?? "10.0.100.5";
  $("pretendFms").value = last.pretendFms ?? "localhost";
  parts = [];
  suggestName();
  boardChanged();
  findPorts();
}

function boardChanged() {
  const id = board();
  const added = parts.filter(part => part.added).map(part => ({...part, pin: 0, pin2: 0}));
  const before = new Map(parts.map(part => [part.id, part]));
  parts = kit.parts.map(part => {
    const pins = part.pins[id] || [];
    const fresh = {...part, on: true, ...before.get(part.id)};
    return {...fresh, pin: pins[0] || 0, pin2: pins[1] || 0};
  }).concat(added);
  const nets = id === "eth" ? ["eth", "wifi", "usb"] : ["wifi", "usb"];
  const words = {eth: "Network cable", wifi: "Wi-Fi", usb: "Its USB cable, into the FMS computer"};
  $("net").replaceChildren(...nets.map(one => element("option", {value: one, textContent: words[one]})));
  $("ethSteps").hidden = id !== "eth";
  netChanged();
  drawParts();
  makePlan();
}

function netChanged() {
  $("wifi").hidden = $("net").value !== "wifi";
  $("address").hidden = $("net").value === "usb";
}

let namedByHand = false;
function suggestName() {
  namedByHand = false;
  const place = $("place").value;
  $("name").value = kit.title + (place && place !== "field" ? " " + place : "");
}

// What of a part a person may change, in words.
const FIELDS = {
  strip: {n: "Number of LEDs", limit: "Brightness, 0.1 to 1"},
  digits: {n: "LEDs in each segment", limit: "Brightness, 0.1 to 1"},
  matrix: {n: "Number of 8 x 8 blocks", limit: "Brightness, 0.1 to 1"},
  relay: {max: "Longest time on (ms)", rest: "Shortest rest (ms)"},
  servo: {min: "Shortest pulse (us)", max: "Longest pulse (us)"},
  counter: {us: "Ignore bounces shorter than (us)"},
  button: {ms: "Ignore bounces shorter than (ms)"},
  battery: {full: "Millivolts at the pin when full", empty: "Millivolts at the pin when empty"},
};

function drawParts() {
  $("parts").replaceChildren(...parts.map(part => {
    const fields = element("div", {className: "fields"});
    const field = (label, value, change, type = "number") => {
      const input = element("input", {type, value: value ?? "", step: "any"});
      input.addEventListener("change", () => { change(input.value); makePlan(); });
      fields.append(element("div", {}, element("label", {}, label, input)));
    };
    field("Name", part.name, value => { part.name = value; }, "text");
    for (const [key, label] of Object.entries(FIELDS[part.t] || {})) {
      field(label, part[key], value => { part[key] = Number(value) || undefined; });
    }
    if ((part.t === "lamp" || part.t === "relay") && part.via !== "led") {
      const low = element("input", {type: "checkbox", checked: Boolean(part.low)});
      low.addEventListener("change", () => { part.low = low.checked; makePlan(); });
      fields.append(element("label", {className: "choice"}, low, "Its switch board turns on with a low signal"));
    }
    if (part.t === "tag") {
      field("What each tag means, as number=word, ...", Object.entries(part.tags || {}).map(one => one.join("=")).join(", "),
        value => {
          part.tags = Object.fromEntries(value.split(",").map(one => one.split("=").map(word => word.trim()))
            .filter(one => one.length === 2 && one[0] && one[1]).map(one => [one[0].toLowerCase(), one[1]]));
        }, "text");
    }
    const head = element("div", {className: "head"});
    if (part.optional) {
      const pick = element("input", {type: "checkbox", checked: part.on});
      pick.addEventListener("change", () => { part.on = pick.checked; makePlan(); });
      head.append(element("label", {className: "choice name"}, pick, part.name + " (optional)"));
    } else {
      head.append(element("span", {className: "name", textContent: part.name}));
    }
    if (part.added) {
      const remove = element("button", {type: "button", textContent: "Remove"});
      remove.addEventListener("click", () => { parts.splice(parts.indexOf(part), 1); drawParts(); makePlan(); });
      head.append(remove);
    }
    return element("div", {className: "part"}, head,
      element("details", {}, element("summary", {className: "muted", textContent: "Change it"}), fields));
  }));
  const pick = element("select", {}, element("option", {value: "", textContent: "Add a part..."}),
    ...catalog.partKinds.filter(one => !one.devkitOnly || board() === "devkit")
      .map(one => element("option", {value: one.type, textContent: one.title, title: one.about})));
  pick.setAttribute("aria-label", "Add a part");
  pick.addEventListener("change", () => addPart(pick.value));
  $("add").replaceChildren(pick);
}

function addPart(type) {
  const kind = catalog.partKinds.find(one => one.type === type);
  if (!kind) return;
  const same = parts.filter(part => part.t === type).length;
  const part = {...structuredClone(kind.fresh), added: true, on: true};
  let number = same + 1;
  while (parts.some(one => one.id === type + number)) number++;
  part.id = type + number;
  if (same) part.name += " " + number;
  parts.push(part);
  drawParts();
  makePlan();
}

function wantedParts() {
  return parts.filter(part => part.on).map(({on, added, pins, optional, ...part}) => part);
}

function wantedConfig() {
  const net = $("net").value;
  return {
    kind: kit.id, name: $("name").value.trim(), place: $("place").value, board: board(), net,
    ssid: net === "wifi" ? $("ssid").value.trim() : "", pass: net === "wifi" ? $("pass").value : "",
    fms: net === "usb" ? "" : $("fms").value.trim(),
  };
}

let planNumber = 0;
async function makePlan() {
  const number = ++planNumber;
  try {
    const made = await call("/api/plan", {config: wantedConfig(), parts: wantedParts()});
    if (number !== planNumber) return; // A newer one is on its way.
    plan = made;
  } catch (error) {
    say(error);
    return;
  }
  // Pins the program chose stay with their part, so that adding another one moves nothing.
  const chosen = parts.filter(part => part.on);
  (plan.parts || []).forEach((part, i) => { Object.assign(chosen[i], {pin: part.pin, pin2: part.pin2}); });
  const nothing = !chosen.length;
  $("planProblem").textContent = plan.problem ? (nothing ? "Add a part to begin." : sentence(plan.problem)) : "";
  if (plan.wiring) {
    const picture = "data:image/svg+xml;charset=utf-8," + encodeURIComponent(plan.wiring);
    $("wiring").src = picture;
    $("wiring").alt = "Wiring: " + plan.parts.map(part => part.name + " on pin " + part.pin +
      (part.pin2 ? " and " + part.pin2 : "")).join(", ");
  }
  $("buy").replaceChildren(...(plan.buy || []).map(item => element("tr", {},
    element("td", {className: "count", textContent: item.count + " x"}),
    element("td", {}, item.name, ...(item.note ? [element("br"),
      element("span", {className: "muted", textContent: item.note})] : [])),
    element("td", {className: "num", textContent: "$" + (item.price * item.count).toFixed(item.price < 1 ? 1 : 0)}))),
  element("tr", {}, element("td"), element("td", {}, element("strong", {textContent: "Together about"})),
    element("td", {className: "num"}, element("strong", {textContent: "$" + (plan.total || 0)}))));
  for (const id of ["load", "send", "startPretend"]) $(id).disabled = Boolean(plan.problem);
}

$("big").addEventListener("click", event => {
  // A page may not open a picture that is part of its own text, so it goes through a file of its own.
  event.preventDefault();
  if (plan?.wiring) open(URL.createObjectURL(new Blob([plan.wiring], {type: "image/svg+xml"})));
});

// A real board

let portsText = "";
async function findPorts() {
  let ports;
  try { ports = await call("/api/ports"); } catch (error) { say(error); return; }
  ports.sort((a, b) => b.likely - a.likely);
  const text = JSON.stringify(ports);
  if (text === portsText) return;
  portsText = text;
  const before = $("port").value;
  $("port").replaceChildren(...ports.map(one =>
    element("option", {value: one.name, textContent: one.name + (one.about ? " - " + one.about : "")})));
  if (!ports.length) $("port").append(element("option", {value: "", textContent: "Plug the board in with a USB cable"}));
  if (ports.some(one => one.name === before)) $("port").value = before;
}

function sleep(ms) { return new Promise(done => setTimeout(done, ms)); }

async function answers(seconds) {
  for (const end = Date.now() + seconds * 1000; Date.now() < end;) {
    try { return await askReal({galaxia: "hello"}); } catch { await sleep(500); }
  }
  throw new Error("the board does not answer: unplug it, plug it in again and press \"Only send the settings\"");
}

// What to say when the board does not hear the Wi-Fi it is about to get. Nothing is wrong if the field is elsewhere.
async function missingWifi(ssid) {
  let names;
  try {
    const {networks} = await askReal({galaxia: "networks"});
    names = [...new Set(networks.map(one => one.ssid).filter(Boolean))];
  } catch { return ""; } // A board that is connected already does not look.
  if (!names.length || names.includes(ssid)) return "";
  return "It does not hear a Wi-Fi called \"" + ssid + "\" here. Capital letters count. It hears: " + names.join(", ") + ".";
}

async function sendSettings() {
  await makePlan();
  if (plan.problem) throw new Error(plan.problem);
  const {ssid, pass, fms} = plan.config;
  keep(ssid ? {ssid, pass, fms} : fms ? {fms} : {});
  $("loadText").textContent = "Looking for the Wi-Fi, then sending the settings.";
  const warning = ssid ? await missingWifi(ssid) : "";
  await askReal({galaxia: "set", config: plan.config});
  await sleep(1500);
  await answers(15);
  livePort = $("port").value;
  $("loadText").textContent = "The board has its settings. Try its parts below. " + warning;
  drawLive();
}

async function whileBusy(work) {
  say();
  for (const id of ["load", "send", "port"]) $(id).disabled = true;
  livePort = "";
  try { await work(); } catch (error) { say(error); $("loadText").textContent = ""; }
  $("bar").hidden = true;
  loadingPort = "";
  for (const id of ["load", "send", "port"]) $(id).disabled = false;
}

$("load").addEventListener("click", () => whileBusy(async () => {
  const port = $("port").value;
  if (!port) throw new Error("plug the board in with a USB cable that carries data");
  loadingPort = port;
  await call("/api/load", {port, board: board()});
  $("bar").hidden = false;
  for (;;) {
    const now = await call("/api/load");
    $("bar").value = now.percent;
    $("loadText").textContent = now.running ? now.step + "... " + now.percent + " %. Leave it plugged in." : "";
    if (now.error) throw new Error(now.error);
    if (now.done) break;
    await sleep(300);
  }
  if (board() === "eth") $("loadText").textContent = "Loaded. Take the wire off IO0, then switch its power off and on.";
  await answers(board() === "eth" ? 120 : 20);
  await sendSettings();
}));

$("send").addEventListener("click", () => whileBusy(async () => {
  if (!$("port").value) throw new Error("plug the board in with a USB cable that carries data");
  await answers(4);
  await sendSettings();
}));

$("ssid").addEventListener("focus", async () => {
  if ($("found").children.length || !$("port").value || loadingPort) return;
  try {
    const {networks} = await askReal({galaxia: "networks"});
    $("found").replaceChildren(...[...new Set(networks.map(one => one.ssid).filter(Boolean))]
      .map(name => element("option", {value: name})));
  } catch { /* the board may be new or busy; the name can be typed */ }
});

// A pretended board

async function stopPretending() {
  pretending = false;
  look = null;
  drawLive();
  try { await call("/api/pretend", {stop: true}); } catch (error) { say(error); }
}

$("startPretend").addEventListener("click", async () => {
  say();
  await makePlan();
  const config = {...plan.config, net: board() === "eth" ? "eth" : "wifi", ssid: board() === "eth" ? "" : "pretended",
    pass: "", fms: $("pretendFms").value.trim()};
  keep({pretendFms: config.fms});
  try {
    await call("/api/pretend", {start: config});
    pretending = true;
    drawLive();
  } catch (error) { say(error); }
});
$("stopPretend").addEventListener("click", stopPretending);
for (const button of document.querySelectorAll("[data-fault]")) {
  button.addEventListener("click", () => askPretend({
    galaxia: "fault", what: button.dataset.fault, on: button.getAttribute("aria-pressed") !== "true",
  }).then(() => say(), say));
}

function choose(next) {
  mode = next;
  $("tabReal").setAttribute("aria-selected", mode === "real");
  $("tabPretend").setAttribute("aria-selected", mode === "pretend");
  $("real").hidden = mode !== "real";
  $("pretend").hidden = mode !== "pretend";
  drawLive();
}
$("tabReal").addEventListener("click", () => choose("real"));
$("tabPretend").addEventListener("click", () => choose("pretend"));

// Trying it

const STATES = {
  new: ["The board has no settings yet.", ""],
  setup: ["The board shows its own setup page. Restart it to go on.", ""],
  wifi: ["Looking for the Wi-Fi.", ""],
  wifi_missing: ["It cannot find this Wi-Fi. The board hears only 2.4 GHz networks. Check the name.", "off"],
  wifi_password: ["The Wi-Fi refused the password.", "off"],
  cable: ["No network over the cable. Check both ends and the switch.", "off"],
  usb: ["Waiting for the FMS on the USB cable. Choose this port on the FMS's USB devices page.", ""],
  fms: ["On the network, but the FMS does not answer at this address.", "off"],
  refused_id: ["The FMS does not accept this device's id.", "off"],
  refused_token: ["The FMS knows another board with this id. Give this one a new password on its Devices page.", "off"],
  blocked: ["This device is blocked on the FMS's Devices page.", "off"],
  pending: ["The FMS sees it. Approve it on the FMS's Devices page.", ""],
  silent: ["Connected, but the FMS has gone silent. The outputs are off.", "off"],
  ready: ["Ready: it works with the FMS.", "good"],
};
const TESTS = {
  lamp: {v: 1}, relay: {v: 1}, servo: {v: 1}, strip: {p: "rainbow", ms: 3000}, matrix: {text: "12:34"},
  digits: {text: "12:34"},
};
const isLive = () => mode === "pretend" ? pretending : livePort !== "";
const ask = request => mode === "pretend" ? askPretend(request) : askReal(request, livePort);

function drawLive() {
  $("live").hidden = !isLive();
  $("faults").hidden = !pretending;
  $("startPretend").hidden = pretending;
  $("stopPretend").hidden = !pretending;
  if (!isLive()) return;
  $("state").textContent = "Starting.";
  $("state").className = "state";
  $("channels").replaceChildren(...plan.config.parts.filter(part => part.t !== "battery").map(drawChannel));
  $("liveNote").textContent = mode === "pretend"
    ? "It follows the same rules as a real board, but a real board has not been part of this test."
    : "Something that moves runs only while you hold its button. Keep hands clear. Nothing can be tested during a match.";
}

function drawChannel(part) {
  const shown = element("span", {className: "value num"});
  shown.dataset.channel = part.id;
  shown.dataset.type = part.t;
  const row = element("div", {className: "channel"}, element("span", {className: "name", textContent: part.name}), shown);
  if (TESTS[part.t]) {
    const moves = part.t === "relay" || part.t === "servo";
    const button = element("button", {type: "button", textContent: moves ? "Hold to run" : "Test"});
    const send = more => ask({galaxia: "test", ch: part.id, ...TESTS[part.t], ...more}).then(() => say(), say);
    if (moves) hold(button, () => send({}), 250, () => send({v: 0}));
    else button.addEventListener("click", () => send({}));
    row.append(button);
  } else if (mode === "pretend") {
    row.append(...hands(part));
  }
  return row;
}

// Repeats something while a button is held, and ends it however the finger leaves.
function hold(button, repeat, every, end) {
  let timer = 0;
  const stop = () => {
    if (!timer) return;
    clearInterval(timer);
    timer = 0;
    end();
  };
  const start = () => { stop(); repeat(); timer = setInterval(repeat, every); };
  button.addEventListener("pointerdown", event => { if (event.button === 0) start(); });
  button.addEventListener("keydown", event => { if ((event.key === " " || event.key === "Enter") && !event.repeat) start(); });
  for (const event of ["pointerup", "pointercancel", "pointerleave", "keyup", "blur"]) button.addEventListener(event, stop);
  document.addEventListener("visibilitychange", stop);
}

// What hands do to the inputs of a pretended board.
function hands(part) {
  const press = v => askPretend({galaxia: "press", ch: part.id, v}).then(() => say(), say);
  if (part.t === "stop") {
    const button = element("button", {type: "button", className: "stop", textContent: "Press"});
    button.addEventListener("click", () => press(look?.inputs[part.id] === 0 ? 1 : 0));
    button.dataset.stop = part.id;
    return [button];
  }
  if (part.t === "button") {
    const stay = element("button", {type: "button", textContent: "Switch"});
    stay.addEventListener("click", () => press(look?.inputs[part.id] ? 0 : 1));
    const button = element("button", {type: "button", textContent: "Hold"});
    hold(button, () => press(1), 1e9, () => press(0));
    return [stay, button];
  }
  if (part.t === "counter") {
    const button = element("button", {type: "button", textContent: "One piece"});
    button.addEventListener("click", () => press("+1"));
    return [button];
  }
  if (part.t === "tag") {
    const input = element("input", {placeholder: "tag's number or word", maxLength: 40});
    input.setAttribute("aria-label", part.name);
    input.addEventListener("change", () => press(input.value));
    return [input];
  }
  const range = {scale: [0, 1000000, 1000], distance: [0, 2000, 10]}[part.t];
  const input = element("input", {type: "range", min: range[0], max: range[1], step: range[2], value: 0});
  input.setAttribute("aria-label", part.name);
  input.addEventListener("input", () => press(Number(input.value)));
  return [input];
}

const READS = {
  stop: v => v ? "safe" : "STOP", button: v => v > 0 ? "on" : "off", counter: v => String(v ?? 0),
  scale: v => v ?? "nothing yet", tag: v => v || "nothing yet", distance: v => v == null ? "nothing yet" : v + " mm",
  lamp: v => v ? "on" : "off", relay: v => v ? "on" : "off", servo: v => v == null ? "" : Math.round(v * 100) + " %",
};

const LAMPS = {red: "#ff3b30", blue: "#3b7cff", amber: "#ffb300", green: "#33d06f"};

function showOutput(cell, part, seen) {
  if (part.t === "strip") return showLeds(cell, part, seen);
  if (part.t === "matrix" || part.t === "digits") {
    cell.replaceChildren(element("span", {className: "face", textContent: seen.text || "\u00a0"}));
    if (seen.color && !matchMedia("(prefers-contrast: more)").matches) cell.firstChild.style.color = seen.color;
    return;
  }
  if (part.t === "servo") {
    cell.textContent = seen.on ? Math.round(seen.level * 100) + " %" : "without power";
    return;
  }
  const lamp = element("span", {className: "lit" + (seen.on ? " on" : "")});
  if (LAMPS[part.id]) lamp.style.setProperty("--lamp", LAMPS[part.id]);
  cell.replaceChildren(seen.on ? "on " : "off ", lamp);
}

// The patterns as docs/devices.md defines them, on at most 40 LEDs.
function ledColor(look, i, n, t) {
  const colors = (look.c || []).map(text => [1, 3, 5].map(at => parseInt(text.slice(at, at + 2), 16) || 0));
  const a = colors[0] || [0, 0, 0], b = colors[1] || [0, 0, 0];
  const ms = look.ms || {blink: 500, pulse: 1500, chase: 1000, rainbow: 3000}[look.p];
  const phase = (t % ms) / ms;
  switch (look.p) {
    case "solid": return a;
    case "blink": return phase < 0.5 ? a : b;
    case "pulse": {
      const k = 0.5 - 0.5 * Math.cos(2 * Math.PI * phase);
      return a.map((one, j) => one * k + b[j] * (1 - k));
    }
    case "chase": return (i - Math.floor(phase * n) + n) % n < Math.max(1, Math.floor(n / 8)) ? a : b;
    case "progress": return i < Math.round((look.v || 0) * n) ? a : b;
    case "rainbow": return [0, 1 / 3, 2 / 3].map(shift => {
      const h = ((i / n + phase + shift) % 1) * 6;
      return 255 * Math.min(1, Math.max(0, Math.abs(h - 3) - 1));
    });
  }
  return [0, 0, 0];
}

function showLeds(cell, part, seen) {
  const n = Math.min(part.n, 40);
  if (cell.firstChild?.children?.length !== n) {
    cell.replaceChildren(element("span", {className: "leds"}, ...Array.from({length: n}, () => element("i"))));
  }
  const now = Date.now();
  [...cell.firstChild.children].forEach((led, i) => {
    let color = [0, 0, 0];
    if (seen.offline) {
      color = i < 2 && now % 2000 < 1000 ? [255, 110, 0] : color;
    } else if (seen.look?.seg) {
      const at = Math.floor(i * part.n / n);
      const segment = seen.look.seg.find(one => at >= one.s && at < one.s + one.n);
      if (segment) color = ledColor(segment, at - segment.s, segment.n, now);
    } else if (seen.look) {
      color = ledColor(seen.look, i, n, now);
    }
    led.style.background = color.some(one => one > 8) ? "rgb(" + color.map(Math.round).join(",") + ")" : "";
  });
}

function showState(word) {
  const [text, className] = STATES[word] || ["It says \"" + word + "\".", ""];
  $("state").textContent = text;
  $("state").className = "state " + className;
}

async function follow() {
  let wait = 300;
  try {
    if (isLive() && !document.hidden) {
      if (mode === "pretend") {
        look = await askPretend({galaxia: "look"});
        wait = 120;
        if (!look.running) {
          $("state").textContent = look.power ? "The board is starting." : "The board has no power.";
          $("state").className = "state off";
        } else if (look.hang) {
          $("state").textContent = "Its program is frozen. The chip restarts it after ten seconds.";
          $("state").className = "state off";
        } else showState(look.state);
        for (const button of document.querySelectorAll("[data-fault]")) {
          const on = {network: !look.network, power: !look.power, hang: look.hang}[button.dataset.fault];
          button.setAttribute("aria-pressed", on);
        }
      }
      const {values} = mode === "pretend" ? {values: look.inputs} : await ask({galaxia: "values"}).then(answer => {
        showState(answer.state);
        return answer;
      });
      for (const cell of document.querySelectorAll("#channels .value")) {
        const part = plan.config.parts.find(one => one.id === cell.dataset.channel);
        if (!part) continue;
        if (mode === "pretend" && look.outputs[part.id]) showOutput(cell, part, look.outputs[part.id]);
        else cell.textContent = READS[part.t] ? READS[part.t](values[part.id]) : "";
      }
      for (const button of document.querySelectorAll("[data-stop]")) {
        button.textContent = values[button.dataset.stop] === 0 ? "Twist back" : "Press";
      }
    }
  } catch (error) {
    if (isLive()) {
      $("state").textContent = sentence(error.message);
      $("state").className = "state off";
      wait = 1000;
    }
  }
  setTimeout(follow, wait);
}

for (const id of ["place", "name", "net", "ssid", "pass", "fms"]) {
  $(id).addEventListener("change", () => {
    if (id === "name") namedByHand = true;
    if (id === "place" && !namedByHand) suggestName();
    if (id === "net") netChanged();
    makePlan();
  });
}
addEventListener("hashchange", route);
setInterval(() => { if (kit && mode === "real" && !loadingPort && !document.hidden) findPorts(); }, 2000);

call("/api/kits").then(data => {
  catalog = data;
  $("version").textContent = "Firmware " + data.firmware;
  drawCatalog();
  choose("real");
  route();
  follow();
}).catch(say);

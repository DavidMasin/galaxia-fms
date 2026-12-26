// Draws the overlay from what the program sends. Everything that comes from the FMS or the robot goes in as text.
"use strict";

const byId = (id) => document.getElementById(id);
let title = null;
let match = null;
let matchAt = 0;

const make = (kind, name, text) => {
  const element = document.createElement(kind);
  element.className = name;
  if (text !== undefined) element.textContent = text;
  return element;
};

const clockText = (seconds) => {
  const whole = Math.max(0, Math.ceil(seconds));
  const hours = Math.floor(whole / 3600);
  const minutes = Math.floor(whole / 60) % 60;
  const rest = String(whole % 60).padStart(2, "0");
  return hours > 0 ? hours + ":" + String(minutes).padStart(2, "0") + ":" + rest : minutes + ":" + rest;
};

function drawStrip() {
  const alliances = byId("alliances");
  alliances.replaceChildren(...(match.alliances || []).map((alliance) => {
    const box = make("div", "alliance");
    if (alliance.color) box.style.setProperty("--color", alliance.color);
    box.append(make("div", "teams", (alliance.teams || []).join("  ") || alliance.name),
      make("div", "score", alliance.score ?? ""));
    return box;
  }));
  byId("phase").textContent = [match.match, match.state].filter(Boolean).join(" · ");
}

function drawGraph(canvas, tile) {
  const points = tile.graph || [];
  const known = points.filter((point) => point !== null);
  canvas.width = 236;
  canvas.height = 120;
  if (known.length < 2) return;
  let low = Math.min(...known), high = Math.max(...known);
  if (tile.max > tile.min) [low, high] = [tile.min, tile.max];
  if (high - low < 1e-9) [low, high] = [low - 1, high + 1];
  const context = canvas.getContext("2d");
  context.strokeStyle = "#f2b632";
  context.lineWidth = 5;
  context.lineJoin = "round";
  context.beginPath();
  let drawing = false;
  points.forEach((point, i) => {
    if (point === null) { drawing = false; return; }
    const x = canvas.width * (i + 100 - points.length) / 99;
    const y = 6 + (canvas.height - 12) * (1 - (Math.min(high, Math.max(low, point)) - low) / (high - low));
    if (drawing) context.lineTo(x, y); else context.moveTo(x, y);
    drawing = true;
  });
  context.stroke();
}

function drawTile(tile) {
  const box = make("div", "tile");
  box.append(make("div", "label", tile.label));
  if (tile.kind === "flag") {
    const value = make("div", "value text");
    value.append(make("span", "flag" + (tile.value ? " on" : "")), tile.value ? "Yes" : "No");
    box.append(value);
    return box;
  }
  if (tile.kind === "text") {
    box.append(make("div", "value text", tile.value));
    return box;
  }
  const value = make("div", "value", tile.value.toFixed(tile.decimals));
  if (tile.unit) value.append(make("span", "unit", tile.unit));
  box.append(value);
  if (tile.style === "bar" && tile.max > tile.min) {
    const bar = make("div", "bar"), fill = document.createElement("i");
    fill.style.width = 100 * Math.min(1, Math.max(0, (tile.value - tile.min) / (tile.max - tile.min))) + "%";
    bar.append(fill);
    box.append(bar);
  } else if (tile.style === "graph") {
    const canvas = document.createElement("canvas");
    box.append(canvas);
    drawGraph(canvas, tile);
  }
  return box;
}

function draw(state) {
  const covered = state.scene === "title" || state.scene === "replay";

  // The frame stays loaded under a title or a replay, so that it has its connection when it is wanted again.
  const frame = byId("fms");
  if ((frame.getAttribute("src") || "") !== (state.fms || "")) {
    if (state.fms) frame.src = state.fms; else frame.removeAttribute("src");
  }
  frame.hidden = !state.fms;
  frame.style.visibility = covered ? "hidden" : "visible";

  match = state.match || null;
  matchAt = performance.now();
  byId("strip").hidden = !match || covered;
  if (match) drawStrip();

  const robot = byId("robot"), tiles = state.robot || [];
  robot.hidden = tiles.length === 0 || covered;
  robot.replaceChildren(...tiles.map(drawTile));

  byId("replay").hidden = state.scene !== "replay";

  title = state.title || null;
  byId("title").hidden = !title;
  if (title) {
    byId("heading").textContent = title.heading;
    byId("text").textContent = title.text;
  }
  tick();
}

function tick() {
  if (title) {
    byId("countdown").textContent = title.until ? clockText((new Date(title.until) - Date.now()) / 1000) : "";
  }
  if (match) {
    const passed = match.running ? (performance.now() - matchAt) / 1000 : 0;
    byId("clock").textContent = typeof match.seconds_left === "number" ? clockText(match.seconds_left - passed) : "";
    byId("clock").hidden = typeof match.seconds_left !== "number";
  }
}

const events = new EventSource("/overlay/events");
events.onmessage = (event) => draw(JSON.parse(event.data));
// Without the program nothing is known to be true any more, so nothing is shown.
events.onerror = () => draw({ scene: "" });
setInterval(tick, 200);

// The page of the pretend field: it asks for the state a few times a second and redraws only what changed, so that a
// button is not replaced under the finger.
"use strict";

const KINDS = {switch: "On or off", counter: "Counts by itself", number: "Measures a number", text: "Reads a text"};
const el = (id) => document.getElementById(id);
let state = null;

function make(tag, options = {}, ...children) {
  const node = document.createElement(tag);
  for (const [key, value] of Object.entries(options)) {
    if (key in node) node[key] = value; else node.setAttribute(key, value);
  }
  node.append(...children);
  return node;
}

function button(text, press, options = {}) {
  return make("button", {type: "button", textContent: text, onclick: press, ...options});
}

async function act(order) {
  try {
    const response = await fetch("/api/do", {
      method: "POST", headers: {"Content-Type": "application/json"}, body: JSON.stringify(order),
    });
    const answer = await response.json();
    el("problem").textContent = answer.error || "";
    if (response.ok) show(answer);
    return response.ok;
  } catch {
    lost();
    return false;
  }
}

function lost() {
  el("link").textContent = "The pretend field program has stopped";
  el("link").className = "tag warn";
}

// Keeps one card for each name in a box.
function cards(box, items, key, build) {
  const old = new Map([...box.children].map((node) => [node.dataset.key, node]));
  items.forEach((item, i) => {
    let node = old.get(key(item));
    if (!node) {
      node = build(item);
      node.dataset.key = key(item);
    }
    old.delete(key(item));
    if (box.children[i] !== node) box.insertBefore(node, box.children[i] || null);
    node.update(item);
  });
  for (const node of old.values()) node.remove();
}

function sensorCard(first) {
  const name = first.name, device = name.split("/")[0];
  const value = make("span", {className: "value num"}), count = make("span", {className: "muted small num push"});
  const pass = button("", () => act({do: "pass", name}), {className: "main"});
  const hold = button("", () => act({do: "set", name, on: !node.item.on}));
  const number = make("input", {type: "number", step: "any", ariaLabel: `Value of ${name}`});
  const text = make("input", {type: "text", ariaLabel: `Text of ${name}`});
  const say = make("form", {onsubmit: (event) => {
    event.preventDefault();
    act({do: "set", name, number: Number(number.value), text: text.value});
  }}, number, text, make("button", {textContent: "Set"}));
  const kind = make("select", {ariaLabel: `Kind of ${name}`});
  for (const [id, words] of Object.entries(KINDS)) kind.add(new Option(words, id));
  const mark = make("input", {type: "text", placeholder: "shot"});
  const seconds = make("input", {type: "number", min: 0, max: 60, step: "any", value: 0.8});
  const percent = make("input", {type: "number", min: 0, max: 100, step: "any", value: 100});
  const after = make("label", {}, "By itself after the mark", mark);
  const later = make("label", {}, "Seconds later", seconds), often = make("label", {}, "Percent of the times", percent);
  const plug = button("", () => act({do: "away", name: device, on: !node.item.away}), {className: "quiet"});
  const change = make("form", {onsubmit: async (event) => {
    event.preventDefault();
    const passes = ["switch", "counter"].includes(kind.value);
    const wanted = passes && mark.value.trim() ?
      {mark: mark.value.trim(), seconds: Number(seconds.value), percent: Number(percent.value)} : null;
    if (await act({do: "change", name, kind: kind.value, after: wanted})) more.open = false;
  }}, make("label", {}, "Kind", kind), after, later, often, make("button", {textContent: "Save"}),
  button("Remove", () => act({do: "remove", name}), {className: "quiet"}), plug);
  const more = make("details", {}, make("summary", {className: "small muted", textContent: "Change"}), change);
  more.style.width = "100%";
  const itself = make("span", {className: "small muted"});
  const node = make("section", {className: "card"},
    make("div", {className: "row"}, make("span", {className: "name", textContent: name}), count),
    make("div", {className: "row"}, value, itself),
    make("div", {className: "row"}, pass, hold, say), more);
  kind.onchange = () => {
    for (const field of [after, later, often]) field.hidden = !["switch", "counter"].includes(kind.value);
  };
  node.update = (item) => {
    node.item = item;
    const isSwitch = item.kind === "switch";
    node.classList.toggle("isOn", isSwitch && item.on && !item.away);
    value.textContent = item.away ? "Not connected" : isSwitch ? (item.on ? "On" : "Off") :
      item.kind === "text" ? item.text || "(no text)" : String(item.number);
    count.textContent = (isSwitch ? `came on ${times(item.count)}` : "") + (item.used ? "" : " not used by the code");
    pass.hidden = !isSwitch && item.kind !== "counter";
    pass.textContent = isSwitch ? "On for a moment" : "Count one";
    hold.hidden = !isSwitch;
    hold.textContent = item.on ? "Switch off" : "Keep on";
    say.hidden = item.kind !== "number" && item.kind !== "text";
    number.hidden = item.kind !== "number";
    text.hidden = item.kind !== "text";
    for (const one of [pass, hold, ...say.elements]) one.disabled = item.away;
    plug.textContent = item.away ? `Connect ${device}` : `Disconnect ${device}`;
    itself.textContent = item.after ?
      `By itself ${item.after.seconds} s after ${item.after.mark}, ${item.after.percent}% of the times` : "";
    if (!more.open) {
      kind.value = item.kind;
      mark.value = item.after ? item.after.mark : "";
      seconds.value = item.after ? item.after.seconds : 0.8;
      percent.value = item.after ? item.after.percent : 100;
      kind.onchange();
    }
  };
  return node;
}

function lampCard() {
  const name = make("span", {className: "name"}), value = make("span", {className: "value"});
  const swatch = make("div", {className: "swatch"}), note = make("span", {className: "small muted"});
  const node = make("section", {className: "card"}, name, value, swatch, note);
  node.update = (item) => {
    name.textContent = item.name;
    value.textContent = item.sound ? `Played ${item.text}` : item.text;
    note.textContent = item.sound ? `${ago(item.ago)}` : "";
    const lights = item.command, colours = lights && lights.c || [];
    swatch.hidden = !lights;
    if (lights) {
      const [a, b] = [colours[0] || "transparent", colours[1] || "transparent"];
      swatch.style.background = {
        off: "transparent", solid: a, rainbow: "linear-gradient(90deg, red, orange, yellow, green, blue, purple)",
        progress: `linear-gradient(90deg, ${a} ${(lights.v || 0) * 100}%, ${b} 0)`,
      }[lights.p] || `repeating-linear-gradient(90deg, ${a} 0 24px, ${b} 24px 48px)`;
    } else if (!item.sound && /[a-z]/i.test(item.text) && !["On", "Off", "Given back to the field"].includes(item.text)) {
      note.textContent = "A display shows this text. A light strip does not know these words.";
    }
  };
  return node;
}

function watchCard(first) {
  const value = make("span", {className: "value num"}), words = make("span", {className: "small muted"});
  const node = make("section", {className: "card"},
    make("div", {className: "row"}, make("span", {className: "name", textContent: first.id}),
      button("Remove", () => act({do: "removeStopwatch", name: first.id}), {className: "quiet push"})), value, words);
  node.update = (item) => {
    value.textContent = item.running ? `${item.running.toFixed(1)} s, running` :
      item.last === null ? "No run yet" : `${item.last.toFixed(3)} s`;
    words.textContent = `${moment(item.start)} to ${moment(item.stop)}, ${item.count === 1 ? "1 run" : item.count + " runs"}`;
  };
  return node;
}

function markTag() {
  const node = make("span", {className: "tag num"});
  node.update = (item) => {
    node.textContent = `${item.name}: ${times(item.count)}` + (item.on ? ", on now" : item.count ? `, ${ago(item.ago)}` : "");
  };
  return node;
}

const times = (count) => count === 1 ? "once" : `${count} times`;
const ago = (seconds) => seconds < 2 ? "just now" : seconds < 120 ? `${Math.round(seconds)} s ago` :
  `${Math.round(seconds / 60)} min ago`;
const moment = (name) => name.startsWith("mark/") ? `the mark ${name.slice(5)}` : `${name} comes on`;

function moments(select) {
  const names = [...state.sensors.filter((sensor) => ["switch", "counter"].includes(sensor.kind)).map((one) => one.name),
    ...state.marks.map((mark) => "mark/" + mark.name)];
  if (select.dataset.names === names.join(" ")) return;
  const chosen = select.value;
  select.replaceChildren(...names.map((name) => new Option(moment(name), name)));
  if (names.includes(chosen)) select.value = chosen;
  select.dataset.names = names.join(" ");
}

function show(next) {
  state = next;
  const link = el("link");
  link.textContent = state.silent ? "No field" : state.connected ? "Connected to the robot code" : "Waiting for the robot code";
  link.className = "tag " + (state.connected && !state.silent ? "good" : "warn");
  el("help").hidden = state.connected || state.silent;
  el("help").textContent = "Start the robot simulation on this computer (WPILib: Simulate Robot Code). This page connects by itself.";
  el("silent").textContent = state.silent ? "Bring the field back" : "Try without a field";
  el("stop").textContent = state.stopped ? "Release the field stop" : "Press the field stop";
  el("noSensors").hidden = state.sensors.length > 0;
  el("noLamps").hidden = state.lamps.length > 0;
  el("noMarks").hidden = state.marks.length > 0;
  cards(el("sensors"), state.sensors, (one) => one.name, sensorCard);
  cards(el("lamps"), state.lamps, (one) => one.name, lampCard);
  cards(el("marks"), state.marks, (one) => one.name, markTag);
  cards(el("stopwatches"), state.stopwatches, (one) => one.id, watchCard);
  el("unknown").hidden = state.unknown.length === 0;
  el("unknown").textContent = "The code reads names that no sensor of the field can have: " + state.unknown.join(", ") +
    ". A name is the device and the channel, in small letters, such as goal/beam.";
  moments(el("watchStart"));
  moments(el("watchStop"));
  const code = Object.entries(state.code).map(([fact, value]) => `${fact}: ${value}`);
  el("code").textContent = code.join(" · ") || "The code does not say. galaxia-build.gradle of the library adds it.";
  el("file").textContent = state.file;
}

el("silent").onclick = () => act({do: "silent", on: !state.silent});
el("stop").onclick = () => act({do: "stop", on: !state.stopped});
for (const [id, words] of Object.entries(KINDS)) el("sensorKind").add(new Option(words, id));
el("addSensor").onsubmit = async (event) => {
  event.preventDefault();
  if (await act({do: "add", name: el("sensorName").value, kind: el("sensorKind").value})) event.target.reset();
};
el("addStopwatch").onsubmit = async (event) => {
  event.preventDefault();
  const order = {do: "addStopwatch", name: el("watchName").value, start: el("watchStart").value, stop: el("watchStop").value};
  if (await act(order)) el("watchName").value = "";
};

async function watch() {
  try {
    show(await (await fetch("/api/state")).json());
  } catch {
    lost();
  }
  setTimeout(watch, 200);
}
watch();

// The strip under the grid: what the robot did, its battery and the values somebody chose, and marks to jump to, on the
// films' own clock. A recording can hold several recordings of the robot; they stand one after the other.

import { make } from "/static/common.js";

const MODES = { auto: "Autonomous", teleop: "Driving", test: "Test", disabled: "Disabled" };
const FILLS = { auto: "#5b4a1c", teleop: "#1c4a34", test: "#3d3560" };
const MOST_ROWS = 8;
const KEY = "replay.values";  // The page with the graphs keeps its choice there too, so it is one choice.

// The robot's own log file has "NT:" before the names that the robot told over the network. It is the same value.
const plain = name => name.replace(/^NT:/, "");
const isBattery = name => plain(name) === "/sys/battery" || /(^|\/)battery(voltage)?$/i.test(name);

function draw(tag, attributes = {}, text = "") {
  const element = document.createElementNS("http://www.w3.org/2000/svg", tag);
  for (const [key, value] of Object.entries(attributes)) element.setAttribute(key, value);
  element.textContent = text;
  return element;
}

export function minutes(at, digits = 0) {
  const all = Math.floor(Math.abs(at) * 10 ** digits + 1e-6), whole = Math.floor(all / 10 ** digits);
  return `${at < 0 ? "-" : ""}${Math.floor(whole / 60)}:${String(whole % 60).padStart(2, "0")}${digits ? "." + all % 10 ** digits : ""}`;
}

function valueText(value) {
  if (typeof value === "boolean") return value ? "On" : "Off";
  if (typeof value !== "number") return "–";
  const size = Math.abs(value);
  return Number.isInteger(value) && size < 1e6 ? String(value) : value.toFixed(size >= 100 ? 1 : 2);
}

// The place of the last of some times that is not after a moment; -1 before the first.
function placeAt(times, time) {
  let low = -1, high = times.length - 1;
  while (low < high) {
    const middle = (low + high + 1) >> 1;
    if (times[middle] <= time) low = middle; else high = middle - 1;
  }
  return low;
}

// The match logs of the FMS in the shape of what the robot told: a battery for each team.
export function fromMatchLogs(logs) {
  return (logs?.robots || []).filter(({ samples }) => samples.connected.some(Boolean)).map(({ team, starts_at, samples }) => {
    const name = `/${team}/battery`, times = [], values = [];
    samples.time.forEach((time, i) => {
      if (samples.battery[i] != null) { times.push(time); values.push(samples.battery[i]); }
    });
    return { id: "", starts_at, about: { seconds: samples.time.at(-1) || 0 }, names: [{ name, kind: "number" }], series: [{ name, kind: "number", times, values }] };
  });
}

export class Strip {
  // onseek(at) hears where somebody clicked or let go, ondrag(at) where they are on the way; onmoment(at) that a mark was chosen.
  constructor(place, { onseek, ondrag, onmoment }) {
    this.onseek = onseek;
    this.onmoment = onmoment;
    this.cursor = make("div", { id: "cursor" });
    this.plot = make("div", { id: "plot", role: "slider", ariaLabel: "Time in the recording", tabIndex: 0 }, this.cursor);
    this.rows = make("div", { id: "rows" });
    place.append(this.rows);
    this.plot.onpointerdown = event => {
      if (event.button || event.target.matches("button")) return;
      event.preventDefault(); // The keyboard stays where it is.
      this.plot.setPointerCapture(event.pointerId);
      this.onseek(this.timeAt(event));
    };
    this.plot.onpointermove = event => { if (this.plot.hasPointerCapture(event.pointerId)) ondrag(this.timeAt(event)); };
    this.plot.onpointerup = event => { if (this.plot.hasPointerCapture(event.pointerId)) this.onseek(this.timeAt(event)); };
    this.moments = [];
    this.show({ seconds: 1, parts: [] });
  }

  timeAt(event) {
    const { left, width } = this.plot.getBoundingClientRect();
    return this.from + Math.min(Math.max((event.clientX - left) / width, 0), 1) * (this.seconds - this.from);
  }

  // From when to when the clock goes; parts are the robot's recordings, as in robot.json. ends: the clock's time at the end, for what is not a recording.
  show({ from = 0, seconds, marks = [], run = null, parts = [], shift = 0, ends = null }) {
    Object.assign(this, { from, seconds: Math.max(seconds, 0.1), marks, run, parts, ends });
    this.shift(shift);
  }

  // Moves what the robot told against the films.
  shift(by) {
    this.by = by;
    this.moments = this.findMoments();
    this.render();
  }

  startOf(part) { return part.starts_at + this.by; }

  findMoments() {
    const found = this.marks.map(({ at, kind, text }) => ({ at, text, kind: kind === "phase" || kind === "end" ? "phase" : kind === "foul" ? "error" : "marked" }));
    for (const [i, at] of (this.run?.marks || []).entries()) found.push({ at: this.run.starts_at + at, kind: "marked", text: `Mark ${i + 1} of the run` });
    for (const part of this.parts) {
      const starts = this.startOf(part), { modes, marks, alerts, limits } = part.about;
      for (const { at, mode } of modes || []) if (mode !== "disabled") found.push({ at: starts + at, kind: "phase", text: MODES[mode] || mode });
      for (const { at, text, by } of marks || []) found.push({ at: starts + at, kind: "marked", text: (text || "Marked") + (by ? `, ${by}` : "") });
      for (const { at, text, level } of alerts || []) found.push({ at: starts + at, kind: level === "error" ? "error" : "marked", text });
      for (const { at, name } of limits || []) found.push({ at: starts + at, kind: "error", text: `Limit: ${name}` });
    }
    return found.filter(({ at }) => at >= this.from - 1 && at <= this.seconds + 1).map(moment => ({ ...moment, at: Math.min(Math.max(moment.at, this.from), this.seconds) }))
      .sort((a, b) => a.at - b.at);
  }

  // Every value there is, whether it is here already or has to be asked for: name -> kind.
  names() {
    const all = new Map();
    for (const { names, series } of this.parts) for (const { name, kind } of [...names || [], ...series || []]) if (!all.has(name)) all.set(name, kind);
    return all;
  }

  chosen() {
    const all = this.names(), has = new Set(this.parts.flatMap(({ series }) => series.map(({ name }) => name)));
    let wanted = null;
    try { wanted = JSON.parse(localStorage.getItem(KEY)); } catch { }
    if (Array.isArray(wanted)) {
      const there = wanted.map(one => [...has].find(name => plain(name) === plain(one))).filter(Boolean);
      if (there.length || !wanted.length) return there.slice(0, MOST_ROWS);
    }
    const there = [...all.keys()].filter(name => has.has(name));
    return [...there.filter(isBattery).slice(0, 3), ...there.filter(name => !isBattery(name) && !plain(name).startsWith("/Field/")).slice(0, 3)];
  }

  choose(names) {
    try { localStorage.setItem(KEY, JSON.stringify(names)); } catch { }
    this.render();
  }

  add(name) { this.choose([...this.chosen().filter(one => one !== name), name].slice(-MOST_ROWS)); }

  // One value in every part, in the films' time: [{ times, values, starts, until }].
  value(name) {
    return this.parts.flatMap(part => {
      const one = part.series.find(series => series.name === name), starts = this.startOf(part);
      return one?.times.length ? [{ times: one.times, values: one.values, starts, until: starts + (part.about.seconds || one.times.at(-1)) }] : [];
    });
  }

  valueAt(parts, at) {
    for (const { times, values, starts, until } of parts) {
      if (at < starts || at > until + 0.5) continue;
      const i = placeAt(times, at - starts);
      if (i >= 0) return values[i];
    }
    return null;
  }

  modeAt(at) {
    for (const part of this.parts) {
      const starts = this.startOf(part);
      if (at < starts || at > starts + part.about.seconds) continue;
      const now = (part.about.modes || []).findLast(mode => starts + mode.at <= at);
      if (now) return MODES[now.mode] || now.mode;
    }
    const phases = this.marks.filter(({ kind }) => kind === "phase" || kind === "end"), now = phases.findLast(mark => mark.at <= at);
    return now && now.kind !== "end" ? now.text : "–";
  }

  x(at) { return (at - this.from) / (this.seconds - this.from) * 100; }

  row(name, height, remove) {
    const now = make("b"), drawing = draw("svg", { height, "aria-hidden": "true" });
    // Read from its end where it is too long: the start is the same for many. The mark keeps the slash in its place.
    const label = make("div", { title: name }, make("span", {}, "\u200e" + plain(name).replace(/^\//, "")), now);
    if (remove) label.append(make("button", { title: "Take this row away", ariaLabel: `Take ${name} away`, onclick: remove }, "×"));
    return { element: make("div", { className: "row" }, label, drawing), drawing, now };
  }

  band(drawing, from, until, attributes, text) {
    const box = draw("svg", { x: `${this.x(from)}%`, width: `${Math.max(this.x(until) - this.x(from), 0.15)}%`, height: attributes.height + attributes.y });
    box.append(draw("rect", { width: "100%", rx: 3, ...attributes }));
    if (text) box.append(draw("text", { x: 7, y: attributes.y + 15, class: "in" }, text));
    drawing.append(box);
  }

  render() {
    const rows = [], names = this.chosen();
    this.cells = [];
    const has = this.parts.some(({ about }) => about.modes?.length), phases = this.marks.filter(({ kind }) => kind === "phase" || kind === "end");
    const mode = this.row(has ? "Mode" : phases.length ? "Phase" : "Marks", 32);
    if (has || phases.length) this.cells.push(at => { mode.now.textContent = this.modeAt(at); });
    if (has) {
      for (const part of this.parts) {
        const starts = this.startOf(part);
        (part.about.modes || []).forEach(({ mode: kind, at }, i, all) => {
          if (kind !== "disabled") this.band(mode.drawing, starts + at, starts + (all[i + 1]?.at ?? part.about.seconds), { y: 5, height: 22, fill: FILLS[kind] || "#29363d" }, MODES[kind] || kind);
        });
      }
    } else {
      phases.forEach(({ at, kind, text }, i) => {
        if (kind !== "end") this.band(mode.drawing, at, phases[i + 1]?.at ?? this.seconds, { y: 5, height: 22, fill: "#29363d" }, text);
      });
    }
    if (has || phases.length || this.moments.length) rows.push(mode.element);
    for (const name of names) {
      const parts = this.value(name), kind = this.names().get(name), flag = kind === "flag", height = flag ? 24 : 40;
      const row = this.row(name, height, () => this.choose(this.chosen().filter(one => one !== name)));
      if (flag) this.drawFlag(row.drawing, parts); else this.drawLine(row.drawing, parts, height, isBattery(name));
      this.cells.push(at => { row.now.textContent = valueText(this.valueAt(parts, at)) + (isBattery(name) && this.valueAt(parts, at) != null ? " V" : ""); });
      rows.push(row.element);
    }
    const axis = this.row(this.ends ? "Clock" : "Time", 18);
    axis.element.classList.add("axis");
    const step = [1, 2, 5, 10, 15, 30, 60, 120, 300, 600, 1800].find(step => this.seconds / step <= 12) || 3600;
    for (let at = 0; at < this.seconds * 0.98; at += step) {
      const text = this.ends ? new Date(this.ends - (this.seconds - at) * 1000).toLocaleTimeString("en-GB") : minutes(at);
      axis.drawing.append(draw("text", { x: `${this.x(at)}%`, y: 13, "text-anchor": this.x(at) ? "middle" : "start" }, text));
    }
    rows.push(axis.element);
    const marks = this.moments.map(({ at, kind, text }) => {
      const button = make("button", { className: kind, title: `${minutes(at, 1)} ${text}`, ariaLabel: `${minutes(at)} ${text}`, tabIndex: -1, onclick: () => this.onmoment(at) });
      button.style.left = `${this.x(at)}%`;
      return button;
    });
    this.plot.replaceChildren(this.cursor, ...marks);
    this.rows.replaceChildren(...rows, this.plot);
    this.plot.style.height = this.rows.scrollHeight + "px"; // All rows, also those below.
    this.now(this.at || 0);
  }

  drawFlag(drawing, parts) {
    for (const { times, values, starts, until } of parts) {
      this.band(drawing, starts + times[0], until, { y: 11, height: 3, fill: "#29363d" });
      values.forEach((value, i) => {
        if (value === true) this.band(drawing, starts + times[i], starts + (times[i + 1] ?? until - starts), { y: 7, height: 11, fill: "var(--mark)" });
      });
    }
  }

  drawLine(drawing, parts, height, battery) {
    let low = Infinity, high = -Infinity;
    for (const { values } of parts) for (const value of values) if (typeof value === "number") { low = Math.min(low, value); high = Math.max(high, value); }
    if (low > high) return;
    if (battery) { low = Math.min(low, 7); high = Math.max(high, 13); }
    if (low === high) { low -= 1; high += 1; }
    const y = value => 5 + (height - 10) * (1 - (value - low) / (high - low));
    // A value holds until the next one, so the line goes in steps.
    let d = "";
    for (const { times, values, starts, until } of parts) {
      let open = false;
      times.forEach((time, i) => {
        if (typeof values[i] !== "number") { open = false; return; }
        const from = this.x(starts + time).toFixed(3), next = this.x(Math.min(starts + (times[i + 1] ?? until - starts), until)).toFixed(3);
        d += `${open ? "L" : "M"}${from} ${y(values[i]).toFixed(1)}L${next} ${y(values[i]).toFixed(1)}`;
        open = true;
      });
    }
    const inside = draw("svg", { width: "100%", height, viewBox: `0 0 100 ${height}`, preserveAspectRatio: "none" });
    inside.append(draw("path", { d, class: "line", "vector-effect": "non-scaling-stroke" }));
    drawing.append(inside, draw("text", { x: 3, y: 12 }, valueText(high)), draw("text", { x: 3, y: height - 3 }, valueText(low)));
  }

  now(at) {
    this.at = at;
    this.cursor.style.left = `${Math.min(Math.max(this.x(at), 0), 100)}%`;
    for (const write of this.cells) write(at);
    this.plot.ariaValueMin = this.from;
    this.plot.ariaValueMax = this.seconds;
    this.plot.ariaValueNow = at;
    this.plot.ariaValueText = minutes(at, 1);
  }
}

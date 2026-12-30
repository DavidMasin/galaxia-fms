"use strict";
// Galaxia Driver Station: the driver station computer's page.
const $ = (selector) => document.querySelector(selector);
const el = (tag, attributes = {}, ...children) => {
  const node = document.createElement(tag);
  for (const [key, value] of Object.entries(attributes)) {
    if (value === undefined || value === null || value === false) continue;
    if (key === "class") node.className = value;
    else if (key === "style") node.style.cssText = value;
    else if (key.startsWith("on")) node.addEventListener(key.slice(2), value);
    else node.setAttribute(key, value === true ? "" : value);
  }
  for (const child of children.flat()) {
    if (child === null || child === undefined || child === false) continue;
    node.append(child instanceof Node ? child : document.createTextNode(String(child)));
  }
  return node;
};

async function api(path, body) {
  const init = body === undefined ? {} : { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) };
  const response = await fetch(path, init);
  const data = await response.json().catch(() => ({}));
  if (!response.ok) throw new Error(data.error || response.statusText);
  return data;
}

function toast(message, error = false) {
  const node = $("#toast");
  node.textContent = message;
  node.className = "toast" + (error ? " error" : "");
  clearTimeout(toast.timer);
  toast.timer = setTimeout(() => node.classList.add("hidden"), 4000);
}

let state = null;

async function refresh() {
  try {
    state = await api("/api/state");
    render();
  } catch (error) {
    $("#live").className = "live bad";
    $("#live-text").textContent = "App not answering";
  }
}

function render() {
  renderReady();
  renderField();
  renderStations();
  renderReach();
  renderLayouts();
  renderMonitors();
  renderPrograms();
  renderDashboards();
  $("#opt-start").checked = state.settings.arrangeOnStart;
  $("#opt-keep").checked = state.settings.keepArranged;
  $("#opt-editor").checked = !state.settings.leaveEditor;
  $("#opt-stops").checked = !state.settings.hideStops;
  const message = $("#message");
  const text = state.message || (state.supported ? "" : "This computer is not Windows: screens are pretend and windows are not moved.");
  message.className = "notice " + (state.message ? "error" : "info") + (text ? "" : " hidden");
  message.textContent = text;
}

function holdButton(label, action) {
  const fill = el("div", { class: "fill" });
  const button = el("button", { class: "hold" }, fill, el("span", {}, label));
  let start = 0, frame = 0;
  const reset = () => { cancelAnimationFrame(frame); start = 0; fill.style.width = "0"; };
  const tick = (time) => {
    // A new render took the button off the page mid-hold: the hold ends with it, as a release would.
    if (!button.isConnected) { reset(); return; }
    if (!start) start = time;
    const fraction = Math.min(1, (time - start) / 900);
    fill.style.width = fraction * 100 + "%";
    if (fraction >= 1) { reset(); action(); return; }
    frame = requestAnimationFrame(tick);
  };
  button.addEventListener("pointerdown", (event) => {
    if (button.disabled) return;
    button.setPointerCapture(event.pointerId);
    frame = requestAnimationFrame(tick);
  });
  for (const type of ["pointerup", "pointercancel", "pointerleave"]) button.addEventListener(type, reset);
  return button;
}

function renderField() {
  const field = state.field;
  const live = $("#live");
  if (!field.found) {
    live.className = "live bad";
    $("#live-text").textContent = "Field not found";
    $("#field-mode").textContent = "No field";
    $("#field-mode").className = "field-mode none";
    $("#field-desc").textContent = field.error || "Start Galaxia Field on the FMS computer.";
    $("#field-pills").replaceChildren();
    $("#field-buttons").replaceChildren();
    $("#field-progress").classList.add("hidden");
    $("#let-in").classList.add("hidden");
    $("#practice").classList.add("hidden");
    $("#programming").classList.add("hidden");
    return;
  }
  const fieldState = field.state;
  live.className = "live ok";
  $("#live-text").textContent = `${fieldState.fieldName} · ${field.address}`;
  const mode = (fieldState.modes || []).find((m) => m.id === fieldState.mode);
  $("#field-mode").textContent = mode ? mode.title : "Unknown mode";
  $("#field-mode").className = "field-mode" + (mode ? "" : " none");
  $("#field-desc").textContent = mode ? mode.description : "The field app cannot tell which mode the radio is in.";
  const pill = (text, level) => el("span", { class: "pill " + level }, text);
  renderLetIn();
  $("#field-pills").replaceChildren(
    pill("Radio: " + (fieldState.radio.reachable ? fieldState.radio.firmware : "not answering"), fieldState.radio.reachable ? "ok" : "bad"),
    // Galaxia off is only a problem in a mode that runs it; in normal mode it is how it should be.
    pill("FMS: " + (fieldState.fms.running ? "running" : mode && !mode.usesFms ? "off (not used in this mode)" : "off"),
      fieldState.fms.running || (mode && !mode.usesFms) ? "ok" : "warn"),
    ...(fieldState.simulated ? [pill("Simulated field", "warn")] : []));

  // Galaxia's practice page, which starts a run and keeps each one with its driver.
  $("#practice").classList.toggle("hidden", !fieldState.fms.running);
  $("#programming").classList.toggle("hidden", !fieldState.fms.running || state.settings.fieldUse !== "programming");

  const change = fieldState.change;
  const progress = $("#field-progress");
  const running = change && change.state === "running";
  if (change) {
    progress.classList.remove("hidden");
    const target = (fieldState.modes || []).find((m) => m.id === change.target);
    const steps = change.steps || [];
    const finished = steps.filter((step) => ["done", "skipped"].includes(step.state)).length;
    const current = steps.find((step) => ["running", "waiting", "failed"].includes(step.state));
    $("#progress-title").textContent = {
      running: "Switching to " + (target ? target.title : change.target),
      done: (target ? target.title : change.target) + " is ready",
      failed: "The switch stopped", cancelled: "Cancelled",
    }[change.state];
    let fraction = finished / Math.max(1, steps.length);
    if (current && current.progress > 0) fraction += current.progress / steps.length;
    $("#progress-bar").style.width = (change.state === "done" ? 100 : fraction * 100) + "%";
    $("#progress-step").textContent = current ? `${current.title}: ${current.error || current.detail}` : "";
  } else {
    progress.classList.add("hidden");
  }
  const buttons = (fieldState.modes || []).filter((m) => m.id !== fieldState.mode).map((m) => {
    const button = holdButton("Hold to switch to " + m.title, async () => {
      try { await api("/api/field/mode", { mode: m.id }); toast("Switching to " + m.title); refresh(); }
      catch (error) { toast(error.message, true); }
    });
    button.disabled = running || !!m.blocker;
    if (m.blocker) button.title = m.blocker;
    return button;
  });
  if (change && !running) {
    buttons.push(el("button", { class: "btn ghost", onclick: () => api("/api/field/dismiss", {}).then(refresh).catch((error) => toast(error.message, true)) }, "Clear"));
  }
  if (running) buttons.push(el("button", { class: "btn ghost", onclick: () => api("/api/field/cancel", {}).catch((error) => toast(error.message, true)) }, "Cancel"));
  const key = JSON.stringify([fieldState.modes, fieldState.mode, running, !!change]);
  if ($("#field-buttons").dataset.key !== key) {
    $("#field-buttons").dataset.key = key;
    $("#field-buttons").replaceChildren(...buttons);
  }
}

// renderLetIn says what to do so that the field knows this computer: once, on the field computer.
function renderLetIn() {
  const key = state.key || {};
  const box = $("#let-in");
  const shown = JSON.stringify(key);
  // While Galaxia Join asks too, one yes at the field covers both, and its card has the code.
  const both = key.state === "asking" && state.reach && state.reach.join && state.reach.code === key.code;
  box.classList.toggle("hidden", both || !key.problem && key.state !== "asking" && key.state !== "in");
  if (box.dataset.key === shown) return;
  box.dataset.key = shown;
  if (key.problem) {
    box.replaceChildren(el("p", {}, "This computer has no key of its own, so the field goes by its address, a sign-in or the field key: " + key.problem));
  } else if (key.state === "in") {
    box.replaceChildren(el("span", { class: "pill ok" }, "Let in"), " The field knows this computer.");
  } else {
    box.replaceChildren(
      el("p", {}, key.again ? "The field took this computer off its list. To switch the field from here, let it in again."
        : key.byAddress ? "The field knows this computer by its address only. Let it in once, and it goes by a key that cannot be copied over the network."
          : "To switch the field from here, let this computer in once."),
      el("p", {}, "On the field computer: Galaxia Field, Access, ", el("b", {}, "Let it in"), ", if the code there is ",
        el("b", { class: "code" }, key.code), "."),
      el("p", { class: "muted" }, "Stops do not need this."));
  }
}

function fieldMode() {
  const fieldState = state.field && state.field.found && state.field.state;
  return fieldState && (fieldState.modes || []).find((m) => m.id === fieldState.mode);
}

// dsInControl says whether the field is in a mode where each driver station enables its own robot.
function dsInControl() {
  const mode = fieldMode();
  return !!(mode && mode.driverStationsInControl);
}

function renderStations() {
  const stations = ["R1", "R2", "R3", "B1", "B2", "B3"];
  // On a first start no station is chosen yet, so none is shown as this computer's.
  const unchosen = state.settings.stationUnchosen;
  const key = state.settings.station;
  if ($("#stations").dataset.key !== key + unchosen) {
    $("#stations").dataset.key = key + unchosen;
    $("#stations").replaceChildren(...stations.map((station) => el("button", {
      class: `station-btn ${station[0] === "R" ? "red" : "blue"}` + (station === key && !unchosen ? " active" : ""),
      onclick: () => saveSettings({ station, stationUnchosen: false }),
    }, station)));
  }
  // Where this computer's cable goes, from the field app's switch ports.
  const fieldState = state.field && state.field.found && state.field.state;
  const role = (key[0] === "R" ? "red" : "blue") + key.slice(1);
  const port = fieldState && fieldState.stationPorts && fieldState.stationPorts[role];
  $("#station-port").textContent = unchosen ? `No station is chosen yet. Until then the stops act for ${key}.` : port
    ? `Plug this computer's network cable into switch port ${port}, the ${key} driver station port.` : "";
  const panel = state.panel;
  const route = $("#route");
  route.className = "route " + panel.route;
  route.replaceChildren(el("span", { class: "dot" }), {
    fms: `Stops go through Galaxia FMS to ${state.settings.station}`,
    "driver-station": (dsInControl() ? "The driver stations are in control"
      : panel.connected && panel.approved && !panel.bound ? `Not bound to ${state.settings.station} in Galaxia yet`
        : fieldMode() && !fieldMode().usesFms ? "Galaxia cannot stop a robot in normal mode" : "No FMS") +
      ": E-stop presses the Driver Station's space bar, which stops only the robot this computer drives",
    none: "Stops are not linked",
  }[panel.route] + (panel.error && panel.route !== "fms" ? ` (${panel.error})` : ""));
  // The same rule as on the stop panel (panel.js).
  const off = {
    estop: panel.route === "none" ? "No stop is linked" : "",
    astop: panel.route === "fms" ? "" : fieldMode() && !fieldMode().usesFms ? "Not in normal mode" : dsInControl() ? "Not while the driver stations are in control"
      : panel.fmsUrl ? "Waiting for the link to Galaxia" : "Needs FMS mode",
  };
  for (const [kind, reason] of Object.entries(off)) {
    $("#test-" + kind).classList.toggle("off", reason !== "");
    $("#test-" + kind + " small").textContent = reason;
  }
}

const layouts = [["", "What the field is used for"], ["programming", "Programming"], ["practice", "Driver practice"], ["match", "Match"]];
const uses = { programming: "programming", practice: "driver practice", event: "a tournament" };

function renderLayouts() {
  const { layout, fieldUse,  leaveEditor } = state.settings;
  const key = JSON.stringify([layout, fieldUse, state.kind, state.arranged && state.arranged.kind, state.programs.dashboard.name, leaveEditor]);
  const box = $("#layouts");
  if (box.dataset.key === key) return;
  box.dataset.key = key;
  if (box.children.length === 1) {
    box.append(...layouts.map(([id, name]) => el("label", {},
      el("input", { type: "radio", name: "layout", value: id, onchange: () => saveSettings({ layout: id }) }), name)));
  }
  for (const input of box.querySelectorAll("input")) input.checked = input.value === (layout || "");
  for (const node of document.querySelectorAll(".for-programming")) node.classList.toggle("hidden", state.kind !== "programming");
  const dashboard = state.programs.dashboard.name;
  const text = {
    programming: leaveEditor ? `A slim strip on top shows the robot, its battery and code, and the field's sensors. ${dashboard} is below it.`
      : `A slim strip on top shows the robot, its battery and code, and the field's sensors. Your code editor goes beside ${dashboard}, or on your other screen.`,
    practice: "As for a match, with a slim strip on top that has the practice clock and the robot's battery.",
    match: "Elastic over the rest of the screen, and nothing else.",
  }[state.kind];
  // Windows move on a press only: somebody may be typing in one of them.
  const other = state.arranged && state.arranged.kind !== state.kind ? " The screen is still arranged as before: press Arrange now." : "";
  $("#layout-text").textContent = (layout ? "" : fieldUse ? `The field is used for ${uses[fieldUse]}. `
    : "Galaxia has not said yet what the field is used for. ") + text + other;
}

function renderMonitors() {
  const monitors = state.monitors || [];
  const box = $("#monitors");
  const key = JSON.stringify([monitors, state.chosen, state.preview, state.kind, state.settings.dashboard, state.settings.hideStops]);
  if (box.dataset.key === key || !monitors.length) return;
  box.dataset.key = key;
  const minX = Math.min(...monitors.map((m) => m.bounds.x)), minY = Math.min(...monitors.map((m) => m.bounds.y));
  const maxX = Math.max(...monitors.map((m) => m.bounds.x + m.bounds.width));
  const maxY = Math.max(...monitors.map((m) => m.bounds.y + m.bounds.height));
  const width = box.clientWidth || 1000, height = 300;
  const scale = Math.min((width - 20) / (maxX - minX), (height - 10) / (maxY - minY));
  box.style.height = (maxY - minY) * scale + "px";
  const offsetX = (width - (maxX - minX) * scale) / 2;
  const gap = 6;
  box.replaceChildren(...monitors.map((monitor, index) => {
    const chosen = monitor.id === state.chosen;
    const node = el("div", {
      class: "monitor" + (chosen ? " chosen" : ""),
      style: `left:${offsetX + (monitor.bounds.x - minX) * scale + gap / 2}px;top:${(monitor.bounds.y - minY) * scale}px;` +
        `width:${monitor.bounds.width * scale - gap}px;height:${monitor.bounds.height * scale - gap}px`,
      onclick: () => saveSettings({ monitor: monitor.id }),
      title: monitor.id,
    }, el("div", { class: "monitor-label" }, el("b", {}, String(index + 1)),
      `${monitor.name} · ${monitor.bounds.width}×${monitor.bounds.height}${monitor.primary ? " · main" : ""}`));
    if (chosen) {
      const zone = (rect, cls, label) => el("div", {
        class: "zone " + cls,
        style: `left:${(rect.x - monitor.bounds.x) * scale}px;top:${(rect.y - monitor.bounds.y) * scale}px;` +
          `width:${rect.width * scale - 2}px;height:${rect.height * scale - 2}px`,
      }, label);
      if (state.preview.strip.height) node.append(zone(state.preview.strip, "strip", ""));
      node.append(zone(state.preview.dashboard, "dash", state.programs.dashboard.name), zone(state.preview.driverStation, "ds", "Driver Station"),
        zone(state.preview.panel, "stops", "Stops"));
    }
    if (state.preview.editor.width && monitor.id === (state.preview.editorMonitor || state.chosen)) {
      const rect = state.preview.editor;
      node.append(el("div", {
        class: "zone editor",
        style: `left:${(rect.x - monitor.bounds.x) * scale}px;top:${(rect.y - monitor.bounds.y) * scale}px;` +
          `width:${rect.width * scale - 2}px;height:${rect.height * scale - 2}px`,
      }, state.settings.leaveEditor ? "" : "Code editor"));
    }
    return node;
  }));
}

function renderPrograms() {
  const programs = state.programs;
  const card = (title, program, settingKey) => {
    const input = el("input", { value: state.settings[settingKey] || "", placeholder: program.path || "Not found: paste its path" });
    input.onchange = () => saveSettings({ [settingKey]: input.value });
    return el("div", { class: "program" },
      el("div", { class: "program-name" }, title,
        el("span", { class: "pill " + (program.running ? "ok" : program.path ? "" : "bad") },
          program.running ? "Running" : program.path ? "Not running" : "Not found")),
      input);
  };
  const { dashboard, driverStation, elastic, advantageScope, otherProgram } = state.settings;
  const key = JSON.stringify([programs, state.kind, dashboard, driverStation, elastic, advantageScope, otherProgram]);
  if ($("#programs").dataset.key === key) return;
  $("#programs").dataset.key = key;
  const chosen = state.kind === "programming" ? dashboard || "elastic" : "elastic";
  const place = { elastic: "elastic", advantagescope: "advantageScope" }[chosen];
  $("#programs").replaceChildren(card("Driver Station", programs.driverStation, "driverStation"),
    ...(place ? [card(programs.dashboard.name, programs.dashboard, place)] : []));
}

// What goes over the Driver Station for the programmers. "Another program" is one that is open now.
const dashboards = [["elastic", "Elastic"], ["tuner", "Tuner X"], ["advantagescope", "AdvantageScope"], ["other", "Another program"], ["none", "Nothing"]];

function renderDashboards() {
  const box = $("#dashboards");
  const chosen = state.settings.dashboard || "elastic";
  if (box.children.length === 1) {
    box.append(...dashboards.map(([id, name]) => el("label", {},
      el("input", { type: "radio", name: "dashboard", value: id, onchange: () => saveSettings({ dashboard: id }) }), name)));
  }
  for (const input of box.querySelectorAll("input")) input.checked = input.value === chosen;
  const select = $("#other-program");
  const show = state.kind === "programming" && chosen === "other";
  if (show && select.classList.contains("hidden")) listPrograms();
  select.classList.toggle("hidden", !show);
}

async function listPrograms() {
  const select = $("#other-program");
  const now = state.settings.otherProgram || {};
  let open = [];
  try { open = await api("/api/programs"); } catch (error) { toast(error.message, true); }
  const name = (program) => `${program.title} (${program.path.split("\\").pop()})`;
  const option = (program, text) => el("option", { value: JSON.stringify(program) }, text);
  const others = open.filter((program) => program.path !== now.path);
  select.replaceChildren(now.path ? option(now, name(now)) : option(null, "Choose an open program"), ...others.map((p) => option(p, name(p))));
}
$("#other-program").onfocus = listPrograms;
$("#other-program").onchange = (event) => {
  const program = JSON.parse(event.target.value);
  if (program) saveSettings({ otherProgram: program });
};

async function saveSettings(change) {
  try {
    state = await api("/api/settings", { ...state.settings, ...change });
    render();
  } catch (error) { toast(error.message, true); }
}

$("#arrange").onclick = async () => {
  const button = $("#arrange");
  button.disabled = true;
  button.textContent = "Arranging…";
  try {
    const result = await api("/api/arrange", {});
    toast(result.warning ? "Arranged, but: " + result.warning : "Arranged", !!result.warning);
  } catch (error) { toast(error.message, true); }
  button.disabled = false;
  button.textContent = "Arrange now";
  refresh();
};
$("#recordings").onclick = () => api("/api/recordings/open", {}).catch((error) => toast(error.message, true));
$("#identify").onclick = () => api("/api/identify", {}).catch((error) => toast(error.message, true));
$("#opt-start").onchange = (event) => saveSettings({ arrangeOnStart: event.target.checked });
$("#opt-keep").onchange = (event) => saveSettings({ keepArranged: event.target.checked });
$("#opt-editor").onchange = (event) => saveSettings({ leaveEditor: !event.target.checked });
$("#opt-stops").onchange = (event) => saveSettings({ hideStops: !event.target.checked });
// The app tidies what was typed ("10.0.100.5" becomes "10.0.100.5:8770"); the box shows what it will use.
$("#field-save").onclick = () => saveSettings({ field: $("#field-input").value.trim() })
  .then(() => { $("#field-input").value = state.settings.field || ""; });
$("#key-save").onclick = () => api("/api/field-key", { key: $("#key-input").value })
  .then(() => toast("Field key saved")).catch((error) => toast(error.message, true));
for (const kind of ["estop", "astop"]) {
  $("#test-" + kind).onclick = async () => {
    try { const result = await api("/api/stop", { kind }); toast(`${kind.toUpperCase()} sent (${result.route})`); }
    catch (error) { toast(error.message, true); }
  };
}
refresh().then(() => { $("#field-input").value = state.settings.field || ""; });
setInterval(refresh, 1200);
window.addEventListener("resize", () => { $("#monitors").dataset.key = ""; render(); });

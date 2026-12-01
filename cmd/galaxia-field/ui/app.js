"use strict";
// Galaxia Field: the field computer's page. Plain JavaScript, no build step, like Galaxia's own pages.

const $ = (selector, root = document) => root.querySelector(selector);
const el = (tag, attributes = {}, ...children) => {
  const node = document.createElement(tag);
  for (const [key, value] of Object.entries(attributes)) {
    if (value === undefined || value === null || value === false) continue;
    if (key === "class") node.className = value;
    else if (key === "style") node.style.cssText = value;
    else if (key.startsWith("on")) node.addEventListener(key.slice(2), value);
    else if (key === "html") node.innerHTML = value;
    else node.setAttribute(key, value === true ? "" : value);
  }
  for (const child of children.flat()) {
    if (child === null || child === undefined || child === false) continue;
    node.append(child instanceof Node ? child : document.createTextNode(String(child)));
  }
  return node;
};

async function api(path, options = {}) {
  const init = { method: options.method || "GET", headers: {} };
  if (options.body instanceof FormData) init.body = options.body;
  else if (options.body !== undefined) {
    init.body = JSON.stringify(options.body);
    init.headers["Content-Type"] = "application/json";
  }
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
  toast.timer = setTimeout(() => node.classList.add("hidden"), 3800);
}

function modal(title, body, buttons = []) {
  $("#modal-title").textContent = title;
  $("#modal-body").replaceChildren(body);
  $("#modal-foot").replaceChildren(...buttons);
  $("#modal").classList.remove("hidden");
}
function closeModal() { $("#modal").classList.add("hidden"); }
$("#modal-close").onclick = closeModal;
$("#modal").addEventListener("click", (event) => { if (event.target.id === "modal") closeModal(); });

// Tabs.
for (const tab of document.querySelectorAll(".tab")) {
  tab.onclick = () => showTab(tab.dataset.tab);
}
function showTab(name) {
  for (const tab of document.querySelectorAll(".tab")) tab.classList.toggle("active", tab.dataset.tab === name);
  for (const page of document.querySelectorAll(".page")) page.classList.toggle("active", page.id === "page-" + name);
  if (name === "automation") loadAutomation();
  if (name === "setup") loadSetup();
  history.replaceState(null, "", "#" + name);
}

// ---------------------------------------------------------------- Field
let state = null;

function connect() {
  const source = new EventSource("/api/events");
  source.onopen = () => { $("#live").className = "live ok"; $("#live-text").textContent = "Live"; };
  source.onmessage = (event) => { state = JSON.parse(event.data); render(); };
  source.onerror = () => {
    $("#live").className = "live bad"; $("#live-text").textContent = "Reconnecting";
  };
}

function modeById(id) { return (state.modes || []).find((mode) => mode.id === id); }

function render() {
  $("#field-name").textContent = state.fieldName;
  $("#sim-banner").classList.toggle("hidden", !state.simulated);
  const current = modeById(state.mode);
  const hero = $("#hero-mode");
  const changing = state.change && state.change.state === "running";
  if (changing) {
    const target = modeById(state.change.target);
    hero.textContent = "Switching to " + (target ? target.title : state.change.target);
    hero.style.color = target ? target.color : "";
    $("#hero-desc").textContent = "Keep everything plugged in. This page shows each step as it happens.";
  } else if (current) {
    hero.textContent = current.title;
    hero.style.color = current.color;
    $("#hero-desc").textContent = current.description;
  } else {
    hero.textContent = "Unknown";
    hero.style.color = "var(--muted)";
    $("#hero-desc").textContent = state.radio.reachable
      ? "The radio answers, but not as any mode expects. Pick the mode you want."
      : "The radio does not answer yet. It may be booting, or unplugged.";
  }
  renderModes(changing);
  renderChange();
  renderTiles();
}

function renderModes(changing) {
  const container = $("#modes");
  // Keep the cards (and any hold in progress) when nothing about them changed.
  const key = JSON.stringify([state.modes, state.mode, changing]);
  if (container.dataset.key === key) return;
  container.dataset.key = key;
  container.replaceChildren(...(state.modes || []).map((mode) => {
    const isCurrent = mode.id === state.mode;
    const button = holdButton(isCurrent ? "Run the checks again" : "Hold to switch", () => startChange(mode.id));
    button.disabled = changing || !!mode.blocker;
    return el("div", { class: "mode" + (isCurrent ? " current" : ""), style: `--accent:${mode.color}` },
      el("div", { class: "mode-top" },
        el("div", { class: "mode-name" }, mode.title),
        isCurrent ? el("div", { class: "mode-badge" }, el("span", { class: "pulse" }), "Active") : null),
      el("div", { class: "mode-desc" }, mode.description),
      el("div", { class: "mode-foot" }, button,
        el("button", { class: "btn ghost", onclick: () => previewMode(mode) }, "What changes?")),
      mode.blocker ? el("div", { class: "mode-blocker" }, "⚠ " + mode.blocker + " ",
        el("a", { href: "#setup", onclick: () => showTab("setup"), style: "color:inherit" }, "Fix it in Setup")) : null);
  }));
}

// A button that acts only when held for a second, filling as it is held.
function holdButton(label, action) {
  const fill = el("div", { class: "fill" });
  const button = el("button", { class: "hold" }, fill, el("span", {}, label));
  let start = 0, frame = 0;
  const reset = () => { cancelAnimationFrame(frame); start = 0; fill.style.width = "0"; };
  const tick = (time) => {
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
  button.addEventListener("keydown", (event) => { if (event.key === "Enter") action(); });
  return button;
}

async function startChange(modeId) {
  try {
    await api("/api/mode", { method: "POST", body: { mode: modeId } });
  } catch (error) {
    toast(error.message, true);
  }
}

async function previewMode(mode) {
  try {
    const plan = await api("/api/plan/" + mode.id);
    const rows = plan.vlans.filter((vlan) => vlan.untagged.length || vlan.tagged.length).map((vlan) =>
      el("tr", {}, el("td", {}, String(vlan.vlan)), el("td", {}, vlan.name),
        el("td", {}, ports(vlan.untagged)), el("td", {}, ports(vlan.tagged))));
    const body = el("div", {},
      el("p", { class: "muted" }, mode.description),
      el("h3", {}, "Switch VLANs"),
      el("table", { class: "vlan-table" },
        el("thead", {}, el("tr", {}, el("th", {}, "VLAN"), el("th", {}, "Name"), el("th", {}, "Untagged ports"),
          el("th", {}, "Tagged ports"))),
        el("tbody", {}, rows)),
      el("h3", { style: "margin-top:16px" }, "Commands sent to the switch"),
      el("pre", { class: "code", style: "margin-top:8px" }, plan.commands.join("\n")));
    modal(mode.title + ": what changes", body, [el("button", { class: "btn", onclick: closeModal }, "Close")]);
  } catch (error) {
    toast(error.message, true);
  }
}

function ports(list) { return list && list.length ? list.join(", ") : "–"; }

const stepGlyph = { done: "✓", skipped: "✓", failed: "!", waiting: "✋", pending: "" };

function renderChange() {
  const change = state.change;
  const box = $("#change");
  if (!change) { box.classList.add("hidden"); return; }
  box.classList.remove("hidden");
  const target = modeById(change.target);
  const title = target ? target.title : change.target;
  const running = change.state === "running";
  $("#change-title").textContent = {
    running: "Switching to " + title, done: title + " is ready", failed: "Could not finish switching to " + title,
    cancelled: "Switching to " + title + " was cancelled",
  }[change.state];
  const seconds = Math.round(((change.finished && !change.finished.startsWith("0001")
    ? new Date(change.finished) : new Date()) - new Date(change.started)) / 1000);
  $("#change-sub").textContent = running ? `Running for ${seconds} s` : `Took ${seconds} s`;
  $("#change-cancel").classList.toggle("hidden", !running);
  $("#change-dismiss").classList.toggle("hidden", running);
  box.style.borderColor = change.state === "failed" ? "rgba(239,68,68,.5)"
    : change.state === "done" ? "rgba(34,197,94,.5)" : "";

  const list = $("#steps");
  const openLogs = new Set([...list.querySelectorAll("details[open]")].map((node) => node.dataset.step));
  list.replaceChildren(...change.steps.map((step, index) => {
    const indeterminate = step.state === "running" && step.progress < 0;
    const children = [
      el("div", { class: "step-title" }, step.title,
        step.state === "skipped" ? el("span", { class: "pill ok" }, "Already right") : null),
      el("div", { class: "step-detail" }, step.detail),
    ];
    if (step.state === "running") {
      children.push(el("div", { class: "bar" + (indeterminate ? " indeterminate" : "") },
        el("div", { style: `width:${Math.max(0, step.progress) * 100}%` })));
    }
    if (step.error) children.push(el("div", { class: "step-error" }, step.error));
    if (step.state === "waiting" && step.manual) {
      children.push(el("div", { class: "manual" },
        el("strong", {}, "Set these on the switch's own web page, then press Done:"),
        el("ol", {}, step.manual.map((line) => el("li", {}, line))),
        el("button", { class: "btn primary", onclick: () => api("/api/confirm", { method: "POST", body: { step: step.id } }) }, "Done")));
    }
    if (step.log && step.log.length) {
      const details = el("details", { "data-step": step.id, open: openLogs.has(step.id) || step.state === "failed" },
        el("summary", { class: "muted", style: "cursor:pointer;margin-top:6px;font-size:12px" }, `Log (${step.log.length})`),
        el("div", { class: "step-log" }, step.log.join("\n")));
      children.push(details);
    }
    return el("li", { class: "step " + step.state },
      el("div", { class: "step-icon" }, step.state === "pending" ? String(index + 1) : stepGlyph[step.state] || ""),
      el("div", {}, children));
  }));
  for (const log of list.querySelectorAll(".step-log")) log.scrollTop = log.scrollHeight;
}
$("#change-cancel").onclick = () => api("/api/cancel", { method: "POST" });
$("#change-dismiss").onclick = () => api("/api/dismiss", { method: "POST" });

function setTile(id, main, sub, level) {
  const tile = $("#tile-" + id);
  $(".tile-main", tile).textContent = main;
  $(".tile-sub", tile).textContent = sub;
  const indicator = $(".tile-state", tile);
  indicator.className = "tile-state " + level;
  indicator.replaceChildren(el("span", { class: "dot" }));
}

function renderTiles() {
  const radio = state.radio;
  setTile("radio", radio.reachable ? radio.firmware : "Not answering",
    radio.reachable ? `${radio.version} at ${radio.address} · ${radio.detail}` : radio.detail,
    radio.reachable ? "ok" : "bad");
  const sw = state.switch;
  const lastMode = modeById(sw.lastMode);
  setTile("switch", sw.model || "Model not set",
    (sw.driver === "manual" ? "Set by hand" : `${sw.address}`) + (lastMode ? ` · last set to ${lastMode.title}` : ""),
    sw.driver === "manual" ? "warn" : "ok");
  const computer = state.computer;
  setTile("computer", (computer.addresses || []).join(", ") || "No address",
    computer.adapter + (computer.ok ? "" : " · not as the mode expects"), computer.ok ? "ok" : "warn");
  setTile("fms", state.fms.running ? "Running" : "Not running", state.fms.url, state.fms.running ? "ok" : "warn");
}

// ---------------------------------------------------------------- Automation
let automation = null;

async function loadAutomation() {
  try {
    automation = await api("/api/automation");
  } catch (error) {
    toast(error.message, true);
    return;
  }
  $("#recipe-folder").textContent = automation.folder;
  const notice = $("#automation-notice");
  const problems = [...(automation.problems || [])];
  if (automation.fmsError) problems.unshift(automation.fmsError);
  notice.className = "notice error" + (problems.length ? "" : " hidden");
  notice.replaceChildren(...problems.map((problem) => el("div", {}, problem)));
  $("#recipes").replaceChildren(...automation.recipes.map((recipe) =>
    el("button", { class: "recipe", onclick: () => openRecipe(recipe) },
      el("div", { class: "recipe-icon" }, recipe.icon || "⚙️"),
      el("div", { class: "recipe-title" }, recipe.title),
      el("div", { class: "recipe-desc" }, recipe.description))));
  const options = automation.options || {};
  $("#automation-context").textContent = options.gameName ? `· ${options.gameName}, field profile "${options.profile}"` : "";
  const existing = options.existing || [];
  $("#existing").replaceChildren(...(existing.length ? existing.map((binding) =>
    el("div", { class: "binding" },
      el("div", {}, el("div", { class: "binding-id" }, binding.id),
        el("div", { class: "binding-what" }, `${binding.device} · ${binding.channel}`)),
      el("div", { class: "pill" }, binding.summary),
      el("button", { class: "icon-btn", title: "Remove", onclick: () => removeBinding(binding.id) }, "🗑"))) :
    [el("div", { class: "muted" }, "No input bindings yet.")]));
}
$("#automation-refresh").onclick = loadAutomation;

async function removeBinding(id) {
  if (!confirm(`Remove the binding ${id} from Galaxia?`)) return;
  try {
    await api("/api/automation/remove", { method: "POST", body: { id } });
    toast("Removed " + id);
    loadAutomation();
  } catch (error) { toast(error.message, true); }
}

function openRecipe(recipe) {
  const options = automation.options || {};
  const answers = {};
  const preview = el("pre", { class: "code" }, "Choose the options above to see the binding.");
  const error = el("div", { class: "notice error hidden" });
  const robotField = el("label", { class: "field hidden" }, el("span", {}, "Robot"),
    select((Array.from({ length: options.robots || 3 }, (_, i) => ({ id: String(i + 1), name: "Robot " + (i + 1) }))),
      (value) => { answers.robot = value; refresh(); }));
  let timer = 0;
  const refresh = () => {
    clearTimeout(timer);
    timer = setTimeout(async () => {
      const elementNeed = recipe.needs.find((need) => need.kind === "score_element");
      const element = elementNeed && (options.elements || []).find((item) => item.id === answers[elementNeed.id]);
      robotField.classList.toggle("hidden", !(element && element.scope === "robot"));
      try {
        const result = await api("/api/automation/preview", { method: "POST", body: { recipe: recipe.id, answers } });
        preview.textContent = result.yaml;
        error.classList.add("hidden");
        addButton.disabled = false;
      } catch (problem) {
        preview.textContent = problem.message;
        addButton.disabled = true;
      }
    }, 150);
  };
  const fields = recipe.needs.map((need) => {
    let input;
    switch (need.kind) {
      case "device_channel": {
        const channels = (options.channels || []).filter((channel) => !need.types || need.types.includes(channel.type));
        input = select(channels.map((channel) => ({
          id: JSON.stringify({ device: channel.device, channel: channel.channel, type: channel.type }),
          name: `${channel.deviceName} · ${channel.name} (${channel.type})${channel.online ? "" : ", offline"}`,
        })), (value) => { answers[need.id] = value ? JSON.parse(value) : null; refresh(); },
        channels.length ? null : "No approved device has such an input yet");
        break;
      }
      case "score_element": {
        const elements = (options.elements || []).filter((item) => !need.types || need.types.includes(item.type));
        input = select(elements.map((item) => ({ id: item.id, name: `${item.name} (${item.type}, per ${item.scope})` })),
          (value) => { answers[need.id] = value; refresh(); },
          elements.length ? null : "The game has no element of that kind that devices may change");
        break;
      }
      case "alliance":
        input = select(options.alliances || [], (value) => { answers[need.id] = value; refresh(); });
        break;
      case "station":
        input = select((options.stations || []).map((id) => ({ id, name: id })), (value) => { answers[need.id] = value; refresh(); });
        break;
      case "choice":
        input = select((need.choices || []).map((id) => ({ id, name: id })), (value) => { answers[need.id] = value; refresh(); });
        break;
      case "phases": {
        const boxes = (options.phases || []).map((phase) => {
          const box = el("input", { type: "checkbox", style: "width:auto", value: phase.id });
          box.onchange = () => {
            answers[need.id] = [...boxes].filter((item) => item.checked).map((item) => item.value);
            refresh();
          };
          return box;
        });
        input = el("div", { class: "inline", style: "flex-wrap:wrap;gap:14px" }, (options.phases || []).map((phase, i) =>
          el("label", { class: "inline", style: "gap:6px" }, boxes[i], phase.name)));
        break;
      }
      default:
        input = el("input", { oninput: (event) => { answers[need.id] = event.target.value; refresh(); } });
    }
    return el("label", { class: "field" }, el("span", {}, need.label + (need.optional ? " (optional)" : "")), input);
  });
  const addButton = el("button", { class: "btn primary", disabled: true, onclick: async () => {
    try {
      await api("/api/automation/add", { method: "POST", body: { recipe: recipe.id, answers } });
      closeModal();
      toast(recipe.title + " added to Galaxia");
      loadAutomation();
    } catch (problem) {
      error.textContent = problem.message;
      error.classList.remove("hidden");
    }
  } }, "Add to Galaxia");
  modal((recipe.icon || "") + " " + recipe.title, el("div", {},
    el("p", { class: "muted", style: "margin-top:0" }, recipe.description), fields, robotField,
    el("div", { class: "muted", style: "font-size:12px;margin:6px 0" }, "The binding Galaxia gets:"), preview, error),
  [el("button", { class: "btn ghost", onclick: closeModal }, "Cancel"), addButton]);
}

function select(items, onchange, emptyText) {
  const node = el("select", {},
    el("option", { value: "" }, emptyText || "Choose…"),
    items.map((item) => el("option", { value: item.id }, item.name || item.id)));
  node.onchange = () => onchange(node.value);
  return node;
}

// ---------------------------------------------------------------- Setup
let setup = null;
const secrets = {};

async function loadSetup() {
  try {
    setup = await api("/api/profile");
  } catch (error) {
    $("#setup-notice").className = "notice error";
    $("#setup-notice").textContent = error.message;
    return;
  }
  $("#profile-path").textContent = setup.path;
  $("#setup-notice").className = "notice hidden";
  renderSetup();
}

// bind makes an input that edits profile[path...].
function bind(path, options = {}) {
  let target = setup.profile;
  for (const key of path.slice(0, -1)) target = target[key] = target[key] || {};
  const last = path[path.length - 1];
  const input = options.choices
    ? el("select", {}, options.choices.map(([value, label]) => el("option", { value }, label)))
    : el("input", { type: options.type || "text", placeholder: options.placeholder || "" });
  input.value = target[last] ?? "";
  input.onchange = () => {
    target[last] = options.type === "number" ? Number(input.value) : input.value;
    if (options.rerender) renderSetup();
  };
  return input;
}

function field(label, input, hint) {
  return el("label", { class: "field" }, el("span", {}, label), input, hint ? el("div", { class: "hint" }, hint) : null);
}

function secret(name, label) {
  const input = el("input", { type: "password", placeholder: setup.secrets[name] ? "•••••••• (set; type to change)" : "Not set" });
  input.onchange = () => { secrets[name] = input.value; };
  return field(label, input);
}

function renderSetup() {
  const profile = setup.profile;
  const sw = profile.switch || (profile.switch = {});
  const modes = profile.modes || {};
  const cards = [];

  cards.push(el("div", { class: "setup-card" },
    el("h3", {}, "Field"),
    el("p", { class: "muted" }, "The name both apps show, and this computer's network adapter to the field."),
    field("Field name", bind(["field_name"])),
    field("Network adapter", bind(["network_adapter"], { choices: (setup.adapters || []).map((name) => [name, name]) }),
      "The adapter whose cable goes to the switch."),
    secret("key", "Field key for driver stations (optional)")));

  cards.push(el("div", { class: "setup-card" },
    el("h3", {}, "Switch"),
    el("p", { class: "muted" }, "An HP ProCurve: the app can set its VLANs over Telnet (on by default) or SSH. Press Identify to read the exact model from the switch."),
    el("div", { class: "row" },
      field("Driver", bind(["switch", "driver"], { choices: [["procurve", "HP ProCurve (command line)"], ["manual", "By hand (web page)"]], rerender: true })),
      field("Protocol", bind(["switch", "protocol"], { choices: [["telnet", "Telnet"], ["ssh", "SSH"]] }))),
    el("div", { class: "row" },
      field("Address", bind(["switch", "address"], { placeholder: "10.0.100.3" })),
      field("Username", bind(["switch", "username"], { placeholder: "manager (often empty)" }))),
    el("div", { class: "row" }, secret("switchPassword", "Password"), secret("switchEnable", "Enable password")),
    field("Model", bind(["switch", "model"])),
    el("div", { class: "inline" },
      el("button", { class: "btn", onclick: identifySwitch }, "Identify the switch"),
      el("span", { class: "muted", id: "identify-result" }))));

  const portRoles = Object.keys(sw.ports || {}).sort((a, b) => (sw.ports[a] || 0) - (sw.ports[b] || 0));
  cards.push(el("div", { class: "setup-card" },
    el("h3", {}, "Switch ports"),
    el("p", { class: "muted" }, "Which port each thing is plugged into. Keep this computer and the switch's own address in VLAN 100 in every mode, so the app never cuts itself off."),
    el("div", { class: "ports" }, portRoles.map((role) => field(role.toUpperCase(), bind(["switch", "ports", role], { type: "number" }))))));

  for (const [id, mode] of Object.entries(modes)) {
    const radio = mode.radio || (mode.radio = {});
    const upload = el("input", { type: "file", accept: ".bin,.tar,.img,.age,*" });
    const checksum = el("input", { placeholder: "Built in for current releases; paste another SHA-256 here" });
    checksum.value = radio.checksum || "";
    checksum.onchange = () => { radio.checksum = checksum.value.trim(); };
    upload.onchange = async () => {
      if (!upload.files.length) return;
      const form = new FormData();
      form.append("file", upload.files[0]);
      form.append("checksum", checksum.value.trim());
      try {
        const result = await api("/api/firmware/" + id, { method: "POST", body: form });
        radio.firmware = result.firmware;
        toast("Firmware saved for " + mode.title);
        renderSetup();
      } catch (error) { toast(error.message, true); }
    };
    const teamAp = radio.team_access_point;
    cards.push(el("div", { class: "setup-card", style: `border-color:${mode.color}55` },
      el("h3", { style: `color:${mode.color}` }, mode.title),
      el("p", { class: "muted" }, mode.description),
      el("div", { class: "row" },
        field("Radio address", bind(["modes", id, "radio", "address"])),
        field("Firmware version contains", bind(["modes", id, "radio", "version_contains"]))),
      field("Radio firmware", el("div", {}, el("div", { class: "muted", style: "margin-bottom:6px" },
        radio.firmware ? "📦 " + radio.firmware : "None yet: choose the file you downloaded from Vivid-Hosting"), upload),
        teamAp ? "The ordinary VH-109 radio firmware." : "The VH-109 access point (practice) firmware."),
      field("Firmware checksum", checksum),
      teamAp ? el("div", { class: "row" },
        field("Team number", bind(["modes", id, "radio", "team_access_point", "team_number"], { type: "number" })),
        field("6 GHz WPA key", bind(["modes", id, "radio", "team_access_point", "wpa_key_6ghz"]))) : null,
      el("div", { class: "row" },
        field("Galaxia FMS", bind(["modes", id, "fms"], { choices: [["start", "Start it"], ["stop", "Stop it"], ["leave", "Leave it"]] })),
        field("This computer", bind(["modes", id, "address", "kind"], { choices: [["static", "Static address"], ["dhcp", "DHCP"], ["leave", "Leave it"]] })))));
  }

  cards.push(el("div", { class: "setup-card" },
    el("h3", {}, "Galaxia FMS"),
    el("p", { class: "muted" }, "Where the FMS program is, for starting it in FMS mode."),
    field("Program", bind(["fms", "exe"])),
    field("Web address here", bind(["fms", "url"])),
    field("Web address for driver stations", bind(["fms", "driver_station_url"])),
    secret("fmsToken", "Admin API token (only once Galaxia logins are on)")));

  $("#setup").replaceChildren(...cards);
}

async function identifySwitch() {
  const out = $("#identify-result");
  out.replaceChildren(el("span", { class: "spinner" }), " Asking the switch…");
  try {
    await saveSetup(true);
    const identity = await api("/api/switch/identify", { method: "POST" });
    out.textContent = [identity.model, identity.productCode, identity.firmware && "firmware " + identity.firmware]
      .filter(Boolean).join(" · ") || "Connected, but the model was not in its answer";
    await loadSetup();
  } catch (error) {
    out.textContent = error.message;
  }
}

async function saveSetup(quiet) {
  try {
    await api("/api/profile", { method: "POST", body: { profile: setup.profile, secrets } });
    for (const key of Object.keys(secrets)) delete secrets[key];
    if (!quiet) {
      toast("Saved");
      loadSetup();
    }
  } catch (error) {
    $("#setup-notice").className = "notice error";
    $("#setup-notice").textContent = error.message;
    throw error;
  }
}
$("#setup-save").onclick = () => saveSetup(false).catch(() => {});

connect();
if (location.hash) showTab(location.hash.slice(1));
setInterval(() => { if (state && state.change && state.change.state === "running") renderChange(); }, 1000);

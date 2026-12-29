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

// The icons that are in the page itself.
for (const node of document.querySelectorAll("[data-icon]")) node.append(icon(node.dataset.icon));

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
  $("#modal-title").replaceChildren(...[title].flat());
  $("#modal-body").replaceChildren(body);
  $("#modal-foot").replaceChildren(...buttons);
  $("#modal").classList.remove("hidden");
}
function closeModal() { $("#modal").classList.add("hidden"); }
$("#modal-close").onclick = closeModal;
$("#modal").addEventListener("click", (event) => { if (event.target.id === "modal") closeModal(); });

// Tabs.
for (const tab of document.querySelectorAll(".tab[data-tab]")) {
  tab.onclick = () => showTab(tab.dataset.tab);
}
function showTab(name) {
  for (const tab of document.querySelectorAll(".tab")) tab.classList.toggle("active", tab.dataset.tab === name);
  for (const page of document.querySelectorAll(".page")) page.classList.toggle("active", page.id === "page-" + name);
  if (name === "automation") loadAutomation();
  if (name === "setup" || name === "radio") loadSetup();
  if (name === "setup") updateCard.show($("#update"));
  if (window.radioTab) window.radioTab(name === "radio");
  if (window.networkTab) window.networkTab(name === "network");
  if (window.accessTab) window.accessTab(name === "access");
  if (window.healthTab) window.healthTab(name === "health");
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
    // The browser tries again by itself after a dropped connection, but gives up for good on an answer that is not
    // the stream (the app refusing this computer for a while, say): start over a little later then.
    if (source.readyState === EventSource.CLOSED) setTimeout(connect, 3000);
  };
}

function modeById(id) { return (state.modes || []).find((mode) => mode.id === id); }

function render() {
  // A field nobody has named would only say the program's name a second time.
  $("#field-name").textContent = state.fieldName.toLowerCase() === "galaxia field" ? "Field control" : state.fieldName;
  $("#sim-banner").classList.toggle("hidden", !state.simulated);
  const current = modeById(state.mode);
  const hero = $("#hero-mode");
  const changing = state.change && state.change.state === "running";
  if (changing) {
    const target = modeById(state.change.target);
    hero.textContent = "Switching to " + (target ? target.title : state.change.target);
    $("#hero-desc").textContent = "Keep everything plugged in. This page shows each step as it happens.";
  } else if (current) {
    hero.textContent = current.title;
    $("#hero-desc").textContent = current.description;
  } else {
    hero.textContent = "Unknown";
    $("#hero-desc").textContent = state.radio.reachable
      ? "The radio answers, but not as any mode expects. Pick the mode you want."
      : (state.problems || []).length ? "This app reads the mode from the field radio, which does not answer. Below is what to do."
        : "The radio does not answer yet. It may be booting, or unplugged.";
  }
  renderProblems();
  renderModes(changing);
  renderChange();
  renderTiles();
  renderRobotAddress();
  renderLinks();
}

function renderModes(changing) {
  const container = $("#modes");
  // Keep the cards (and any hold in progress) when nothing about them changed.
  const key = JSON.stringify([state.modes, state.mode, changing]);
  if (container.dataset.key === key) return;
  container.dataset.key = key;
  container.replaceChildren(...(state.modes || []).map((mode) => {
    const isCurrent = mode.id === state.mode;
    const button = holdButton(isCurrent ? "Run the checks again" : "Hold to switch", () => checkThenChange(mode));
    button.disabled = changing || !!mode.blocker;
    return el("div", { class: "mode" + (isCurrent ? " current" : "") },
      el("div", { class: "mode-top" },
        el("div", { class: "mode-name" }, mode.title),
        isCurrent ? el("div", { class: "mode-badge" }, icon("done"), "In use now") : null),
      el("div", { class: "mode-desc" }, mode.description),
      el("div", { class: "mode-foot" }, button,
        el("button", { class: "btn ghost", onclick: () => showPreflight(mode) }, "Check"),
        el("button", { class: "btn ghost", onclick: () => previewMode(mode) }, "What changes?")),
      mode.blocker ? el("div", { class: "mode-blocker" }, icon("alert"), el("div", {}, mode.blocker + " ",
        // Only a missing firmware file is Setup's to fix; a match under way just has to end.
        /firmware/i.test(mode.blocker)
          ? el("a", { href: "#radio", onclick: () => showTab("radio"), style: "color:inherit" }, "Fix it on the Radio tab")
          : null)) : null);
  }));
}

// A button that acts only when held for a second, filling as it is held.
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

// Before a change: the checks run first, and the change starts at once when all are green. Otherwise they are shown,
// with their fixes, and the change waits for a second press.
async function checkThenChange(mode) {
  let preflight;
  try {
    preflight = await api("/api/preflight/" + mode.id);
  } catch (error) {
    toast(error.message, true);
    return;
  }
  if (preflight.checks.every((check) => check.state === "ok")) {
    startChange(mode.id);
    return;
  }
  renderPreflight(mode, preflight, true);
}

async function showPreflight(mode) {
  try {
    renderPreflight(mode, await api("/api/preflight/" + mode.id), false);
  } catch (error) {
    toast(error.message, true);
  }
}

const checkLevel = { ok: "ok", warn: "warn", fail: "bad" };

function renderPreflight(mode, preflight, switching) {
  const rows = preflight.checks.map((check) => el("li", { class: "check" },
    el("span", { class: "pill " + checkLevel[check.state] }, { ok: "OK", warn: "Note", fail: "Problem" }[check.state]),
    el("div", {},
      el("div", { class: "check-title" }, check.title),
      el("div", { class: "muted", style: "font-size:13px" }, check.detail)),
    check.fix ? el("button", { class: "btn", onclick: () => runFix(mode, check) }, check.fixLabel) : null));
  const buttons = [el("button", { class: "btn ghost", onclick: () => showPreflight(mode) }, "Check again")];
  if (switching) {
    const go = el("button", { class: "btn primary", onclick: () => { closeModal(); startChange(mode.id); } },
      preflight.ready ? "Switch anyway" : "Switch, knowing it will stop");
    buttons.push(go);
  }
  buttons.push(el("button", { class: "btn", onclick: closeModal }, "Close"));
  const summary = preflight.ready
    ? "Nothing stops the change." : "Something would stop the change part way. Fix it first, or the field is left between modes.";
  modal("Before switching to " + mode.title, el("div", {},
    el("p", { class: "muted" }, summary), el("ul", { class: "checks" }, rows)), buttons);
}

async function runFix(mode, check) {
  if (check.fix === "lock") {
    lockFms(() => showPreflight(mode));
    return;
  }
  try {
    await api(`/api/fix/${mode.id}/${check.fix}`, { method: "POST" });
    toast("Done: " + check.title);
  } catch (error) {
    toast(error.message, true);
  }
  showPreflight(mode);
}

// Sets Galaxia's admin password; the field app keeps the token Galaxia gives it, so it is not locked out.
function lockFms(after) {
  const password = el("input", { type: "password", placeholder: "At least 6 characters", autocomplete: "new-password" });
  const again = el("input", { type: "password", placeholder: "Once more", autocomplete: "new-password" });
  const save = async () => {
    if (password.value !== again.value) { toast("The two passwords differ.", true); return; }
    try {
      await api("/api/lock", { method: "POST", body: { password: password.value } });
      toast("Galaxia's admin password is set. Log in to Galaxia as admin with it.");
      closeModal();
      if (after) after();
    } catch (error) {
      toast(error.message, true);
    }
  };
  modal("Galaxia's admin password", el("div", {},
    el("p", { class: "muted" }, "Only the admin login can start a match once it is set: scorers, referees, phones " +
      "and tablets cannot. Log in to Galaxia as admin with this password. Add scorer and referee logins on Galaxia's " +
      "Setup → Accounts."),
    field("Admin password", password), field("Again", again)),
  [el("button", { class: "btn primary", onclick: save }, "Set it"), el("button", { class: "btn", onclick: closeModal }, "Cancel")]);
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
      // The ports of somebody else's that the change does not touch, or that it would stop for.
      (plan.notes || []).map((note) => el("p", { class: "notice", style: "margin-top:12px" }, note)),
      el("h3", { style: "margin-top:16px" }, "Commands sent to the switch"),
      el("pre", { class: "code", style: "margin-top:8px" }, plan.commands.join("\n")));
    modal(mode.title + ": what changes", body, [el("button", { class: "btn", onclick: closeModal }, "Close")]);
  } catch (error) {
    toast(error.message, true);
  }
}

function ports(list) { return list && list.length ? list.join(", ") : "–"; }

function devicesPort(profile) {
  return (profile.switch && profile.switch.ports && profile.switch.ports.devices) || 9;
}

// What a switch port role is, for its field on Setup.
function portRoleName(role) {
  const named = { ap: "Field radio", fms: "This computer", devices: "Field Wi-Fi" };
  if (named[role]) return named[role];
  const station = /^(red|blue)(\d)$/.exec(role);
  return station ? station[1][0].toUpperCase() + station[1].slice(1) + " " + station[2] : role.toUpperCase();
}

// wiringTable is the field's cables, from the profile as saved: each switch port, what plugs into it, and its VLANs
// in each mode.
function wiringTable(wiring) {
  if (!wiring || !wiring.rows) return el("div");
  return el("div", { class: "wiring" },
    el("table", { class: "vlan-table" },
      el("thead", {}, el("tr", {}, el("th", {}, "Port"), el("th", {}, "Plug in"),
        ...wiring.modes.map((mode) => el("th", {}, mode.title)))),
      el("tbody", {}, wiring.rows.map((row) => el("tr", {},
        el("td", {}, el("strong", {}, String(row.port))), el("td", {}, row.what),
        ...wiring.modes.map((mode) => el("td", { class: "muted" }, row.vlans[mode.id] || "–")))))),
    el("p", { class: "muted", style: "margin-top:8px" }, wiring.otherPorts),
    ...(wiring.notes || []).map((note) => el("p", { class: "muted" }, note)));
}

const stepIcons = { done: "check", skipped: "check", failed: "close", waiting: "hand" };

function renderChange() {
  const change = state.change;
  const box = $("#change");
  if (!change) { box.classList.add("hidden"); return; }
  box.className = "change " + change.state;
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
  const from = modeById(change.from);
  const undo = $("#change-undo");
  undo.classList.toggle("hidden", running || change.state === "done" || !from);
  if (from) undo.textContent = "Put it back to " + from.title;
  $("#change-dismiss").classList.toggle("hidden", running);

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
        el("button", { class: "btn primary", onclick: () => api("/api/confirm", { method: "POST", body: { step: step.id } }).catch((error) => toast(error.message, true)) }, "Done")));
    }
    if (step.log && step.log.length) {
      const details = el("details", { "data-step": step.id, open: openLogs.has(step.id) || step.state === "failed" },
        el("summary", { class: "muted", style: "cursor:pointer;margin-top:6px;font-size:12px" }, `Log (${step.log.length})`),
        el("div", { class: "step-log" }, step.log.join("\n")));
      children.push(details);
    }
    return el("li", { class: "step " + step.state },
      el("div", { class: "step-icon" }, step.state === "pending" ? String(index + 1) : stepIcons[step.state] ? icon(stepIcons[step.state]) : ""),
      el("div", {}, children));
  }));
  for (const log of list.querySelectorAll(".step-log")) log.scrollTop = log.scrollHeight;
}
$("#change-cancel").onclick = () => {
  // A radio that has taken its firmware flashes it whatever the app does: cancelling only stops the waiting.
  const steps = (state && state.change && state.change.steps) || [];
  const flashing = steps.some((step) => step.id === "radio" && step.state === "running" && /^Flashing/.test(step.detail || ""));
  if (flashing && !confirm("The radio has its new firmware and goes on flashing it, whatever happens here. " +
    "Cancelling only stops the app waiting for it.\n\nCancel the change anyway?")) return;
  api("/api/cancel", { method: "POST" }).catch((error) => toast(error.message, true));
};
$("#change-dismiss").onclick = () => api("/api/dismiss", { method: "POST" });
$("#change-undo").onclick = () => api("/api/undo", { method: "POST" }).catch((error) => toast(error.message, true));

const tileWords = { ok: "OK", warn: "Check", bad: "Problem", trying: "Trying", lost: "Lost", off: "Off" };

function setTile(id, main, sub, level) {
  const tile = $("#tile-" + id);
  $(".tile-main", tile).textContent = main;
  $(".tile-sub", tile).textContent = sub;
  const indicator = $(".tile-state", tile);
  indicator.className = "tile-state " + level;
  indicator.replaceChildren(el("span", { class: "dot" }), tileWords[level] || "");
}

function renderTiles() {
  const radio = state.radio;
  const radioLink = linkById("radio");
  if (radio.reachable || !radioLink || !["trying", "lost"].includes(radioLink.state)) {
    setTile("radio", radio.reachable ? radio.firmware : "Not answering",
      radio.reachable ? `${radio.version} at ${radio.address} · ${radio.detail}` : radio.detail,
      radio.reachable ? "ok" : "bad");
  } else {
    setTile("radio", linkHeadline(radioLink), `${radioLink.target} · ${linkTries(radioLink)}`, linkLevel(radioLink));
  }
  const sw = state.switch;
  const lastMode = modeById(sw.lastMode);
  setTile("switch", sw.model || "Model not set",
    (sw.driver === "manual" ? "Set by hand" : sw.driver === "hp1700" ? `Web page at ${sw.address}, read over SNMP` :
      `${sw.address}`) + (lastMode ? ` · last set to ${lastMode.title}` : "") +
      (sw.behind ? ": not this mode's VLANs (holding “Run the checks again” on the mode sets them)" : ""),
    sw.driver === "manual" || sw.behind ? "warn" : "ok");
  const computer = state.computer;
  setTile("computer", (computer.addresses || []).join(", ") || "No address",
    computer.adapter + (computer.ok ? "" : (computer.missing || []).length
      ? ` · missing ${computer.missing.join(", ")} (holding “Run the checks again” on the mode sets it)` : " · not as the mode expects"),
    computer.ok ? "ok" : "warn");
  renderInternetTile();
  const fmsLink = linkById("fms");
  if (!state.fms.running && fmsLink && ["trying", "lost"].includes(fmsLink.state)) {
    setTile("fms", linkHeadline(fmsLink), `${state.fms.url} · ${linkTries(fmsLink)}`, linkLevel(fmsLink));
  } else {
    // Galaxia off is how it should be in a mode that does not use it (normal mode).
    const current = modeById(state.mode);
    const unused = !state.fms.running && current && !current.usesFms;
    setTile("fms", state.fms.running ? "Running" : "Not running",
      state.fms.url + (unused ? " · not used in this mode" : ""), state.fms.running || unused ? "ok" : "warn");
  }
}

// ---------------------------------------------------------------- Internet
// The internet through the field devices' Wi-Fi router, on the switch's internet VLAN: on and off here, set up on
// Setup → Internet.
function renderInternetTile() {
  const internet = state.internet || {};
  const toggle = $("#internet-toggle");
  const test = $("#internet-test");
  if (!internet.configured) {
    setTile("internet", "Not set up", "Set up walks through connecting the school's internet cable, one step at a time.", "off");
    toggle.textContent = "Set it up";
    toggle.onclick = internetGuide;
    test.classList.add("hidden");
    return;
  }
  test.classList.remove("hidden");
  const dns = internet.dns || {};
  const who = internet.wifi ? "this computer and the Wi-Fi's phones and tablets" : "this computer and the phones the Network tab allows";
  let sub = internet.on ? `For ${who}, through the Wi-Fi router at ${internet.router}` : `Off for ${who}`;
  if (dns.clients) sub += ` · ${dns.clients} phone(s) asked lately`;
  if (internet.error) sub = internet.error;
  else if (dns.error) sub += " · " + dns.error;
  else if (!internet.on && internet.blocker) sub += " · " + internet.blocker;
  setTile("internet", internet.on ? "On" : "Off", sub, internet.error || dns.error ? "warn" : internet.on ? "ok" : "off");
  toggle.textContent = internet.on ? "Turn off" : "Turn on";
  toggle.disabled = !internet.on && !!internet.blocker;
  toggle.onclick = () => setInternet(!internet.on);
  test.onclick = testInternet;
}

async function setInternet(on) {
  const toggle = $("#internet-toggle");
  toggle.disabled = true;
  try {
    await api("/api/internet", { method: "POST", body: { on } });
    toast(on ? "The internet is on." : "The internet is off.");
  } catch (error) {
    toast(error.message, true);
  } finally {
    toggle.disabled = false;
  }
}

async function internetSteps() {
  try {
    const result = await api("/api/internet/steps");
    modal("Setting up the internet: every step", el("div", {},
      el("p", { class: "muted", style: "margin-top:0" }, "The school's internet goes into the switch on a VLAN of its own, with the Wi-Fi router's WAN port. The router, in router mode on the field's addresses, is the field network's one way out. Robots and driver stations stay on their own VLANs and never reach it."),
      el("ol", { class: "steps-list" }, result.steps.map((step) => el("li", {}, step)))),
    [el("button", { class: "btn", onclick: closeModal }, "Close"),
      el("button", { class: "btn primary", onclick: internetGuide }, "Back to the guide")]);
  } catch (error) {
    toast(error.message, true);
  }
}

// The internet's guide: every stage of connecting the school's internet, in order, each with what the app finds.
// The first stage that is not right says what to do, and the guide looks again by itself every few seconds, so
// plugging a cable in or saving a page on the router turns its line green without a click.
const internetGuideState = { open: false, timer: null, busy: false };

function internetGuide() {
  internetGuideState.open = true;
  modal("Connecting the school's internet", el("p", { class: "muted" }, el("span", { class: "spinner" }), " Asking the switch, the Wi-Fi router and the internet…"), []);
  refreshInternetGuide();
}
const testInternet = internetGuide;

async function internetFix(check, button) {
  button.disabled = true;
  try {
    await api("/api/internet/fix/" + check.fix, { method: "POST" });
  } catch (error) {
    toast(error.message, true);
  }
  refreshInternetGuide();
}

async function refreshInternetGuide() {
  clearTimeout(internetGuideState.timer);
  const showing = () => internetGuideState.open && !$("#modal").classList.contains("hidden") && $("#modal-title").textContent.startsWith("Connecting the school");
  if (!showing() || internetGuideState.busy) return;
  internetGuideState.busy = true;
  let guide, failure;
  try {
    guide = await api("/api/internet/check", { method: "POST" });
  } catch (error) {
    failure = error;
  }
  internetGuideState.busy = false;
  if (!showing()) { internetGuideState.open = false; return; }
  internetGuideState.timer = setTimeout(refreshInternetGuide, 5000);
  if (failure) {
    modal("Connecting the school's internet", el("p", { class: "notice error" }, failure.message), [el("button", { class: "btn", onclick: closeModal }, "Close")]);
    return;
  }
  const next = guide.checks.find((check) => check.state === "fail" || check.fix);
  const done = !guide.checks.some((check) => check.state === "fail" || check.state === "wait") && !next;
  const pills = { ok: ["ok", "OK"], warn: ["warn", "Note"], fail: ["bad", "Problem"], wait: ["", "Later"] };
  const rows = guide.checks.map((check, index) => {
    const isNext = check === next;
    const extra = [];
    if (check.steps && check.steps.length && check.state !== "ok") {
      const list = el("ol", { class: "steps-list", style: "margin-top:8px;font-size:13px" }, check.steps.map((step) => el("li", {}, step)));
      extra.push(isNext ? list : el("details", {}, el("summary", { class: "muted", style: "cursor:pointer;font-size:13px" }, "What to do"), list));
    }
    const actions = [];
    if (check.fix) {
      const button = el("button", { class: "btn small" + (isNext ? " primary" : "") }, check.fixLabel);
      button.onclick = () => internetFix(check, button);
      actions.push(button);
    }
    if (check.link) actions.push(el("a", { class: "btn small ghost", href: check.link, target: "_blank", rel: "noopener" }, check.linkLabel || "Open"));
    if (actions.length) extra.push(el("div", { class: "inline", style: "margin-top:8px" }, ...actions));
    return el("li", { class: "check" + (isNext ? " next" : ""), style: "align-items:start" + (check.state === "wait" ? ";opacity:.55" : "") },
      el("span", { class: "pill " + pills[check.state][0] }, pills[check.state][1]),
      el("div", {},
        el("div", { class: "check-title" }, `${index + 1}. ${check.title}`, isNext ? el("span", { class: "pill warn", style: "margin-left:8px" }, "Do this next") : ""),
        el("div", { class: "muted", style: "font-size:13px" }, check.detail),
        ...extra));
  });
  const note = el("textarea", { readonly: "", rows: "6", style: "width:100%;margin-top:8px;font:inherit;font-size:13px" });
  note.value = guide.note || "";
  const copy = el("button", { class: "btn small", style: "margin-top:6px" }, "Copy");
  copy.onclick = () => { note.select(); document.execCommand("copy"); toast("Copied."); };
  const itNote = el("details", { id: "internet-it-note", style: "margin-top:14px" },
    el("summary", { style: "cursor:pointer;font-weight:600" }, "A note for the school's IT"),
    el("p", { class: "muted", style: "font-size:13px;margin:6px 0 0" }, "Most school networks let a new device on only once their IT knows it. This says what will be plugged in and what it needs, with the router's MAC address once the switch has heard it."),
    note, copy);
  // Looking again must not close what the person opened, or move the page under them.
  const body = $("#modal-body");
  const scroll = body.scrollTop;
  const opened = new Set([...body.querySelectorAll("li.check")].map((row, index) => row.querySelector("details[open]") ? index : -1));
  const noteOpen = !!body.querySelector("#internet-it-note[open]");
  const selecting = document.activeElement && document.activeElement.tagName === "TEXTAREA" && body.contains(document.activeElement);
  if (selecting) return;
  rows.forEach((row, index) => { const details = row.querySelector("details"); if (details && opened.has(index)) details.open = true; });
  itNote.open = noteOpen;
  modal("Connecting the school's internet", el("div", {},
    el("p", { class: "muted", style: "margin-top:0" }, done
      ? "Everything checks out. The Internet tile on the Field tab turns it on and off."
      : "Work down the list: the line marked “Do this next” says what to do. This looks again by itself every few seconds, so a cable going in or a setting saved shows here on its own. Nothing here changes the field network."),
    el("ul", { class: "checks" }, rows),
    itNote),
  [el("button", { class: "btn ghost", onclick: internetSteps }, "Every step, as a list"),
    el("button", { class: "btn", onclick: closeModal }, "Close")]);
  body.scrollTop = scroll;
}

// ---------------------------------------------------------------- Connections
// Shared with the network map, which shows the same links on its things.
const linkIcon = (kind) => icon(iconDrawings[kind] ? kind : "computer");
const linkStates = {
  connected: { label: "Connected", level: "ok" },
  trying: { label: "Trying to connect", level: "trying" },
  lost: { label: "Connection lost", level: "lost" },
  off: { label: "Not watched now", level: "off" },
};

function linkById(id) { return ((state && state.links) || []).find((link) => link.id === id); }
function linkLevel(link) { return (linkStates[link.state] || linkStates.off).level; }
function linkHeadline(link) {
  return link.state === "lost" ? "Lost, trying again" : (linkStates[link.state] || linkStates.off).label;
}

// For how long, as "42 s", "3 min 5 s" or "1 h 12 min".
function duration(since) {
  const seconds = Math.max(0, Math.round((Date.now() - new Date(since).getTime()) / 1000));
  if (seconds < 60) return seconds + " s";
  if (seconds < 3600) return Math.floor(seconds / 60) + " min" + (seconds % 60 ? " " + (seconds % 60) + " s" : "");
  return Math.floor(seconds / 3600) + " h " + Math.floor((seconds % 3600) / 60) + " min";
}

function linkTries(link) {
  const tries = link.attempts ? `${link.attempts} ${link.attempts === 1 ? "try" : "tries"} in ` : "for ";
  return tries + duration(link.since);
}

// linkLine says how it is going, in a sentence.
function linkLine(link) {
  switch (link.state) {
    case "connected":
      return "Connected for " + duration(link.since) + (link.detail ? " · " + link.detail : "");
    case "trying":
      return (link.attempts ? `Trying for ${duration(link.since)}, ${link.attempts} ${link.attempts === 1 ? "try" : "tries"}`
        : `Waiting for ${duration(link.since)}`) + (link.error ? " · " + link.error : "");
    case "lost":
      return `Lost ${duration(link.since)} ago, trying again` + (link.attempts ? ` (${link.attempts} ${link.attempts === 1 ? "try" : "tries"})` : "") +
        (link.error ? " · " + link.error : "");
  }
  return link.error || "";
}

function linkPill(link) {
  return el("span", { class: "link-pill " + linkLevel(link) },
    el("i", { class: "link-pill-dot" }), linkStates[link.state] ? linkStates[link.state].label : link.state);
}

// linkStages draws the steps to connected, the one being waited for pulsing.
function linkStages(link) {
  if (!link.stages || !link.stages.length) return null;
  const parts = [];
  link.stages.forEach((stage, index) => {
    if (index) parts.push(el("span", { class: "link-stage-bar " + (stage.state === "ok" ? "ok" : "") }));
    parts.push(el("span", { class: "link-stage " + stage.state },
      el("i", {}, stage.state === "ok" ? icon("check") : null), stage.name));
  });
  return el("div", { class: "link-stages" }, ...parts);
}

function linkRow(link) {
  const level = linkLevel(link);
  return el("div", { class: "link-row " + level },
    el("div", { class: "link-icon" }, linkIcon(link.kind)),
    el("div", { class: "link-body" },
      el("div", { class: "link-top" },
        el("span", { class: "link-name" }, link.name),
        el("span", { class: "link-target muted" }, [link.target, link.state !== "off" ? link.by : ""]
          .filter(Boolean).join(" · ")),
        linkPill(link)),
      linkStages(link),
      el("div", { class: "link-line" }, linkLine(link))));
}

function renderLinks() {
  const list = (state && state.links) || [];
  const counts = { trying: 0, lost: 0, connected: 0 };
  for (const link of list) if (counts[link.state] !== undefined) counts[link.state]++;
  $("#links-summary").replaceChildren(...[
    counts.lost ? el("span", { class: "link-pill lost" }, el("i", { class: "link-pill-dot" }), counts.lost + " lost") : null,
    counts.trying ? el("span", { class: "link-pill trying" }, el("i", { class: "link-pill-dot" }), counts.trying + " trying") : null,
    el("span", { class: "link-pill ok" }, el("i", { class: "link-pill-dot" }), counts.connected + " connected"),
  ].filter(Boolean));
  $("#links-list").replaceChildren(...list.map(linkRow));
}
// The times count up between updates.
setInterval(() => { if (state && $("#page-field").classList.contains("active")) { renderLinks(); renderTiles(); } }, 1000);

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
      el("div", { class: "recipe-icon" }, recipeIcon(recipe.icon)),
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
      el("button", { class: "icon-btn", title: "Remove", "aria-label": "Remove " + binding.id, onclick: () => removeBinding(binding.id) }, icon("remove")))) :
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
        const channels = (options.channels || []).filter((channel) =>
          (!need.types || need.types.includes(channel.type)) && (!need.safety || channel.safety));
        input = select(channels.map((channel) => ({
          id: JSON.stringify({ device: channel.device, channel: channel.channel, type: channel.type, safety: channel.safety }),
          name: `${channel.deviceName} · ${channel.name} (${channel.type})${channel.online ? "" : ", offline"}`,
        })), (value) => { answers[need.id] = value ? JSON.parse(value) : null; refresh(); },
        channels.length ? null : need.safety ? "No approved device has a safety channel yet" : "No approved device has such an input yet");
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
  modal([recipeIcon(recipe.icon), recipe.title], el("div", {},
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
const switchDrivers = [
  ["hp1700", "HP ProCurve 1700 (set through its web page, checked over SNMP)"],
  ["procurve", "HP ProCurve with a command line (Telnet or SSH)"],
  ["manual", "Another switch, by hand"],
];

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

// The adapters to choose from, each with whether a cable is in it. The chosen one stays on the list while it is not on
// this computer (a USB adapter in another port), so that the list never shows another in its place.
function adapterChoices() {
  const notes = setup.adapterNotes || {};
  const chosen = setup.profile.network_adapter;
  const choices = (setup.adapters || []).map((name) => [name, notes[name] ? `${name} (${notes[name]})` : name]);
  if (chosen && !choices.some(([name]) => name === chosen)) choices.unshift([chosen, chosen + " (not on this computer now)"]);
  return choices;
}

function field(label, input, hint) {
  return el("label", { class: "field" }, el("span", {}, label), input, hint ? el("div", { class: "hint" }, hint) : null);
}

function secret(name, label) {
  const input = el("input", { type: "password", placeholder: setup.secrets[name] ? "•••••••• (set; type to change)" : "Not set" });
  input.onchange = () => { secrets[name] = input.value; };
  return field(label, input);
}

// modeRadioFields edits one mode's field radio: its address, firmware file and checksum. A mode that shares another's
// radio (FMS mode with the driver stations in control shares FMS mode's) only says so, so the same firmware is never
// chosen twice.
function modeRadioFields(id, mode, modes) {
  const radio = mode.radio || (mode.radio = {});
  const owner = mode.radio_from && modes[mode.radio_from];
  const found = (setup.firmware || {})[id];
  if (owner) {
    return [el("div", { class: "notice info" },
      el("strong", {}, "Same radio and firmware as " + owner.title + "."),
      ` ${found ? found : (owner.radio && owner.radio.firmware) || "No firmware file yet"} at ${(owner.radio && owner.radio.address) || "?"}. `,
      "Switching between the two flashes nothing.")];
  }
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
  // The firmware file this mode would flash: the one chosen, or the one found by name in the firmware folder.
  const firmwareText = radio.firmware ? radio.firmware
    : found ? found + " (found in the firmware folder)"
      : "None yet: choose the file you downloaded from Vivid-Hosting";
  return [el("div", { class: "row" },
    field("Radio address", bind(["modes", id, "radio", "address"])),
    field("Firmware version contains", bind(["modes", id, "radio", "version_contains"]))),
  field("Radio firmware", el("div", {}, el("div", { class: "muted", style: "margin-bottom:6px" }, firmwareText), upload),
    radio.team_access_point ? "The ordinary VH-109 radio firmware." : "The VH-109 access point (practice) firmware."),
  field("Firmware checksum", checksum)];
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
    field("Network adapter", bind(["network_adapter"], { choices: adapterChoices() }),
      "The adapter whose cable goes to the switch."),
    secret("key", "Field key for driver stations (optional)")));

  cards.push(el("div", { class: "setup-card" },
    el("h3", {}, "Switch"),
    el("p", { class: "muted" }, setup.profile.switch.driver === "hp1700"
      ? "An HP ProCurve 1700: it has only a web page, so a mode change shows the clicks to make on it, and the app reads the switch over SNMP (on from the factory) to show its ports and to go on once the VLANs match. The field network is VLAN 1, the only VLAN the switch's own address can be in."
      : "An HP ProCurve with a command line: the app can set its VLANs over Telnet (on by default) or SSH. Press Identify to read the exact model from the switch."),
    el("div", { class: "row" },
      field("Driver", bind(["switch", "driver"], { choices: switchDrivers, rerender: true })),
      setup.profile.switch.driver === "procurve"
        ? field("Protocol", bind(["switch", "protocol"], { choices: [["telnet", "Telnet"], ["ssh", "SSH"]] }))
        : setup.profile.switch.driver === "hp1700"
          ? field("SNMP read community", bind(["switch", "community"], { placeholder: "public" }))
          : null),
    el("div", { class: "row" },
      field("Address", bind(["switch", "address"], { placeholder: "10.0.100.3" })),
      setup.profile.switch.driver === "procurve" ? field("Username", bind(["switch", "username"], { placeholder: "manager (often empty)" })) : null),
    setup.profile.switch.driver === "procurve"
      ? el("div", { class: "row" }, secret("switchPassword", "Password"), secret("switchEnable", "Enable password"))
      : setup.profile.switch.driver === "hp1700"
        ? el("div", { class: "row" }, secret("switchPassword", "Web page password (empty from the factory)")) : null,
    field("Model", bind(["switch", "model"])),
    el("div", { class: "inline" },
      el("button", { class: "btn", onclick: identifySwitch }, "Identify the switch"),
      el("span", { class: "muted", id: "identify-result" }))));

  const portRoles = Object.keys(sw.ports || {}).sort((a, b) => (sw.ports[a] || 0) - (sw.ports[b] || 0));
  cards.push(el("div", { class: "setup-card wide" },
    el("h3", {}, "Switch ports"),
    el("p", { class: "muted" }, "Which port each thing is plugged into. The table below is the cabling as saved, and the VLANs each mode puts each port in."),
    el("div", { class: "ports" }, portRoles.map((role) => field(portRoleName(role), bind(["switch", "ports", role], { type: "number" })))),
    wiringTable(setup.wiring)));

  for (const [id, mode] of Object.entries(modes)) {
    cards.push(el("div", { class: "setup-card third" },
      el("h3", {}, mode.title),
      el("p", { class: "muted" }, mode.description),
      el("p", { class: "muted" }, "Its radio, firmware and Wi-Fi are on the ",
        el("a", { href: "#radio", onclick: () => showTab("radio") }, "Radio tab"), "."),
      el("div", { class: "row" },
        field("Galaxia FMS", bind(["modes", id, "fms"], { choices: [["start", "Start it"], ["stop", "Stop it"], ["leave", "Leave it"]] })),
        field("This computer", bind(["modes", id, "address", "kind"], { choices: [["static", "Static address"], ["dhcp", "DHCP"], ["leave", "Leave it"]] })))));
  }

  const internet = profile.internet || (profile.internet = {});
  const wifiBox = el("input", { type: "checkbox" });
  wifiBox.checked = !!internet.wifi;
  wifiBox.onchange = () => { internet.wifi = wifiBox.checked; };
  cards.push(el("div", { class: "setup-card" },
    el("h3", {}, "Internet"),
    el("p", { class: "muted" }, "The venue's internet cable goes into the switch on a VLAN of its own, with the field Wi-Fi router's WAN port. The router, in router mode on the field's addresses, gives this computer and the Wi-Fi's phones the internet while it is on (the Internet tile on the Field tab). Leave the router's address empty for no internet."),
    el("div", { class: "row" },
      field("Wi-Fi router's address", bind(["internet", "router"], { placeholder: "10.0.100.9" }), "Its LAN address on the field network."),
      field("Internet VLAN", bind(["internet", "vlan"], { type: "number", placeholder: "900" }))),
    el("div", { class: "row" },
      field("Venue's cable on port", bind(["internet", "uplink_port"], { type: "number", placeholder: "23" })),
      field("Router's WAN on port", bind(["internet", "router_port"], { type: "number", placeholder: "22" }))),
    el("label", { class: "check-box" }, wifiBox, "Phones and tablets on the Wi-Fi get the internet too (each can be changed on the Network tab)"),
    el("div", { class: "inline" },
      el("button", { class: "btn", onclick: async () => { try { await saveSetup(true); } catch (error) { return; } internetGuide(); } }, "Connect the internet, step by step"),
      el("button", { class: "btn", onclick: internetSteps }, "Every step, as a list"))));

  cards.push(el("div", { class: "setup-card" },
    el("h3", {}, "Galaxia FMS"),
    el("p", { class: "muted" }, "Where the FMS program is, for starting it in FMS mode."),
    field("Program", bind(["fms", "exe"])),
    field("Web address here", bind(["fms", "url"])),
    field("Web address for driver stations", bind(["fms", "driver_station_url"])),
    secret("fmsToken", "Admin API token (only once Galaxia logins are on)")));

  $("#setup").replaceChildren(...cards);
  if (window.renderRadioTab) window.renderRadioTab();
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
    renderScreens(setup.profile);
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
$("#setup-guide").onclick = () => guide(0);

// ---------------------------------------------------------------- Screens on the field Wi-Fi
// Galaxia's displays need no login, and the field devices' Wi-Fi is on the FMS's network in every mode, so a TV or
// laptop that joins it opens them at Galaxia's field address. The audience display is on black there rather than
// the chroma-key green it has for a video overlay. Galaxia's Setup → Display Configuration page offers the same list.
const wifiScreens = [
  ["Audience display", "The match timer, live score and results, for a TV or projector.", "/displays/audience?background=%23000"],
  ["Any screen", "Shows its number until you choose what it shows on Galaxia's Setup → Display Configuration, so a TV is set up once.", "/display"],
  ["Field monitor", "Each station's driver station, radio and robot.", "/displays/field_monitor"],
  ["Queueing", "The next matches, for the queue.", "/displays/queueing"],
  ["Standings", "The rankings.", "/displays/rankings"],
  ["Bracket", "The playoff bracket.", "/displays/bracket"],
  ["Head referee", "On a tablet: every foul and who called it, the score to review, cards, and Commit & Post.", "/panels/referee"],
  ["Line referee", "On each referee's phone: big foul buttons, the referee's name on each call, and a Done button.", "/panels/referee?hr=false"],
  ["Phones and tablets", "Galaxia's home page: scoring and referee panels and every display.", "/"],
];

function qrButton(url, onclick) {
  const qr = qrcode(0, "M");
  qr.addData(url);
  qr.make();
  return el("button", { class: "screen-qr", title: "Show larger", onclick, html: qr.createSvgTag({ cellSize: 4, margin: 2, scalable: true }) });
}

function renderScreens(profile) {
  const base = ((profile && profile.fms && profile.fms.driver_station_url) || "http://10.0.100.5:8080").replace(/\/+$/, "");
  const ssid = "galaxia-devices", password = "galaxia-field";
  $("#screens-how").replaceChildren("Join the Wi-Fi ", el("strong", {}, ssid), " (password ", el("strong", {}, password),
    ") on the TV, laptop or phone, then scan a code or type the address. Displays need no login; referee and " +
    "scoring panels ask for one if Galaxia has logins. The Wi-Fi router on port " +
    ((profile && profile.switch && profile.switch.ports && profile.switch.ports.devices) || 9) +
    " must be in access point mode, or in router mode only as Setup → Internet sets it up (its LAN on the field's own addresses).");
  $("#screens-list").replaceChildren(...wifiScreens.map(([name, detail, path]) => {
    const url = base + path;
    const big = () => modal(name, el("div", { class: "screen-big" }, qrButton(url),
      el("a", { href: url, target: "_blank", rel: "noopener" }, url),
      el("p", { class: "muted" }, "On the Wi-Fi " + ssid + ", password " + password + ".")));
    return el("div", { class: "screen" }, qrButton(url, big),
      el("div", {}, el("div", { class: "screen-name" }, name), el("div", { class: "screen-detail muted" }, detail),
        el("a", { class: "screen-url", href: url, target: "_blank", rel: "noopener" }, url)));
  }));
}

// fieldAddress is this computer's address on the field network, from FMS mode's static address.
function fieldAddress(profile) {
  const fms = profile && profile.modes && profile.modes.fms;
  return (fms && fms.address && fms.address.kind === "static" && fms.address.ip) || "10.0.100.5";
}

// ---------------------------------------------------------------- First-run guide
// Walks through what the field needs once: the adapter, the switch, the radio's password, the firmware, the field
// devices' Wi-Fi, the firewall and Galaxia's admin password. Each page saves as it goes; Setup has all of it later.
async function guide(step = 0) {
  await loadSetup();
  if (!setup) return;
  const profile = setup.profile;
  // A new computer: the default name is a guess, and with one cable plugged in there is only one it can be.
  if (step === 0 && setup.suggestedAdapter && !(setup.adapters || []).includes(profile.network_adapter)) {
    profile.network_adapter = setup.suggestedAdapter;
  }
  const pages = [
    () => ["Welcome to Galaxia Field", el("div", {},
      el("p", {}, "A few questions, once, and the field can switch modes with one press. Everything here is also on Setup later."),
      field("Field name", bind(["field_name"])),
      field("Network adapter to the switch", bind(["network_adapter"], { choices: adapterChoices() }),
        "This computer gets " + fieldAddress(profile) + " on it in every mode."))],
    () => ["The switch", el("div", {},
      el("p", { class: "muted" }, "Your switch is an HP ProCurve 1700-24. It has a web page and no command line, " +
        "so a mode change sets the VLANs by filling in that page itself, then checks them over SNMP. If the page " +
        "cannot be reached, it lists the clicks to make there instead. Its address from the factory is " +
        "192.168.2.10; set it to 10.0.100.3 on its page (System, IP Address) so it is on the field network. " +
        "Keep SNMP on (it is from the factory)."),
      field("Which switch", bind(["switch", "driver"], { choices: switchDrivers })),
      el("div", { class: "row" },
        field("Address", bind(["switch", "address"], { placeholder: "10.0.100.3" })),
        field("SNMP read community", bind(["switch", "community"], { placeholder: "public" }))),
      el("div", { class: "inline" }, el("button", { class: "btn", onclick: identifySwitch }, "Identify the switch"),
        el("span", { class: "muted", id: "identify-result" })))],
    () => ["Cables", el("div", {},
      el("p", {}, "Plug each thing into its switch port. The app sets the VLANs on these ports with each mode " +
        "change; the ports themselves stay the same in every mode."),
      wiringTable(setup.wiring),
      el("p", { class: "muted" }, "Different ports? Change them on Setup → Switch ports, then this table follows."))],
    () => ["The radio", el("div", {},
      el("p", { class: "muted" }, "Your robot's team number and the 6 GHz Wi-Fi key its radio joins the field with " +
        "(8 to 16 letters and digits). The Radio tab programs the robot radio with them and has the steps for each mode."),
      el("div", { class: "row" },
        field("Team number", bind(["robot_radio", "team_number"], { type: "number" })),
        field("6 GHz Wi-Fi key", bind(["robot_radio", "wpa_key_6ghz"]))),
      el("p", { class: "muted" }, "The field VH-109's API password, if you set one on it. Leave it empty if you did not."),
      secret("radioPassword", "Field radio password"),
      el("p", { class: "muted" }, "Firmware: put both .img.enc files from Vivid-Hosting in the firmware folder " +
        "beside this app. The checksums of the current releases are built in."),
      el("ul", {}, ((state && state.modes) || []).map((mode) =>
        el("li", {}, mode.title + ": ", mode.blocker ? el("span", { class: "pill bad" }, mode.blocker)
          : el("span", { class: "pill ok" }, "ready")))))],
    () => ["Field devices and phones", el("div", {},
      profile.internet && profile.internet.router
        ? el("p", {}, "The Wi-Fi router is set up for the internet (Setup → Internet has its steps): in router " +
          "mode, one of its LAN ports into switch port " + devicesPort(profile) + " and its WAN port into switch port " +
          (profile.internet.router_port || 22) + ". Its network stays ", el("strong", {}, "galaxia-devices"),
          " with the password ", el("strong", {}, "galaxia-field"), ".")
        : el("p", {}, "Plug one of the LAN ports of a 2.4 GHz Wi-Fi router, set to access point mode, into switch port " +
          devicesPort(profile) + ". Name its network ",
          el("strong", {}, "galaxia-devices"), " with the password ", el("strong", {}, "galaxia-field"),
          ", and let it hand out 10.0.100.100 to 10.0.100.199."),
      el("p", { class: "muted" }, "ESP32s and Raspberry Pis running the code in field-devices/ join it as they " +
        "are, and phones and tablets on it open Galaxia at " +
        ((profile.fms && profile.fms.driver_station_url) || "http://10.0.100.5:8080") + "."))],
    () => ["Firewall", el("div", {},
      el("p", { class: "muted" }, "Driver stations, field devices and phones reach this computer through Windows' " +
        "firewall. This adds the rules they need."),
      el("button", { class: "btn primary", onclick: async () => {
        try { await api("/api/fix/fms/firewall", { method: "POST" }); toast("The firewall is open for the field."); }
        catch (error) { toast(error.message, true); }
      } }, "Open the firewall for the field"))],
    () => ["Only the admin starts matches", el("div", {},
      el("p", {}, "With an admin password on Galaxia, only the admin login can start a match: phones, tablets, " +
        "scorers and referees cannot."),
      state && state.fms.running
        ? el("button", { class: "btn primary", onclick: () => lockFms(() => guide(6)) }, "Set Galaxia's admin password")
        : el("p", { class: "muted" }, "Galaxia is not running now. Set it later: the Check on FMS mode offers it."))],
  ];
  const [title, body] = pages[step]();
  // A save the field app refuses (a team number or Wi-Fi password it does not take) keeps the guide on this page and
  // says why here: Setup's own notice is behind the guide.
  const save = async () => {
    try { await saveSetup(true); } catch (error) { toast(error.message, true); throw error; }
  };
  const buttons = [];
  if (step > 0) buttons.push(el("button", { class: "btn", onclick: async () => { await save().then(() => guide(step - 1), () => {}); } }, "Back"));
  if (step < pages.length - 1) {
    buttons.push(el("button", { class: "btn primary", onclick: async () => { await save().then(() => guide(step + 1), () => {}); } }, "Next"));
  } else {
    buttons.push(el("button", { class: "btn primary", onclick: async () => {
      profile.setup_done = true;
      try { await save(); } catch (error) { profile.setup_done = false; return; }
      closeModal();
      toast("All set. Hold a mode's button to switch.");
    } }, "Finish"));
  }
  modal(`${title}  (${step + 1} of ${pages.length})`, body, buttons);
}

connect();
if (location.hash) showTab(location.hash.slice(1));
renderScreens(null);
api("/api/profile").then((profile) => {
  renderScreens(profile.profile);
  if (!profile.profile.setup_done) setTimeout(() => guide(0), 600);
}).catch(() => {});
setInterval(() => { if (state && state.change && state.change.state === "running") renderChange(); }, 1000);

"use strict";
// The stop panel: two big buttons that act at once, on the first touch.
const routes = {
  fms: "Through Galaxia FMS",
  "driver-station": "Driver Station space bar",
  none: "Not linked",
};

// What a press says stays a few seconds; then each button says again what it does now.
const pressedAt = { estop: 0, astop: 0 };
const pressShownMs = 5000;

async function press(kind) {
  pressedAt[kind] = Date.now();
  const button = document.getElementById(kind);
  button.classList.remove("fired");
  void button.offsetWidth;
  button.classList.add("fired");
  button.blur();
  try {
    const response = await fetch("/api/stop", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ kind }) });
    const data = await response.json();
    document.getElementById(kind + "-sub").textContent = response.ok ? "Sent: " + routes[data.route] : data.error;
  } catch (error) {
    document.getElementById(kind + "-sub").textContent = "The app is not answering";
  }
  refresh();
}
for (const kind of ["estop", "astop"]) {
  document.getElementById(kind).addEventListener("pointerdown", () => press(kind));
}

// The app presses the space bar for the Driver Station while this window has the keyboard. That key must press nothing here.
for (const type of ["keydown", "keyup"]) {
  window.addEventListener(type, (event) => { if (event.code === "Space") event.preventDefault(); });
}

// The space bar reaches a robot only through the Driver Station of this computer.
function dsClosed(data) {
  return ((data.ready && data.ready.checks) || []).some((check) => check.id === "driver-station" && check.state === "fail");
}

async function refresh() {
  try {
    const data = await (await fetch("/api/panel")).json();
    const station = document.getElementById("station");
    station.textContent = data.station;
    station.style.setProperty("--c", data.station.startsWith("R") ? "var(--alliance-red)" : "var(--alliance-blue)");
    const route = document.getElementById("route");
    route.className = "route " + data.panel.route;
    document.getElementById("astop").disabled = data.panel.route !== "fms";
    document.getElementById("estop").disabled = data.panel.route === "none";
    const field = data.field && data.field.found && data.field.state;
    const mode = field && (field.modes || []).find((m) => m.id === field.mode);
    // In a match with the FMS the Driver Station ignores its keys. Until Galaxia has these stops, only the field's own work there.
    const byKey = data.panel.route === "driver-station";
    const unlinked = byKey && !!mode && mode.usesFms && !mode.driverStationsInControl;
    if (unlinked) route.className = "route none";
    document.getElementById("route-text").textContent = !unlinked ? routes[data.panel.route]
      : data.panel.connected && data.panel.approved ? "Galaxia has not bound " + data.station + " yet" : "Not linked to Galaxia";
    // What a press did, as Galaxia sees the robot, stays on its button until it is old.
    const pressed = data.pressed;
    for (const kind of ["estop", "astop"]) {
      const result = pressed && pressed.kind === kind ? pressed : null;
      const button = document.getElementById(kind);
      for (const state of ["stopped", "moving", "unknown"]) button.classList.toggle(state, !!result && result.state === state);
      if (result) {
        pressedAt[kind] = Date.now() - pressShownMs + 1000;
        document.getElementById(kind + "-sub").textContent = result.text;
      }
    }
    // Without the FMS there is no autonomous period to stop, and a button that never works is only in the way.
    document.querySelector(".buttons").classList.toggle("alone", !!mode && !mode.usesFms);
    const recent = (kind) => Date.now() - pressedAt[kind] < pressShownMs;
    if (!recent("astop")) {
      document.getElementById("astop-sub").textContent = data.panel.route === "fms" ? "Stop autonomous"
        : mode && !mode.usesFms ? "Not in normal mode"
        : mode && mode.driverStationsInControl ? "Not while the driver stations are in control"
        : data.panel.fmsUrl ? "Waiting for the link to Galaxia" : "Needs FMS mode";
    }
    if (!recent("estop")) {
      document.getElementById("estop-sub").textContent = data.panel.route === "none" ? "No stop is linked"
        : data.panel.route === "fms" ? "Stop the robot"
        : unlinked ? "May stop nothing in a match: use the field's E-stop"
        : dsClosed(data) ? "Stops nothing: the Driver Station is not open"
        : mode ? "Only the robot this computer drives" : "Only outside a match with the FMS";
    }
    // The first thing that keeps this computer from driving, in the place of the field's name until it is right.
    const checks = (data.ready && data.ready.checks) || [];
    const next = checks.find((check) => check.id === data.ready.next);
    const outside = mode && !mode.usesFms; // What Galaxia cannot do comes before what this computer still needs.
    document.getElementById("field").textContent = (outside ? `${mode.title}: Galaxia cannot stop a robot here.${next ? ` Next: ${next.title}` : ""}`
      : next ? `Next: ${next.title}. ${next.detail}`
      : mode ? `${field.fieldName} · ${mode.title}` : "Field app not found");
    showHealth(field, data.station);
  } catch (error) {
    document.getElementById("route-text").textContent = "App closed";
  }
}
refresh();
setInterval(refresh, 500);

// The station's links, beside the stops: from Galaxia in the FMS modes, from the field radio in normal mode.
function showHealth(field, stationId) {
  const items = [];
  const item = (level, text) => items.push(`<span class="item ${level}"><span class="dot"></span>${text}</span>`);
  const mode = field && (field.modes || []).find((m) => m.id === field.mode);
  // With the driver stations in control Galaxia turns them away on purpose, so its health would only say that
  // nothing is linked: the Driver Station itself shows this robot's link.
  const dsInControl = !!(mode && mode.driverStationsInControl);
  const health = !dsInControl && field && (field.health || []).find((station) => station.station === stationId);
  if (dsInControl) {
    item("ok", "Driver stations in control: the Driver Station shows the robot's link");
    if (field.radio && field.radio.reachable) {
      item(field.radio.linked > 0 ? "ok" : "warn", field.radio.linked + " robot(s) on the field radio");
    }
  } else if (health && !health.team) {
    // Nothing can link before Galaxia has a team here: say that, not that the DS, radio and robot are missing.
    item("warn", "No team in " + stationId + " in Galaxia's match");
  } else if (health) {
    item("ok", "Team " + health.team);
    item(health.driverStation ? "ok" : "warn", health.driverStation ? "DS linked" : "DS not on the FMS");
    item(health.radioLinked ? "ok" : "bad", health.radioLinked ? "Radio" : "No radio");
    item(health.robotLinked ? "ok" : "bad", health.robotLinked ? "Robot" : "No robot");
    if (health.robotLinked) {
      // 0 V is no reading (neither the Driver Station nor the robot gave one), not a flat battery.
      if (health.battery > 0) {
        item(health.battery >= 12 ? "ok" : health.battery >= 11 ? "warn" : "bad", health.battery.toFixed(1) + " V");
      } else {
        item("warn", "No battery reading");
      }
      item(health.tripTimeMs <= 20 ? "ok" : "warn", health.tripTimeMs + " ms");
      item(health.missedPackets === 0 ? "ok" : "warn", health.missedPackets + " lost");
    }
    if (health.eStop) item("bad", "E-stopped");
    if (health.aStop) item("warn", "A-stopped");
  } else if (field && field.radio && field.radio.reachable) {
    item(field.radio.linked > 0 ? "ok" : "bad", field.radio.linked > 0 ? "Robot linked to the field radio" : "No robot on the field radio");
  }
  document.getElementById("health").innerHTML = items.join("");
}

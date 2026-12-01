"use strict";
// The stop panel: two big buttons that act at once, on the first touch.
const routes = {
  fms: "Through Galaxia FMS",
  "driver-station": "Driver Station space bar",
  none: "Not linked",
};

async function press(kind) {
  const button = document.getElementById(kind);
  button.classList.remove("fired");
  void button.offsetWidth;
  button.classList.add("fired");
  try {
    const response = await fetch("/api/stop", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ kind }) });
    const data = await response.json();
    document.getElementById(kind + "-sub").textContent = response.ok ? "Sent: " + routes[data.route] : data.error;
  } catch (error) {
    document.getElementById(kind + "-sub").textContent = "The app is not answering";
  }
  setTimeout(refresh, 300);
}
for (const kind of ["estop", "astop"]) {
  document.getElementById(kind).addEventListener("pointerdown", () => press(kind));
}

async function refresh() {
  try {
    const data = await (await fetch("/api/panel")).json();
    const station = document.getElementById("station");
    station.textContent = data.station;
    station.style.setProperty("--c", data.station.startsWith("R") ? "#ef4444" : "#3b82f6");
    const route = document.getElementById("route");
    route.className = "route " + data.panel.route;
    document.getElementById("route-text").textContent = routes[data.panel.route];
    document.getElementById("astop").disabled = data.panel.route !== "fms";
    document.getElementById("estop").disabled = data.panel.route === "none";
    if (data.panel.route !== "fms") document.getElementById("astop-sub").textContent = "Needs FMS mode";
    const field = data.field && data.field.state;
    const mode = field && (field.modes || []).find((m) => m.id === field.mode);
    document.getElementById("field").textContent = mode ? `${field.fieldName} · ${mode.title}` : "Field app not found";
  } catch (error) {
    document.getElementById("route-text").textContent = "App closed";
  }
}
refresh();
setInterval(refresh, 1000);

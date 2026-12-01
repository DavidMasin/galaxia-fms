// A phone or tablet as a field element. It is a Galaxia device over the device WebSocket: it remembers its own id
// and token in the browser, waits to be approved on Setup → Devices, and then sends its inputs. Its manifest says
// sdk "galaxia-phone", so the FMS never lets it start a match.
"use strict";

const storage = {
  get(key, fallback) { try { return localStorage.getItem(key) || fallback; } catch (e) { return fallback; } },
  set(key, value) { try { localStorage.setItem(key, value); } catch (e) { /* private window */ } },
};

function randomHex(bytes) {
  const values = new Uint8Array(bytes);
  crypto.getRandomValues(values);
  return Array.from(values, (v) => v.toString(16).padStart(2, "0")).join("");
}

const deviceId = storage.get("galaxiaElementId", "phone-" + randomHex(3));
const token = storage.get("galaxiaElementToken", randomHex(16));
storage.set("galaxiaElementId", deviceId);
storage.set("galaxiaElementToken", token);
let name = storage.get("galaxiaElementName", "Phone " + deviceId.slice(6));

const $ = (id) => document.getElementById(id);
$("deviceId").textContent = deviceId;
$("name").textContent = name;

function manifest() {
  return {
    proto: 1, id: deviceId, name, fw: "1.0", sdk: "galaxia-phone", board: navigator.platform || "browser",
    channels: [
      { id: "count", dir: "in", type: "counter", name: "+1 button" },
      { id: "button", dir: "in", type: "digital", name: "Hold button" },
      { id: "light", dir: "out", type: "digital", name: "Light" },
    ],
  };
}

let socket = null;
let approved = false;
let total = 0;
let held = false;

function setStatus(text, level) {
  const node = $("status");
  node.textContent = text;
  node.className = "status " + (level || "");
  for (const id of ["count", "hold"]) $(id).classList.toggle("disabled", !approved);
}

function send(message) {
  if (socket && socket.readyState === WebSocket.OPEN) socket.send(JSON.stringify(message));
}

function connect() {
  const scheme = location.protocol === "https:" ? "wss" : "ws";
  socket = new WebSocket(`${scheme}://${location.host}/api/v1/devices/ws`);
  socket.onopen = () => send({ type: "hello", id: deviceId, token, manifest: manifest() });
  socket.onmessage = (event) => {
    const message = JSON.parse(event.data);
    switch (message.type) {
      case "welcome":
        approved = !!message.approved;
        if (approved) {
          setStatus("Ready", "ok");
          send({ type: "in", ch: "count", v: total });
          send({ type: "in", ch: "button", v: held ? 1 : 0 });
        } else {
          setStatus("Waiting for approval: Setup → Devices on the FMS", "wait");
        }
        break;
      case "out":
        if (message.ch === "light") $("light").classList.toggle("on", !!message.v);
        break;
      case "cmd":
        if (message.do === "identify") identify();
        break;
      case "field":
        showField(message);
        break;
    }
  };
  socket.onclose = (event) => {
    approved = false;
    // 1012: approved, blocked or given a new token; connect again at once.
    const delay = event.code === 1012 ? 200 : 2000;
    setStatus(event.code === 1008 ? "Refused: " + (event.reason || "ask the FMS operator") : "Reconnecting…",
      event.code === 1008 ? "bad" : "wait");
    setTimeout(connect, delay);
  };
}

function showField(state) {
  const seconds = Math.max(0, Math.ceil(state.phase_remaining ?? state.match_remaining ?? 0));
  $("matchTime").textContent = state.phase ? `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, "0")}` : "–";
  $("matchPhase").textContent = state.phase || state.state || "";
}

function identify() {
  let flashes = 0;
  const timer = setInterval(() => {
    document.body.style.background = flashes % 2 ? "" : "#f8fafc";
    if (++flashes > 9) { clearInterval(timer); document.body.style.background = ""; }
  }, 250);
  if (navigator.vibrate) navigator.vibrate([200, 100, 200]);
}

$("count").addEventListener("pointerdown", () => {
  if (!approved) return;
  total++;
  $("total").textContent = total;
  send({ type: "in", ch: "count", v: total });
  if (navigator.vibrate) navigator.vibrate(30);
});

const hold = $("hold");
function setHeld(value) {
  if (!approved || held === value) return;
  held = value;
  hold.classList.toggle("on", held);
  send({ type: "in", ch: "button", v: held ? 1 : 0 });
}
hold.addEventListener("pointerdown", (event) => { hold.setPointerCapture(event.pointerId); setHeld(true); });
for (const type of ["pointerup", "pointercancel"]) hold.addEventListener(type, () => setHeld(false));

$("rename").onclick = () => {
  const answer = prompt("Name this element (shown on the FMS's Devices page)", name);
  if (!answer) return;
  name = answer.trim().slice(0, 60);
  storage.set("galaxiaElementName", name);
  $("name").textContent = name;
  if (socket) socket.close(); // Reconnects with the new name in its manifest.
};

setStatus("Connecting…");
connect();

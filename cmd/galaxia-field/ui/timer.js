"use strict";
// The practice timer: the field app keeps one shared timer; every page showing it counts down from the same start.
const $ = (id) => document.getElementById(id);
let games = [];
let state = null;
let offset = 0; // Server time minus this browser's time, in ms.
let lastPhase = null;
const fieldKey = new URLSearchParams(location.search).get("key") || "";

async function call(method, body) {
  const headers = { "Content-Type": "application/json" };
  if (fieldKey) headers["X-Field-Key"] = fieldKey;
  const response = await fetch("/api/timer", { method, headers, body: body && JSON.stringify(body) });
  const data = await response.json();
  if (response.status === 403) {
    // The field has a key and this page was opened without it (or with an old one): the driver station app's
    // "Practice timer" link carries it.
    throw new Error("This field has a key. Open the timer from the driver station app's \u201cPractice timer\u201d link, " +
      "or on the field computer itself.");
  }
  if (!response.ok) throw new Error(data.error || response.statusText);
  if (data.now) offset = new Date(data.now) - Date.now();
  return data;
}

function game() { return games.find((g) => g.id === (state && state.game)) || games[0]; }

function elapsed() {
  if (!state) return 0;
  if (!state.running) return state.paused;
  return (Date.now() + offset - new Date(state.startedAt)) / 1000;
}

function format(seconds) {
  const s = Math.max(0, Math.ceil(seconds));
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`;
}

let audio = null;
function play(name) {
  if (!name || !$("sound").checked) return;
  const sound = new Audio(`/audio/${name}.wav`);
  sound.play().catch(() => beep());
}
// unlockAudio lets this page play sounds later: browsers only allow it after a click. It makes no sound.
function unlockAudio() {
  try {
    audio = audio || new AudioContext();
    audio.resume();
  } catch (error) { /* no audio */ }
}
function beep() {
  try {
    audio = audio || new AudioContext();
    const oscillator = audio.createOscillator();
    const gain = audio.createGain();
    oscillator.frequency.value = 880;
    gain.gain.setValueAtTime(0.25, audio.currentTime);
    gain.gain.exponentialRampToValueAtTime(0.001, audio.currentTime + 0.6);
    oscillator.connect(gain).connect(audio.destination);
    oscillator.start();
    oscillator.stop(audio.currentTime + 0.6);
  } catch (error) { /* no audio */ }
}

function renderPhases(g) {
  const total = g.phases.reduce((sum, p) => sum + p.duration, 0);
  $("phases").replaceChildren(...g.phases.map((p) => {
    const bar = document.createElement("div");
    bar.style.flex = String(p.duration / total);
    bar.title = `${p.name}, ${p.duration} s`;
    bar.append(document.createElement("i"));
    return bar;
  }));
}

function tick() {
  const g = game();
  if (!g) return;
  const t = elapsed();
  let start = 0, index = -1;
  for (let i = 0; i < g.phases.length; i++) {
    if (t < start + g.phases[i].duration) { index = i; break; }
    start += g.phases[i].duration;
  }
  const total = g.phases.reduce((sum, p) => sum + p.duration, 0);
  const finished = t >= total && t > 0;
  const bars = $("phases").children;
  let s = 0;
  g.phases.forEach((p, i) => {
    const fill = Math.min(1, Math.max(0, (t - s) / p.duration));
    if (bars[i]) bars[i].firstChild.style.width = fill * 100 + "%";
    s += p.duration;
  });
  const clock = $("clock");
  if (finished) {
    $("phase").textContent = "Match over";
    $("time").textContent = "0:00";
    clock.className = "clock over";
  } else if (!state || (!state.running && state.paused === 0)) {
    $("phase").textContent = "Ready: " + g.name;
    $("time").textContent = format(g.phases[0].duration);
    clock.className = "clock";
  } else {
    const phase = g.phases[index];
    $("phase").textContent = phase.name + (state.running ? "" : " (paused)");
    $("time").textContent = format(start + phase.duration - t);
    clock.className = "clock " + phase.robots;
  }
  $("match").textContent = state && (state.running || state.paused) ? `Match ${format(total - t)} left` : `${format(total)} match`;

  // Sounds: a phase's start sound as it begins, the previous phase's end sound as it ends. A page that opens, or
  // sees a resume, partway into a phase stays quiet until the next one.
  if (state && state.running) {
    const joinedLate = lastPhase === null && t - start > 1.5;
    // The match's end is the last phase ending (index goes to -1), so its end sound plays here once.
    if (index !== lastPhase && !joinedLate) {
      if (lastPhase !== null && lastPhase >= 0 && g.phases[lastPhase]) play(g.phases[lastPhase].endSound);
      if (index >= 0) play(g.phases[index].startSound);
    }
  }
  lastPhase = state && state.running ? index : null;
  $("start").textContent = state && !state.running && state.paused > 0 && !finished ? "Resume" : "Start";
  $("start").disabled = !!(state && state.running) || finished;
  $("pause").disabled = !(state && state.running);
}

async function refresh() {
  try {
    const data = await call("GET");
    games = data.games;
    const changed = !state || state.revision !== data.state.revision;
    state = data.state;
    if (changed) {
      const select = $("game");
      if (!select.options.length) {
        for (const g of games) select.append(new Option(g.name, g.id));
      }
      select.value = game().id;
      renderPhases(game());
    }
  } catch (error) { /* the field app is restarting */ }
}

async function act(action, gameId) {
  try {
    const data = await call("POST", { action, game: gameId });
    state = data.state;
    renderPhases(game());
    tick();
  } catch (error) {
    alert(error.message);
  }
}
$("start").onclick = () => { unlockAudio(); act("start"); };
$("pause").onclick = () => act("pause");
$("reset").onclick = () => act("reset");
$("game").onchange = () => act("game", $("game").value);

refresh().then(tick);
setInterval(refresh, 700);
setInterval(tick, 100);

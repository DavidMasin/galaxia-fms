// The page: what to show, how to get it to run, and what is missing. The drawing is scene.js.
import * as made from "./example.js";
import { ownRobot, Scene } from "./scene.js";

const $ = id => document.getElementById(id);
const STATE_MS = 80, STATUS_MS = 1500;

let status = null, state = null, stateAt = 0, example = null, naming = null, shownGame = "", said = "";
const scene = new Scene($("view"), id => {
  if (!naming) return;
  send("/field3d/name", { id, team: naming }).catch(problem => { said = problem.message; });
  naming = null;
  showNames();
});

async function get(address) {
  const answer = await fetch(address, { cache: "no-store", signal: AbortSignal.timeout(4000) });
  if (!answer.ok) throw new Error(String(answer.status));
  return answer.json();
}

async function send(address, what) {
  const answer = await fetch(address, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(what), signal: AbortSignal.timeout(8000) });
  if (!answer.ok) throw new Error((await answer.text()).trim() || `It was refused (${answer.status}).`);
  return answer.json();
}

async function change(what) {
  said = "";
  try { status = await send("/field3d/do", what); } catch (problem) { said = problem.message; }
  state = null;
  show();
}

// Again and again, never twice at a time.
function repeat(work, pause) {
  const again = async () => {
    try { await work(); } catch (problem) { console.warn(problem); }
    setTimeout(again, pause);
  };
  again();
}

repeat(async () => {
  try { status = await get("/field3d/status.json"); } catch { status = null; }
  show();
}, STATUS_MS);

repeat(async () => {
  if (example || document.hidden || !status || !wanted()) return;
  try {
    const now = await get("/field3d/state");
    // Another game, drawing or recording starts the program anew, with a field of its own.
    const key = JSON.stringify([status.game, status.recording, now.cameras.map(camera => camera.name), now.began]);
    if (key !== shownGame) {
      await setGame(await get("/field3d/game.json"));
      shownGame = key;
    }
    state = now;
    stateAt = performance.now();
  } catch {
    if (performance.now() - stateAt > 1500) state = null;
  }
}, STATE_MS);

async function setGame(game) {
  let robot = null;
  if (game.robot.mesh) robot = await ownRobot(`/field3d/robots/${encodeURIComponent(game.robot.mesh)}`).catch(() => null);
  scene.setGame(game, robot);
}

const wanted = () => status.set_up && !status.setting_up && status.places && (status.on || status.recording);

// What stands in the way of seeing something, in the order in which it has to be done.
function step() {
  if (!status) return { title: "The camera program does not answer", text: "Is it still running on this computer?" };
  if (!status.places) return { title: "Where do the cameras hang?", link: true,
    text: "The robot's place comes from the cameras' measured places. On the cameras page press Aim the cameras, then Measured places, and choose positions.json and field-map.json. Do it while the cameras still hang as they were measured." };
  if (status.setting_up) return { title: "Setting it up", text: `${status.setting_up}. This takes a few minutes and needs the internet.` };
  if (!status.set_up) return { title: "See the robot and the balls in 3D", button: "Set it up and turn it on", what: { set_up: true, on: true },
    text: "It finds them in the pictures of the field cameras. Set it up once, not during a match: it needs Python 3.12 or newer and downloads about 100 MB. From then on it starts with the camera program. It only looks. It cannot drive the robot, and no picture leaves this computer." };
  if (!wanted()) return { title: "It is turned off", button: "Turn it on", what: { on: true },
    text: "Turn it on to follow the live cameras, or choose a recording below." };
  if (!state) return { title: "Starting", text: "The first pictures take a few seconds." };
  return null;
}

function show() {
  const now = example ? null : step();
  $("start").hidden = !now;
  if (now) {
    $("start").querySelector("h2").textContent = now.title;
    $("start-text").textContent = now.text;
    if (now.link) {
      const link = document.createElement("a");
      link.href = "/";
      link.textContent = "Open the cameras page";
      $("start-text").append(" ", link);
    }
    $("start-problem").textContent = status?.problem || "";
    $("turn-on").hidden = !now.button;
    $("turn-on").textContent = now.button || "";
    $("turn-on").onclick = () => change(now.what);
  }
  $("off").hidden = !status?.on || !!example;
  $("live").hidden = !example && !status?.recording;
  $("live").textContent = example ? "End the example" : status?.on ? "Back to live" : "Close the recording";
  choose($("game"), (status?.games || []).map(name => [name, name]), status?.game);
  if (document.activeElement !== $("recording")) $("recording").value = status?.recording || "";
  if (!example) showState();
  const words = [said];
  if (state && !example) {
    if (!status?.drawing) words.push("The field's outline is not known, so this is only the floor that the cameras see. Give field-map.json under Aim the cameras, Measured places.");
    if (state.over) words.push("The recording is over.");
    const dark = state.cameras.filter(camera => !camera.live);
    if (dark.length && !status?.recording) words.push(`No video from ${dark.map(camera => camera.name).join(", ")}.`);
  }
  $("says").textContent = words.filter(Boolean).join(" ");
  $("says").hidden = !$("says").textContent;
}

function showState() {
  const { match, cameras = [], fms } = state || {};
  const left = match?.running && match.seconds_left ? `${match.seconds_left} s` : "";
  $("match").textContent = !state ? "" : fms ? `No FMS: ${fms}` : [match.match, match.state, left].filter(Boolean).join(", ");
  $("cameras").replaceChildren(...cameras.map(({ name, live, late }) => {
    const item = document.createElement("li");
    item.textContent = live ? `${name} ${Math.round(late * 1000)} ms` : `${name}: no video`;
    item.className = live ? "live" : "";
    item.title = "How old a picture is when the robot has been found in it";
    return item;
  }));
  showNames();
}

// With one team and one robot nobody has to say which is which.
function showNames() {
  const teams = !example && state?.teams.length > 1 ? state.teams : [];
  const key = teams.join() + naming;
  if ($("names").dataset.key === key) return;
  $("names").dataset.key = key;
  $("names").replaceChildren(...teams.map(team => {
    const button = document.createElement("button");
    button.textContent = naming === team ? `Now click the robot of ${team}` : `Name ${team}`;
    button.setAttribute("aria-pressed", naming === team);
    button.onclick = () => { naming = naming === team ? null : team; showNames(); };
    return button;
  }));
}

function choose(select, options, value) {
  const key = JSON.stringify(options);
  if (select.dataset.key !== key) {
    select.dataset.key = key;
    select.replaceChildren(...options.map(([name, text]) => new Option(text, name)));
  }
  if (document.activeElement !== select && value != null) select.value = value;
}

async function listRecordings() {
  const { recordings } = await get("/recordings.json?newest=200");
  const list = recordings.filter(one => !one.going_on && one.cameras.some(camera => camera.file));
  choose($("recording"), [["", "Live cameras"], ...list.map(one => [one.id, `${one.match}, ${new Date(one.started).toLocaleString("en-GB", { dateStyle: "short", timeStyle: "short" })}`])], status?.recording || "");
}
repeat(listRecordings, 15000);

function endExample() {
  example = null;
  shownGame = "";
  state = null;
}

$("recording").onchange = () => { endExample(); change({ recording: $("recording").value }); };
$("game").onchange = () => { endExample(); change({ game: $("game").value }); };
$("off").onclick = () => change({ on: false });
$("live").onclick = () => {
  if (!example) return change({ recording: "" });
  endExample();
  show();
};
$("above").onclick = () => scene.fromAbove();
$("example").onclick = async () => {
  await setGame(made.game);
  example = made.example();
  $("cameras").replaceChildren();
  show();
  showNames();
};

// A recording that somebody comes with from another page.
const asked = new URLSearchParams(location.search).get("id");
if (asked) change({ recording: asked });

let last = performance.now();
function frame(now) {
  requestAnimationFrame(frame);
  if (now - last < 30) return;
  const seconds = Math.min(.1, (now - last) / 1000);
  last = now;
  if (example) {
    state = example(seconds);
    $("match").textContent = state.match.match;
  }
  scene.draw(state, seconds);
}
requestAnimationFrame(frame);

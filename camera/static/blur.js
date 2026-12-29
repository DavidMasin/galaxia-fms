// The page where somebody draws what is blurred in a camera's recordings. Every change is saved at once.
import { $, getJSON, make, repeat, send } from "/static/common.js";

const SMALLEST = 0.02;  // Of the picture's side: a smaller drag is a slip of the hand.
const place = $("picture"), image = place.querySelector("img");
let told = { cameras: {} }, cameras = [], chosen = new URLSearchParams(location.search).get("camera");
let settings = { areas: [], faces: false, faces_live: false };
let dragging = null, saving = null, unsaved = false, turn = 0;

const say = text => { $("problem").textContent = text || ""; $("problem").hidden = !text; };
const within = (value, most) => Math.min(Math.max(value, 0), most);

function choose(name) {
  chosen = name;
  turn++;
  const { areas = [], faces = false, faces_live = false } = told.cameras[name] || {};
  settings = { areas: areas.map(area => ({ ...area })), faces, faces_live };
  image.hidden = true;
  $("found").textContent = "";
  history.replaceState(null, "", "?camera=" + encodeURIComponent(name));
  draw();
  showCameras();
  look();
}

function showCameras() {
  const now = JSON.stringify([chosen, cameras.map(camera => [camera.name, camera.label]), told.cameras]);
  if (showCameras.was === now) return;  // Built again only for a change, so that a click is not lost.
  showCameras.was = now;
  $("cameras").replaceChildren(...cameras.map(({ name, label }) => {
    const its = told.cameras[name] || { areas: [] }, count = its.areas.length;
    const what = [count && `${count} ${count === 1 ? "area" : "areas"}`, its.faces && "faces"].filter(Boolean).join(", ");
    const button = make("button", { onclick: () => leave(name) }, (label || name) + (what ? `: ${what}` : ""));
    button.setAttribute("aria-pressed", name === chosen);
    return button;
  }));
}

async function leave(name) {
  await save();
  if (!unsaved) choose(name);
}

function draw() {
  for (const old of place.querySelectorAll(".area")) old.remove();
  settings.areas.forEach((area, i) => {
    const box = make("div", { className: "area", tabIndex: 0, role: "group", ariaLabel: `Area ${i + 1}. Arrow keys move it, Delete removes it.` },
      make("button", { title: "Do not blur this area", onclick: () => remove(i) }, "Remove"), make("i"));
    box.dataset.number = i;
    box.onkeydown = event => key(event, i);
    put(box, area);
    place.append(box);
  });
  $("faces").checked = settings.faces;
  $("live").checked = settings.faces_live;
  $("live-row").hidden = !settings.faces;
}

function put(box, { x, y, width, height }) {
  Object.assign(box.style, { left: x * 100 + "%", top: y * 100 + "%", width: width * 100 + "%", height: height * 100 + "%" });
}

function remove(i) {
  settings.areas.splice(i, 1);
  draw();
  changed();
}

function key(event, i) {
  const step = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] }[event.key], area = settings.areas[i];
  if (event.target.matches("button")) return;
  if (event.key === "Delete") remove(i);
  else if (step) {
    area.x = within(area.x + step[0] * 0.01, 1 - area.width);
    area.y = within(area.y + step[1] * 0.01, 1 - area.height);
    put(event.currentTarget, area);
    changed();
  } else return;
  event.preventDefault();
}

const pointer = event => {
  const box = place.getBoundingClientRect();
  return [within((event.clientX - box.left) / box.width, 1), within((event.clientY - box.top) / box.height, 1)];
};

place.onpointerdown = event => {
  if (event.button || !chosen || event.target.matches("button")) return;
  const [x, y] = pointer(event), old = event.target.closest(".area");
  if (old) {
    const area = settings.areas[old.dataset.number];
    dragging = { box: old, area, x, y, was: { ...area }, how: event.target.matches("i") ? "size" : "move" };
  } else {
    if (settings.areas.length >= 20) return say("A camera has at most 20 areas.");
    const box = make("div", { className: "area new" });
    place.append(box);
    dragging = { box, area: { x, y, width: 0, height: 0 }, x, y, how: "new" };
  }
  place.setPointerCapture(event.pointerId);
};

place.onpointermove = event => {
  if (!dragging) return;
  const [x, y] = pointer(event), { area, was, how } = dragging;
  if (how === "new") {
    Object.assign(area, { x: Math.min(x, dragging.x), y: Math.min(y, dragging.y), width: Math.abs(x - dragging.x), height: Math.abs(y - dragging.y) });
  } else if (how === "move") {
    area.x = within(was.x + x - dragging.x, 1 - area.width);
    area.y = within(was.y + y - dragging.y, 1 - area.height);
  } else {
    area.width = Math.min(Math.max(was.width + x - dragging.x, SMALLEST), 1 - area.x);
    area.height = Math.min(Math.max(was.height + y - dragging.y, SMALLEST), 1 - area.y);
  }
  put(dragging.box, area);
};

place.onpointerup = () => {
  if (!dragging) return;
  const { area, how, was } = dragging;
  dragging = null;
  if (how === "new" && area.width >= SMALLEST && area.height >= SMALLEST) settings.areas.push(area);
  else if (how === "new" || JSON.stringify(was) === JSON.stringify(area)) return draw();
  draw();
  changed();
};
place.onpointercancel = () => {
  if (dragging?.was) Object.assign(dragging.area, dragging.was);
  dragging = null;
  draw();
};

function changed() {
  unsaved = true;
  $("saved").textContent = "Saving";
  clearTimeout(changed.timer);
  changed.timer = setTimeout(save, 300);
}

async function save() {
  clearTimeout(changed.timer);
  await saving;
  if (!unsaved) return;
  const name = chosen;
  unsaved = false;
  saving = (async () => {
    try {
      told.cameras[name] = await send("/blur/cameras/" + encodeURIComponent(name), settings);
      say("");
      $("saved").textContent = "Saved";
    } catch (problem) {
      unsaved = true;
      $("saved").textContent = "Not saved";
      say("This was not saved: " + problem.message);
    }
  })();
  await saving;
  showCameras();
  look();
}

$("faces").onchange = () => {
  settings.faces = $("faces").checked;
  settings.faces_live = false;
  draw();
  changed();
};
$("live").onchange = () => { settings.faces_live = $("live").checked; changed(); };
$("delete-whole").onchange = async () => {
  try {
    await send("/blur/options", { delete_whole: $("delete-whole").checked });
    say("");
  } catch (problem) {
    $("delete-whole").checked = !$("delete-whole").checked;
    say("This was not saved: " + problem.message);
  }
};

// The picture as a film would have it. One at a time, as finding faces is work for the computer.
async function look() {
  if (look.busy || !chosen || document.hidden) return;
  const mine = turn;
  look.busy = true;
  try {
    const { picture, found } = await send("/blur/look/" + encodeURIComponent(chosen), settings);
    if (mine === turn) {
      image.src = "data:image/jpeg;base64," + picture;
      await image.decode();
      image.hidden = false;
      place.style.aspectRatio = `${image.naturalWidth} / ${image.naturalHeight}`;
      $("nothing").textContent = "";
      $("found").textContent = settings.faces ? `In this picture: ${found === 0 ? "no face found" : found === 1 ? "1 face found" : found + " faces found"}.` : "";
    }
  } catch (problem) {
    if (mine === turn) {
      image.hidden = true;
      $("found").textContent = "";
      $("nothing").textContent = `There is no picture: ${problem.message}. Areas can still be drawn.`;
    }
  }
  look.busy = false;
  if (mine !== turn) look();
}

repeat(async () => {
  if (document.hidden) return 1000;
  try {
    const [blur, list] = await Promise.all([getJSON("/blur.json").catch(async problem => {
      // What to blur cannot be read: a choice made here ends that.
      try { problem = JSON.parse(problem.message).error; } catch { problem = problem.message; }
      return { cameras: {}, problem };
    }), getJSON("/cameras.json")]);
    cameras = list.cameras;
    if (blur.problem) say(blur.problem);
    else if (told.problem) say("");
    if (!unsaved && !dragging) told = blur;
    if (document.activeElement !== $("delete-whole")) $("delete-whole").checked = !!blur.delete_whole;
    const films = count => count === 1 ? "1 film" : `${count} films`;
    $("waiting").textContent = [
      blur.waiting ? `${films(blur.waiting)} still to be blurred. ${blur.why || ""}` : "",
      blur.failed ? `${films(blur.failed)} could not be blurred and stay on this computer.` : "",
      blur.older ? `${blur.older === 1 ? "1 recording is" : `${blur.older} recordings are`} from before and not blurred. Open one under Recordings and press Blur as chosen now.` : "",
    ].filter(Boolean).join(" ");
    const gone = Object.keys(told.cameras).filter(name => (told.cameras[name].areas?.length || told.cameras[name].faces)
      && !cameras.some(camera => camera.name === name));
    $("gone").textContent = gone.length ? `Blur is also chosen for ${gone.join(", ")}, not here now. Blur belongs to a camera's name: `
      + "one that comes back under another name has none until you choose it again." : "";
    if (!cameras.length) $("nothing").textContent = "No camera yet.";
    else if (!cameras.some(camera => camera.name === chosen)) choose(cameras[0].name);
    else if (!choose.first) choose(chosen);
    choose.first = true;
    showCameras();
    look();
  } catch { $("nothing").textContent = "The camera program does not answer."; }
  return 3000;
});

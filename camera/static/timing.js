// Where a film lies beside the robot's log, on the replay page. The clocks are compared by the program; what a camera
// itself needs until its picture reaches the computer only a person can see, at a moment that the log knows too: when the
// robot is enabled, its signal light goes from steady to blinking.

import { getJSON, make, send } from "/static/common.js";

const PICTURE = 1 / 30;
const MOST = 5; // Seconds, as the program takes them.
const inSeconds = value => `${Math.abs(value).toFixed(2)} s`;
const fileOf = address => decodeURIComponent(address.split("?")[0].split("/").at(-1));

let showing = 0;

// side is the first recording of the page, with its films. at gives the page's time, seek goes to another, redraw shows
// the films where they are now.
export function showTiming(side, at, seek, redraw) {
  const box = document.getElementById("timing"), { recording } = side, mine = ++showing;
  const names = [...new Set(recording.cameras.filter(camera => camera.file).map(camera => camera.name))];
  box.hidden = !names.length;
  if (!names.length) return box.replaceChildren();

  const camera = make("select", { ariaLabel: "Camera to line up", hidden: names.length < 2 },
    ...names.map(name => make("option", { value: name }, name)));
  const sure = make("p"), late = make("span"), said = make("p", { role: "status" });
  const always = make("input", { type: "checkbox", checked: true });
  let plan = null, moved = 0; // moved: seconds that the pictures are later than what is saved.

  const films = () => recording.cameras.filter(one => one.name === camera.value && one.file);
  const saved = () => films()[0].late || 0;

  function tell() {
    const [film] = films(), offset = plan?.films[fileOf(film.file)], total = saved() + moved;
    const lies = !offset ? "" : offset.sure ? `The clocks are right to within ${offset.within_ms} ms.` : `This is a guess. ${offset.why}`;
    sure.textContent = [lies, film.checked ? "A person checked this camera." :
      "Nobody has checked this camera yet: its pictures may be a little older than they seem."].filter(Boolean).join(" ");
    late.textContent = Math.abs(total) < 0.005 ? "The pictures are not moved" :
      `The pictures are moved ${inSeconds(total)} ${total > 0 ? "earlier" : "later"}`;
    save.disabled = !moved && film.checked;
  }

  function move(by) {
    const allowed = Math.min(Math.max(saved() + moved + by, -MOST), MOST) - saved() - moved;
    moved += allowed;
    for (const film of side.films) if (film.name === camera.value) film.starts -= allowed;
    redraw();
    tell();
  }

  // The moments at which the robot was enabled and this camera filmed it.
  function enables() {
    const all = side.kept.flatMap(({ starts_at: starts, about }) => {
      const first = (about.modes || []).find(({ mode }) => mode !== "disabled");
      return first ? [starts + first.at] : [];
    });
    return all.filter(time => films().some(film => time >= film.starts_at + 0.2 && time <= film.starts_at + film.seconds));
  }

  function nearest() {
    const all = enables();
    if (!all.length) {
      said.textContent = side.kept.length ? "This camera did not film the moment when the robot was enabled. Choose another recording." :
        "The robot's data of this recording is not here, so the moment when it was enabled is not known.";
      return null;
    }
    said.textContent = "";
    return all.reduce((best, time) => Math.abs(time - at()) < Math.abs(best - at()) ? time : best);
  }

  // The Driver Station's keys are Space and Enter. A button that was clicked would hear them too.
  const button = (text, title, work) => make("button", { title, onclick: event => { event.currentTarget.blur(); work(); } }, text);
  const save = button("Save", "Also corrects it in DogLog, if this recording is there", async () => {
    save.disabled = true;
    const name = camera.value, total = Math.round((saved() + moved) * 1000) / 1000;
    try {
      await send(`/recordings/${encodeURIComponent(recording.id)}/timing`, { camera: name, late: total, always: always.checked });
      for (const film of films()) {
        film.starts_at -= total - (film.late || 0);
        film.late = total;
        film.checked = true;
      }
      moved = 0;
      said.textContent = always.checked ? "Saved, and for what this camera films from now on." : "Saved for this recording.";
      await read();
    } catch (problem) { said.textContent = "This was not saved: " + problem.message; }
    tell();
  });

  async function read() {
    const found = await getJSON(`/recordings/${encodeURIComponent(recording.id)}/timing.json`, 20000).catch(() => null);
    if (mine === showing) plan = found;
  }

  camera.onchange = () => {
    const next = camera.value;
    camera.value = camera.before;
    move(-moved); // What was not saved is given up.
    camera.value = camera.before = next;
    moved = 0;
    tell();
  };
  camera.before = camera.value;

  box.replaceChildren(make("summary", {}, "Film and log"), sure,
    make("p", {}, "To check it: go to the enable, then step picture by picture (keys , and .) to the first one in which the " +
      "robot's signal light changes or something moves. Press “Enabled in this picture”, look at it again, and save."),
    make("div", {}, camera,
      button("Go to the enable", "The moment at which the log says that the robot was enabled", () => {
        const time = nearest();
        if (time != null) seek(time);
      }),
      button("Enabled in this picture", "Moves the film so that this picture is at that moment", () => {
        const time = nearest();
        if (time == null) return;
        move(at() - time);
        seek(time);
      }),
      button("◂ Film", "One picture earlier", () => move(PICTURE)),
      button("Film ▸", "One picture later", () => move(-PICTURE)), late,
      make("label", {}, always, " for this camera from now on too"), save),
    said);
  tell();
  box.ontoggle = async () => { if (box.open) { await read(); tell(); } };
  if (box.open) box.ontoggle();
}

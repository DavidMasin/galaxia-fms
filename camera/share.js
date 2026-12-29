// The dialog that saves a part of a recording as one MP4 to give to somebody. Any page that shows recordings opens it:
//
//   const { openShare } = await import("/recordings/share.js");
//   openShare({ id, from, to, at, cameras, layout, large, columns, values });
//
// Only id is needed. It has its own look, takes the colours of tokens.css, and lets no key through to the page. It has no key
// of its own either: Space and Enter belong to the Driver Station, which hears them in every window.

import { getJSON, make, send } from "/static/common.js";

const LONGEST = 600, MOST_VALUES = 4, AROUND = 5;

const style = `
  dialog { width: min(760px, calc(100vw - 24px)); max-height: calc(100vh - 24px); overflow: auto; padding: 0; border: 1px solid var(--line); border-radius: var(--radius-l, 16px); background: var(--panel); color: var(--text); font: 15px/1.45 var(--font); box-shadow: var(--shadow); }
  dialog::backdrop { background: rgba(11, 16, 19, .7); }
  * { box-sizing: border-box; min-width: 0; } [hidden] { display: none !important; }
  h2 { font-size: 20px; margin: 0; outline: none; } h3 { font-size: 14px; font-weight: 600; margin: 0 0 6px; color: var(--muted); } p { margin: 0; }
  header, section, footer { padding: 14px 20px; } section { border-top: 1px solid var(--line); }
  header { display: flex; justify-content: space-between; align-items: center; gap: 12px; }
  footer { position: sticky; bottom: 0; background: var(--bg-2); border-top: 1px solid var(--line); display: flex; align-items: center; gap: 14px; }
  footer p { flex: 1; font-size: 14px; }
  button, input, select { font: inherit; color: inherit; background: var(--panel-2); border: 1px solid var(--line-2); border-radius: var(--radius, 10px); padding: 6px 12px; }
  button { cursor: pointer; font-weight: 500; white-space: nowrap; } button:hover { border-color: var(--muted); }
  button:disabled, input:disabled { color: var(--faint); border-color: var(--line); cursor: default; }
  button.main { background: var(--brand-fill); border-color: var(--brand-fill); color: #fff; padding: 8px 20px; }
  button.main:disabled { background: none; border-color: var(--line); color: var(--faint); }
  :focus-visible { outline: 3px solid var(--brand); outline-offset: 2px; }
  a { color: var(--brand-text); } .muted { color: var(--muted); font-size: 14px; } .problem { color: var(--amber); }
  .ends { display: grid; grid-template-columns: 1fr 1fr; gap: 14px; }
  .ends > div { display: grid; gap: 6px; }
  .ends video { width: 100%; aspect-ratio: 16 / 9; background: var(--ink); border-radius: 8px; object-fit: contain; }
  .time { display: flex; gap: 6px; } .time input { flex: 1; width: 60px; text-align: center; font-variant-numeric: tabular-nums; }
  .checks { display: flex; flex-wrap: wrap; gap: 6px 18px; } label { display: inline-flex; align-items: center; gap: 7px; }
  input[type=checkbox], input[type=radio] { width: 17px; height: 17px; accent-color: var(--brand); flex: none; }
  .line { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 14px; margin-top: 8px; }
  .title { width: 100%; }
  .values { max-height: 132px; overflow: auto; } .values label { overflow-wrap: anywhere; }
  .folder { flex: 1 1 260px; overflow-wrap: anywhere; font-weight: 500; }
  .browse { margin-top: 10px; border: 1px solid var(--line); border-radius: var(--radius, 10px); padding: 10px; display: grid; gap: 8px; }
  .browse .list { max-height: 170px; overflow: auto; display: grid; gap: 2px; }
  .browse .list button { text-align: left; border-color: transparent; background: none; font-weight: 400; padding: 4px 8px; white-space: normal; overflow-wrap: anywhere; } .browse .list button:hover { background: var(--panel-2); }
  .jobs { display: grid; gap: 10px; } .job { display: grid; gap: 4px; } .job > div { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 12px; } .job b { overflow-wrap: anywhere; font-weight: 500; }
  progress { width: 100%; height: 8px; accent-color: var(--brand); }
  @media (max-width: 560px) { header, section, footer { padding: 12px; } footer { flex-wrap: wrap; } }
`;

export const timeText = at => `${Math.floor(Math.round(at * 10) / 600)}:${(Math.round(at * 10) % 600 / 10).toFixed(1).padStart(4, "0")}`;

// "1:05.5", "65.5" and "1:05" are times; anything else is null.
export function readTime(text) {
  const parts = /^\s*(?:(\d+):)?(\d+(?:[.,]\d*)?)\s*$/.exec(text);
  return parts ? Number(parts[1] || 0) * 60 + Number(parts[2].replace(",", ".")) : null;
}

const inside = (folder, name) => folder + (/[\\/]$/.test(folder) ? "" : folder.includes("\\") ? "\\" : "/") + name;

// The Driver Station hears the space bar and Enter from every window: they press nothing here, also not the button that was
// clicked last, and only write in a field.
function leaveDriverStationKeys(dialog) {
  for (const kind of ["keydown", "keyup"]) {
    dialog.addEventListener(kind, event => {
      if ((event.key === " " || event.key === "Enter") && !event.composedPath()[0].matches?.("input[type=text]")) event.preventDefault();
    }, true);
  }
}

let open = null; // The one that is open.

export async function openShare(wanted) {
  open?.close();
  const host = make("div"), root = host.attachShadow({ mode: "open" });
  const dialog = make("dialog", { ariaLabel: "Save a clip" });
  root.append(make("style", {}, style), dialog);
  document.body.append(host);
  // The page behind has keys for playing; what is typed here is not for it.
  for (const kind of ["keydown", "keyup", "keypress"]) dialog.addEventListener(kind, event => event.stopPropagation());
  leaveDriverStationKeys(dialog);
  let timer = 0;
  dialog.onclose = () => { clearInterval(timer); host.remove(); if (open === dialog) open = null; };
  open = dialog;
  const heading = make("h2", { tabIndex: -1, autofocus: true }, "Save a clip");
  const close = make("button", { onclick: () => dialog.close() }, "Close");
  dialog.append(make("header", {}, heading, close));
  dialog.showModal();
  heading.focus();
  try {
    const list = await getJSON("/recordings.json", 8000), shares = await getJSON("/recordings/shares.json", 8000);
    const recording = list.recordings.find(one => one.id === wanted.id);
    if (!recording) throw new Error("There is no such recording on this computer.");
    if (recording.going_on) throw new Error("This one is still being recorded. A clip can be saved when it has ended.");
    if (!shares.ready) throw new Error("This camera program cannot make clips. A part of it, ffmpeg, is missing.");
    let values = null;
    if (recording.robot_data) values = await getJSON(`/recordings/${encodeURIComponent(recording.id)}/robot.json`, 20000).catch(() => null);
    if (!dialog.open) return;
    timer = fillDialog(dialog, wanted, recording, list, shares, values);
  } catch (problem) {
    dialog.append(make("section", {}, make("p", { className: "problem" }, problem.message)));
  }
}

function fillDialog(dialog, wanted, recording, list, shares, robot) {
  const films = recording.cameras.filter(camera => camera.file);
  const there = [...new Set(films.map(camera => camera.name))];
  const order = [...new Set([...(wanted.cameras || []).filter(name => there.includes(name)), ...there])];
  const chosen = new Set(wanted.cameras?.some(name => there.includes(name)) ? wanted.cameras : there);
  const clamp = at => Math.min(Math.max(at, 0), recording.seconds);
  const ends = [clamp(wanted.from ?? (wanted.at ?? AROUND) - AROUND), 0];
  ends[1] = clamp(wanted.to ?? (wanted.at != null || wanted.from != null ? (wanted.at ?? wanted.from) + (wanted.at != null ? AROUND : 2 * AROUND) : recording.seconds));
  let folder = shares.folder, sending = false, mine = null, recordingNow = list.recording;

  // ---- From and to
  const end = (which, name) => {
    const video = make("video", { muted: true, playsInline: true, preload: "auto" });
    const input = make("input", { type: "text", ariaLabel: name, inputMode: "decimal", autocomplete: "off", spellcheck: false });
    const step = by => make("button", { ariaLabel: `${name}: ${by < 0 ? "half a second earlier" : "half a second later"}`, onclick: () => { ends[which] = clamp(ends[which] + by); update(); } }, by < 0 ? "−" : "+");
    input.onchange = () => { const time = readTime(input.value); if (time != null) ends[which] = clamp(time); update(); };
    return { video, input, element: make("div", {}, make("h3", {}, name), video, make("div", { className: "time" }, step(-0.5), input, step(0.5))) };
  };
  const sides = [end(0, "Starts at"), end(1, "Ends at")];
  const length = make("p", { className: "muted" });

  // ---- What is in the picture
  const box = (text, on, change, type = "checkbox", name = "") => {
    const input = make("input", { type, checked: on, onchange: () => { change(input.checked); update(); } });
    if (name) input.name = name;
    return { input, element: make("label", {}, input, text) };
  };
  const cameras = order.map(name => box(name, chosen.has(name), on => { if (on) chosen.add(name); else chosen.delete(name); }));
  let big = wanted.layout === "big", names = false, showTitle = false, dogLog = false;
  const same = box("All of one size", !big, () => { big = false; }, "radio", "layout");
  const large = box("One large:", big, () => { big = true; }, "radio", "layout");
  const which = make("select", { ariaLabel: "The large one", onchange: () => { big = large.input.checked = true; update(); } });
  const layout = make("div", { className: "line" }, same.element, large.element, which);
  const withNames = box("Write the cameras' names in the picture", false, on => { names = on; });

  // ---- The robot's values
  const kinds = new Map(), beside = new Set();
  for (const one of robot?.recordings || []) {
    for (const { name, kind } of one.names) kinds.set(name, kind);
    for (const { name } of one.series) beside.add(name);
  }
  const first = (wanted.values || []).filter(name => kinds.has(name)).slice(0, MOST_VALUES);
  const drawn = new Set(first);
  const rows = new Map();
  const values = make("div", { className: "checks values" });
  const addRow = name => {
    if (rows.has(name)) return;
    const row = box(name.replace(/^\//, ""), drawn.has(name), on => { if (on) drawn.add(name); else drawn.delete(name); });
    rows.set(name, row.input);
    values.append(row.element);
  };
  for (const name of [...first, ...beside]) addRow(name);
  const others = make("datalist", { id: "others" }, ...[...kinds.keys()].filter(name => !rows.has(name)).map(name => make("option", { value: name })));
  const more = make("input", { type: "text", placeholder: "Another value", ariaLabel: "Another value", autocomplete: "off", onchange: () => {
    const name = more.value.trim();
    if (!kinds.has(name) || drawn.size >= MOST_VALUES) return;
    drawn.add(name);
    addRow(name);
    rows.get(name).checked = true;
    more.value = "";
    update();
  } });
  more.setAttribute("list", "others");
  more.hidden = kinds.size === rows.size;

  // ---- Title and folder
  const title = make("input", { type: "text", className: "title", maxLength: 80, dir: "auto", ariaLabel: "Title", placeholder: "Title, such as: Good autonomous", autocomplete: "off", oninput: () => update() });
  const titleShown = box("Write the title in the picture too", false, on => { showTitle = on; });
  const titleNote = make("p", { className: "muted" });
  const place = make("span", { className: "folder" }), browse = make("div", { className: "browse", hidden: true });
  const choose = make("button", { onclick: () => { if (browse.hidden) look(folder); else browse.hidden = true; } }, "Choose another folder");
  const toDogLog = box("Put it in DogLog too, as a run of its own", false, on => { dogLog = on; });
  toDogLog.element.hidden = !shares.doglog || list.doglog?.connected === false;

  async function look(where) {
    browse.hidden = false;
    let answer;
    try { answer = await send("/recordings/folders", { folder: where }); } catch (problem) {
      browse.replaceChildren(make("p", { className: "problem" }, problem.message));
      return;
    }
    const go = (text, path) => make("button", { onclick: () => look(path) }, text);
    browse.replaceChildren(
      make("div", { className: "checks" }, ...answer.places.map(({ name, path }) => go(name, path))),
      make("b", {}, answer.folder),
      ...(answer.problem ? [make("p", { className: "problem" }, answer.problem)] : []),
      make("div", { className: "list" }, ...(answer.parent ? [go("↑ One folder up", answer.parent)] : []), ...answer.folders.map(name => go(name, inside(answer.folder, name)))),
      make("div", {}, make("button", { disabled: !!answer.problem, onclick: () => { folder = answer.folder; browse.hidden = true; update(); } }, "Save clips here")));
  }

  // ---- Saving
  const save = make("button", { className: "main", onclick: async () => {
    sending = true;
    update();
    try {
      const job = await send(`/recordings/${encodeURIComponent(recording.id)}/share`, {
        from: ends[0], to: ends[1], title: title.value.trim(), show_title: showTitle, cameras: order.filter(name => chosen.has(name)),
        layout: big ? "big" : "same", large: which.value, columns: chosen.size === (wanted.cameras || there).length ? wanted.columns || 0 : 0,
        names, values: [...drawn], folder, doglog: dogLog,
      });
      mine = job.number;
      told.textContent = "";
      await refresh();
      dialog.scrollTop = 0; // Where the clips are.
    } catch (problem) {
      told.textContent = problem.message;
      told.className = "problem";
    }
    sending = false;
    update(true);
  } }, "Save clip");
  const told = make("p", { role: "status" }), jobs = make("section", { hidden: true }), waits = make("p", { className: "muted" });

  // Shows what is chosen now. told stays when it says what went wrong.
  function update(keep = false) {
    sides.forEach(({ video, input }, i) => {
      input.value = timeText(ends[i]);
      const name = big && chosen.has(which.value) ? which.value : order.find(name => chosen.has(name));
      const at = i ? Math.max(ends[1] - 0.05, 0) : ends[0];
      const film = films.find(film => film.name === name && at >= film.starts_at && at <= film.starts_at + film.seconds);
      video.style.visibility = film ? "" : "hidden";
      if (!film) return;
      if (video.getAttribute("src") !== film.file) video.src = film.file;
      video.currentTime = at - film.starts_at;
    });
    const seconds = ends[1] - ends[0], before = which.value || wanted.large;
    if (which.options.length !== chosen.size || [...which.options].some(({ value }) => !chosen.has(value))) {
      which.replaceChildren(...order.filter(name => chosen.has(name)).map(name => make("option", { value: name }, name)));
      if (chosen.has(before)) which.value = before;
    }
    layout.hidden = chosen.size < 2;
    for (const [name, input] of rows) input.disabled = !drawn.has(name) && drawn.size >= MOST_VALUES;
    place.textContent = folder;
    title.disabled = recordingNow;
    titleShown.input.disabled = !title.value.trim();
    titleNote.textContent = recordingNow ? "Something is being recorded. While a robot is enabled the space bar is its emergency stop, so a title can be typed when the recording has ended." :
      "It is also the file's name. Without a title the file has only the date and time as its name.";
    const plain = chosen.size === 1 && !names && !drawn.size && !(showTitle && title.value.trim());
    const wrong = !chosen.size ? "Choose a camera." : seconds < 1 ? "It has to end at least a second after its start." :
      seconds > LONGEST ? "A clip is 10 minutes at most." : "";
    length.textContent = wrong ? "" : `${timeText(seconds)} long`;
    waits.textContent = plain ? "Saved as it was filmed. It can begin up to a second earlier." :
      shares.why ? `This one has to be put together. ${shares.why} One camera with nothing drawn on it can be saved now.` : "This one is put together first, which takes a moment.";
    if (!keep || wrong) { told.textContent = wrong; told.className = "problem"; }
    save.disabled = sending || !!wrong;
  }

  const STATES = { waiting: "Waiting", making: "Being made", saved: "Saved", problem: "Not saved", ended: "Stopped" };

  function showJobs() {
    const shown = shares.jobs.filter(job => job.number === mine || job.state === "waiting" || job.state === "making").concat(
      shares.jobs.filter(job => job.number !== mine && !["waiting", "making"].includes(job.state))).slice(0, 5);
    jobs.hidden = !shown.length;
    const now = JSON.stringify(shown);
    if (now === showJobs.told) return; // Nobody's pressed button is taken away.
    showJobs.told = now;
    const order = (job, what, body) => async event => {
      event.target.disabled = true;
      try { await send(`/recordings/shares/${job.number}/${what}`, body); } catch (problem) { told.textContent = problem.message; told.className = "problem"; }
      event.target.disabled = false;
      refresh();
    };
    jobs.replaceChildren(make("h3", {}, "Clips"), make("div", { className: "jobs" }, ...shown.map(job => {
      const open = job.state === "waiting" || job.state === "making";
      const buttons = open ? [make("button", { onclick: order(job, "end") }, "Stop")] : [
        ...(job.path ? [make("button", { onclick: order(job, "show") }, "Show in folder")] : []),
        ...(job.file && !job.path ? [make("button", { onclick: () => order(job, "save", { folder })({ target: {} }) }, "Save it to the folder above")] : []),
        ...(job.file ? [make("a", { href: job.file, target: "_blank" }, "Play")] : [])];
      return make("div", { className: "job" },
        make("div", {}, make("b", { dir: "auto" }, job.path || job.title || `${timeText(job.from)} to ${timeText(job.to)}`), make("span", { className: "muted" }, STATES[job.state])),
        ...(job.state === "making" ? [make("progress", { max: 1, value: job.done })] : []),
        ...(job.why || job.problem ? [make("p", { className: job.problem ? "problem" : "muted" }, job.problem || job.why)] : []),
        make("div", {}, ...buttons));
    })));
  }

  async function refresh() {
    try {
      const [now, all] = await Promise.all([getJSON("/recordings/shares.json", 5000), getJSON("/recordings.json", 5000)]);
      const changed = now.why !== shares.why || all.recording !== recordingNow;
      shares = now;
      recordingNow = all.recording;
      showJobs();
      // Not while somebody types a time.
      if (changed && !sides.some(({ input }) => input.matches(":focus"))) update(true);
    } catch { /* The next time. */ }
  }

  dialog.append(
    jobs,
    make("section", {}, make("div", { className: "ends" }, ...sides.map(({ element }) => element)), length),
    make("section", {}, make("h3", {}, "Cameras"), make("div", { className: "checks" }, ...cameras.map(({ element }) => element)), layout,
      make("div", { className: "line" }, withNames.element)),
    make("section", { hidden: !kinds.size }, make("h3", {}, `The robot's values under the picture, ${MOST_VALUES} at most`), values, make("div", { className: "line" }, more, others)),
    make("section", {}, make("h3", {}, "Title"), title, make("div", { className: "line" }, titleShown.element), titleNote),
    make("section", {}, make("h3", {}, "Folder"), make("div", { className: "line" }, place, choose), browse, make("div", { className: "line" }, toDogLog.element)),
    make("footer", {}, make("div", { style: "flex: 1" }, told, waits), save));
  update();
  showJobs();
  return setInterval(refresh, 1000);
}

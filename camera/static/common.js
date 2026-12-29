// Small things that the page's parts share.

export const $ = id => document.getElementById(id);

// Makes an element. Everything given as a child is text or an element, never markup: names come from other computers.
export function make(tag, properties = {}, ...children) {
  const element = document.createElement(tag);
  for (const [key, value] of Object.entries(properties)) {
    if (key in element) element[key] = value; else element.setAttribute(key, value);
  }
  element.append(...children);
  return element;
}

export function notice(text) {
  $("notice").textContent = text || "";
  $("notice").hidden = !text;
  clearTimeout(notice.timer);
  if (text) notice.timer = setTimeout(notice, 9000);
}

export async function getJSON(address, patience = 4000) {
  const response = await fetch(address, { signal: AbortSignal.timeout(patience) });
  if (!response.ok) throw new Error((await response.text()).trim() || `${address}: ${response.status}`);
  return response.json();
}

// Throws with the other side's own words when it refuses.
export async function send(address, what, method = "POST") {
  const response = await fetch(address, {
    method, headers: { "Content-Type": "application/json" }, body: JSON.stringify(what ?? {}), signal: AbortSignal.timeout(8000),
  });
  const text = await response.text();
  let answer = null;
  try { answer = JSON.parse(text); } catch { }
  if (!response.ok) throw new Error(answer?.error || text.trim() || `It was refused (${response.status}).`);
  return answer;
}

// Asks for something again and again, never twice at a time. work gives the milliseconds until the next time.
export function repeat(work) {
  const again = async () => {
    let pause = 5000;
    try { pause = await work(); } catch (problem) { console.error(problem); }
    setTimeout(again, pause);
  };
  again();
}

export const clock = at => new Date(at).toLocaleTimeString("en-GB");
export const minutes = seconds => `${Math.floor(seconds / 60)}:${String(Math.floor(seconds % 60)).padStart(2, "0")}`;

// When a recording has no film of a camera, though it has some: [from, to] in seconds. A film can only begin at a whole
// picture, and each ends a little after its camera's last one, so seconds between them are nothing.
export function gaps(recording, name) {
  const films = recording.cameras.filter(camera => camera.name === name && camera.file).sort((a, b) => a.starts_at - b.starts_at);
  const found = [];
  let until = 0;
  for (const { starts_at: starts, seconds } of films) {
    if (starts - until > 3) found.push([until, starts]);
    until = Math.max(until, starts + seconds);
  }
  if (films.length && recording.seconds - until > 3) found.push([until, recording.seconds]);
  return found;
}

export function gapWords(recording, [from, to]) {
  if (from <= 0) return `No film before ${minutes(to)}`;
  if (to >= recording.seconds) return `No film after ${minutes(from)}`;
  return `No film from ${minutes(from)} to ${minutes(to)}`;
}

// What to say in a camera's place while it has no film: why there is none at all, or when there is some again.
export function noFilm(recording, name, at) {
  const problems = recording.cameras.filter(camera => camera.name === name).map(camera => camera.problem).filter(Boolean);
  const gap = gaps(recording, name).find(([from, to]) => at >= from - 1 && at <= to + 1);
  if (gap) problems.unshift(`${gapWords(recording, gap)}: nothing came from this camera.`);
  return problems.join(" ") || "No pictures here";
}

export const kept = {
  get(key, otherwise) {
    try { return JSON.parse(localStorage.getItem("cameras." + key)) ?? otherwise; } catch { return otherwise; }
  },
  set(key, value) {
    try { localStorage.setItem("cameras." + key, JSON.stringify(value)); } catch { }
  },
};

// A question or a form. Gives null when it is cancelled, or what check made of the form. A check that throws keeps it open.
export function ask(title, children, { yes = "Save", danger = false, check = () => true, only = false } = {}) {
  const dialog = $("dialog"), problem = make("p", { className: "problem" });
  const button = make("button", { type: "submit", className: danger ? "danger" : "main" }, yes);
  const cancel = make("button", { type: "button" }, "Cancel");
  const form = make("form", {}, make("h2", {}, title), ...children, problem,
    make("div", { className: "buttons" }, ...(only ? [button] : [cancel, button])));
  dialog.replaceChildren(form);
  dialog.showModal();
  return new Promise(done => {
    let result = null;
    cancel.onclick = () => dialog.close();
    dialog.onclose = () => done(result);
    form.onsubmit = async event => {
      event.preventDefault();
      button.disabled = true;
      problem.textContent = "";
      try {
        result = await check(new FormData(form)) ?? true;
        dialog.close();
      } catch (reason) {
        problem.textContent = reason.message;
      }
      button.disabled = false;
    };
  });
}

// The Driver Station hears the space bar and Enter from every window. So on a page that people use while they drive, they
// press no button, also not the one that was clicked last; they only write in a field.
export function leaveDriverStationKeys(page) {
  const leave = event => {
    if (event.key !== " " && event.key !== "Enter") return;
    const [target] = event.composedPath();
    const writes = target.matches?.("textarea, input:not([type=range], [type=checkbox], [type=radio], [type=button], [type=submit], [type=file])");
    if (!writes) event.preventDefault();
  };
  for (const kind of ["keydown", "keyup"]) page.addEventListener(kind, leave, true);
}

// The library: every recording on this computer, by evening, to choose one to look at or two to compare.
import { clock, make, minutes, send } from "/static/common.js";

const $ = id => document.getElementById(id);
const bar = document.querySelector("viewer-bar");

const KINDS = [["", "All"], ["enable", "Enables"], ["run", "Practice"], ["match", "Matches"], ["hand", "By hand"], ["clip", "Clips"]];
const NAMES = { enable: "Robot enabled", run: "Practice", match: "Match", hand: "Recorded by hand", clip: "Clip" };
const DOGLOG = { waiting: "Waits to go to DogLog", copying: "On its way to DogLog", registered: "In DogLog", problem: "Not in DogLog" };
const ASK_EVERY = 3000, LAST = "library.last";

const asked = new URLSearchParams(location.search);
const filter = { q: asked.get("q") || "", kind: asked.get("kind") || "", kept: asked.has("kept"), alerts: asked.has("alerts") };
let told = null, all = [], version = "";
let compare = [];              // The ids of up to two.
let last = remembered();       // The one that was opened from here before, to find the place again.
let findLast = !!last;
let opens = "review";          // Where one is opened: the grid, if this camera program has it.
const cards = new Map();       // id -> { made of, element }, as most of them do not change.

function remembered() {
  try { return sessionStorage.getItem(LAST) || ""; } catch { return ""; }
}

// Practice runs are told as matches, but nobody looks for them there.
const kindOf = recording => recording.kind === "match" && recording.run ? "run" : recording.kind;
const nameOf = recording => [recording.match || NAMES[kindOf(recording)] || "Recording", recording.run?.part].filter(Boolean).join(", ");
const codeOf = ({ code }) => code ? [[code.version?.slice(0, 8), code.changed && "+ changes"].filter(Boolean).join(" "), code.branch].filter(Boolean).join(", ") : "";
const cameraNames = recording => [...new Set((recording.cameras || []).filter(camera => camera.file || recording.going_on).map(camera => camera.name))];
const plural = (count, one, many = one + "s") => `${count} ${count === 1 ? one : many}`;

function wordsOf(recording) {
  recording.words ||= [nameOf(recording), NAMES[kindOf(recording)], recording.run?.driver, recording.run?.note, ...recording.teams, codeOf(recording), recording.code?.project,
    recording.day, clock(recording.started), dayName(recording.day), ...cameraNames(recording)].filter(Boolean).join(" ").toLowerCase();
  return recording.words;
}

function dayName(day) {
  const date = new Date(day + "T12:00:00");
  const year = date.getFullYear() === new Date().getFullYear() ? undefined : "numeric";
  return date.toLocaleDateString("en-GB", { weekday: "long", day: "numeric", month: "long", year });
}

function fits(recording) {
  return (!filter.kind || kindOf(recording) === filter.kind) && (!filter.kept || recording.kept) && (!filter.alerts || recording.alerts > 0) &&
    filter.q.toLowerCase().split(/\s+/).every(word => wordsOf(recording).includes(word));
}

function addressOf(recording) {
  // The grid is for films. What the robot told without any is a page of graphs.
  const page = cameraNames(recording).length ? opens : "review";
  return `/recordings/${page}?${new URLSearchParams({ id: recording.id })}`;
}

// Pictures

// Only for what is on the screen: each has to be made from the film first, and those that are asked for go first.
const seen = new IntersectionObserver(entries => {
  for (const { target, isIntersecting } of entries) if (isIntersecting) { seen.unobserve(target); loadPicture(target); }
}, { root: $("main"), rootMargin: "200px" });

let pictures = 0;
async function loadPicture(place) {
  const answer = await fetch(place.dataset.picture).catch(() => null);
  if (!place.isConnected) return;
  if (answer?.ok) {
    const image = make("img", { alt: "", src: URL.createObjectURL(await answer.blob()) });
    image.onload = image.onerror = () => URL.revokeObjectURL(image.src);
    place.querySelector("span:not(.length)")?.remove();
    place.prepend(image);
    pictures++;
    document.body.classList.remove("plain");
  } else {
    // Not made yet, or by a camera program that makes none: soon again, and then seldom.
    place.asked = (place.asked || 0) + 1;
    // With no picture at all the room for them would only be empty.
    document.body.classList.toggle("plain", !pictures);
    setTimeout(() => { if (place.isConnected) seen.observe(place); }, place.asked < 5 ? 5000 : 60000);
  }
}

// The list

function cardOf(recording) {
  const madeOf = JSON.stringify([recording.match, recording.kind, recording.run, recording.kept, recording.going_on, recording.going_on ? 0 : recording.seconds,
    recording.film, recording.code, recording.alerts, recording.battery_low, recording.doglog, cameraNames(recording), opens, told.doglog?.connected]);
  const known = cards.get(recording.id);
  if (known?.madeOf === madeOf) return known.element;
  const films = cameraNames(recording);
  const film = make("div", { className: "film" }, make("span", { className: "length" }, recording.going_on ? "Recording now" : minutes(recording.seconds)));
  if (!films.length) film.prepend(make("span", {}, recording.robot_data ? "No film. What the robot said is here." : "No film"));
  if (recording.film) {
    film.prepend(make("span", {}, films.join(", "))); // Until there is a picture.
    film.dataset.picture = `/recordings/${encodeURIComponent(recording.id)}/thumb.jpg`;
    seen.observe(film);
  }
  const lines = [];
  const about = [recording.run?.driver, films.length && plural(films.length, "camera"), recording.battery_low != null && `${recording.battery_low.toFixed(1)} V lowest`];
  if (about.some(Boolean)) lines.push(make("small", {}, about.filter(Boolean).join(", ")));
  const code = codeOf(recording);
  if (code) lines.push(make("small", { title: `The code that ran: ${code}` }, `Code ${code}`));
  if (recording.alerts) lines.push(make("small", { className: "warn" }, `⚠ ${plural(recording.alerts, "alert")}`));
  const dogLog = recording.doglog;
  if (told.doglog?.connected && DOGLOG[dogLog?.state]) {
    lines.push(make("small", { className: dogLog.state === "problem" ? "warn" : "", title: dogLog.problem || "" },
      DOGLOG[dogLog.state] + (dogLog.state === "problem" && dogLog.problem ? `: ${dogLog.problem}` : "")));
  }
  const keep = make("button", { className: "keep", title: "A kept recording is never deleted by itself", onclick: () => setKept(recording) }, recording.kept ? "★ Kept" : "☆ Keep");
  keep.setAttribute("aria-pressed", !!recording.kept);
  const beside = make("button", { className: "beside", title: "Choose two to see them side by side", onclick: () => choose(recording.id) }, "Compare");
  const link = make("a", { href: addressOf(recording), onclick: () => remember(recording.id) },
    film, make("div", { className: "words" }, make("b", {}, make("span", {}, clock(recording.started).slice(0, 5)), make("span", {}, nameOf(recording))), ...lines));
  link.setAttribute("aria-label", `${clock(recording.started).slice(0, 5)}, ${nameOf(recording)}`);
  if (recording.going_on) link.removeAttribute("href"); // Its films open when it has ended.
  const element = make("article", { className: "card" + (recording.going_on ? " now" : "") }, link, ...(recording.going_on ? [keep] : [keep, beside]));
  if (told.doglog?.connected && dogLog?.state === "problem") {
    element.append(make("button", { className: "doglog", onclick: () => tryAgain(recording) }, "Try again"));
  } else if (told.doglog?.connected && dogLog?.state === "registered" && dogLog.id) {
    element.append(make("button", { className: "doglog", onclick: () => openInDogLog(recording) }, "Open in DogLog Studio"));
  }
  element.dataset.id = recording.id;
  cards.set(recording.id, { madeOf, element });
  return element;
}

function show() {
  const main = $("main"), active = document.activeElement, focused = active?.closest?.(".card")?.dataset.id, which = active?.className;
  const shown = all.filter(fits), evenings = new Map();
  for (const recording of shown) {
    if (!evenings.has(recording.day)) evenings.set(recording.day, []);
    evenings.get(recording.day).push(recording);
  }
  const scrolled = main.scrollTop;
  main.replaceChildren(...[...evenings].map(([day, recordings]) => {
    const seconds = recordings.reduce((sum, recording) => sum + (recording.going_on ? 0 : recording.seconds), 0);
    const codes = new Set(recordings.map(codeOf).filter(Boolean));
    const words = [plural(recordings.length, "recording"), `${seconds < 90 ? plural(Math.round(seconds), "second") : plural(Math.round(seconds / 60), "minute")} of film`,
      codes.size > 1 && `${codes.size} versions of the code`];
    return make("section", {}, make("header", {}, make("h2", {}, dayName(day)), make("span", {}, words.filter(Boolean).join(", "))),
      make("div", { className: "cards" }, ...recordings.map(cardOf)));
  }));
  if (!shown.length) main.append(nothing());
  main.append(foot());
  main.scrollTop = scrolled;
  for (const id of cards.keys()) if (!all.some(recording => recording.id === id)) cards.delete(id);
  mark();
  if (focused) {
    const card = cards.get(focused)?.element;
    (which && card?.querySelector("." + which) || card?.querySelector("a"))?.focus({ preventScroll: true });
  }
  if (findLast && all.length) {
    findLast = false;
    const card = cards.get(last)?.element;
    if (card?.isConnected) card.scrollIntoView({ block: "center" });
  }
}

function nothing() {
  if (all.length) {
    return make("div", { className: "empty" }, make("p", {}, "No recording fits."), make("button", { onclick: () => change({ q: "", kind: "", kept: false, alerts: false }) }, "Show all"));
  }
  return make("div", { className: "empty" }, make("p", {}, "Nothing has been recorded on this computer yet."),
    make("p", {}, told.choices?.enables ? "Enable the robot, and its first recording is here when it is disabled again."
      : "Matches and practice runs are recorded by themselves. Recording every enable can be turned on on the cameras page."),
    make("a", { href: "/", target: "galaxia-8791" }, "Open the cameras page"));
}

function foot() {
  const gigabytes = bytes => `${(bytes / 2 ** 30).toFixed(bytes < 10 * 2 ** 30 ? 1 : 0)} GB`;
  const words = told.keep_bytes ? `${gigabytes(told.used_bytes)} of ${gigabytes(told.keep_bytes)} used. The oldest that nobody kept are deleted first. `
    : `${gigabytes(told.used_bytes)} used. Nothing is deleted to make room. `;
  return make("p", { id: "foot" }, words, make("a", { href: "/", target: "galaxia-8791" }, "Change what is recorded"));
}

// Which card was opened last, and which are to be compared.
function mark() {
  for (const [id, { element }] of cards) {
    element.classList.toggle("last", id === last);
    element.classList.toggle("chosen", compare.includes(id));
    element.querySelector(".beside")?.setAttribute("aria-pressed", compare.includes(id));
  }
  document.body.classList.toggle("comparing", compare.length > 0);
  const [first, second] = compare.map(id => all.find(recording => recording.id === id));
  $("compare").hidden = !first;
  if (!first) return;
  const called = recording => `${nameOf(recording)} of ${clock(recording.started).slice(0, 5)}`;
  $("compare").replaceChildren(make("span", {}, second ? `${called(first)} beside ${called(second)}` : `${called(first)}, beside which one? Choose one more.`),
    ...(second ? [make("a", { className: "button", href: "/recordings/review?" + new URLSearchParams({ id: first.id, with: second.id }), onclick: () => remember(first.id) }, "Compare them")] : []),
    make("button", { onclick: () => { compare = []; mark(); } }, "Cancel"));
}

function choose(id) {
  compare = compare.includes(id) ? compare.filter(other => other !== id) : [...compare, id].slice(-2);
  mark();
}

function remember(id) {
  last = id;
  try { sessionStorage.setItem(LAST, id); } catch { }
  mark();
}

async function setKept(recording) {
  try {
    await send(`/recordings/${encodeURIComponent(recording.id)}/keep`, { kept: !recording.kept });
    await ask();
  } catch (problem) { say(problem.message); }
}

async function tryAgain(recording) {
  try {
    await send(`/recordings/${encodeURIComponent(recording.id)}/doglog`);
    await ask();
  } catch (problem) { say(problem.message); }
}

// In DogLog's program on this computer, and without that on its web page.
async function openInDogLog({ id, doglog: { link } }) {
  const answer = await send(`/recordings/${encodeURIComponent(id)}/studio`).catch(problem => ({ state: "problem", says: problem.message }));
  if (answer.state === "opening" || answer.state === "open") return say(answer.says || "DogLog Studio opens.");
  if (/^https:\/\/doglog\.studio\//.test(link || "")) window.open(link, "_blank", "noopener");
  else say(answer.says || "DogLog Studio does not open from here. Open it by hand and look for the run there.");
}

// The recording and the second somebody was last at, if this camera program remembers that.
async function goOn() {
  const { place } = await fetch("/recordings/timeline.json").then(answer => answer.ok ? answer.json() : {}).catch(() => ({}));
  const recording = place && all.find(one => one.id === place.id);
  $("go-on").hidden = !recording;
  if (!recording) return;
  $("go-on").textContent = `Go on at ${clock(recording.started).slice(0, 5)}, ${nameOf(recording)}`;
  $("go-on").href = `${addressOf(recording)}&at=${Number(place.at) || 0}`;
}

function say(text) {
  $("notice").textContent = text;
  $("notice").hidden = !text;
}

// Filters: in the address too, so that going back comes to the same list.

function change(what) {
  Object.assign(filter, what);
  const address = new URLSearchParams();
  for (const [name, value] of Object.entries(filter)) if (value) address.set(name, value === true ? "1" : value);
  history.replaceState(null, "", location.pathname + (address.size ? "?" + address : ""));
  showFilters();
  if (told) show();
  $("main").scrollTop = 0;
}

function showFilters() {
  if ($("search").value !== filter.q) $("search").value = filter.q;
  for (const button of $("kinds").children) button.setAttribute("aria-pressed", button.dataset.kind === filter.kind);
  $("kept").setAttribute("aria-pressed", filter.kept);
  $("alerts").setAttribute("aria-pressed", filter.alerts);
}

$("kinds").append(...KINDS.map(([kind, name]) => {
  const button = make("button", { onclick: () => change({ kind }) }, name);
  button.dataset.kind = kind;
  return button;
}));
$("search").oninput = () => change({ q: $("search").value });
$("kept").onclick = () => change({ kept: !filter.kept });
$("alerts").onclick = () => change({ alerts: !filter.alerts });

// Keys. Space and Enter are the Driver Station's, see viewer_bar.js.

bar.keys = [["Arrows", "Go from one to the next"], ["O", "Open it"], ["C", "Compare it"], ["S", "Keep it"], ["/", "Search"], ["Esc", "Leave the search"]];

let near = "";                 // The card that was pressed last: the arrows go on from there.

function step(key) {
  const list = [...document.querySelectorAll(".card")];
  const now = list.indexOf(document.activeElement.closest?.(".card"));
  if (!list.length) return;
  let next = now < 0 ? Math.max(list.findIndex(card => card.dataset.id === (near || last)), 0) : now + { ArrowRight: 1, ArrowLeft: -1 }[key];
  if (now >= 0 && (key === "ArrowUp" || key === "ArrowDown")) {
    // The nearest one in the next row, which can be another evening's.
    const at = list[now].getBoundingClientRect(), down = key === "ArrowDown" ? 1 : -1;
    next = now;
    for (let i = now + down, row = null; list[i]; i += down) {
      const place = list[i].getBoundingClientRect();
      if (Math.abs(place.top - at.top) < 5) continue;
      if (row !== null && Math.abs(place.top - row) > 5) break;
      if (row === null || Math.abs(place.left - at.left) < Math.abs(list[next].getBoundingClientRect().left - at.left)) next = i;
      row = place.top;
    }
  }
  const card = list[Math.min(Math.max(next, 0), list.length - 1)];
  const link = card.querySelector("a");
  if (!link.href) link.tabIndex = -1;
  link.focus({ preventScroll: true });
  card.scrollIntoView({ block: "nearest" });
}

document.addEventListener("keydown", event => {
  if (event.ctrlKey || event.altKey || event.metaKey) return;
  if (event.target === $("search")) {
    if (event.key === "Escape") $("search").blur();
    return;
  }
  const card = document.activeElement.closest?.(".card");
  if (event.key.startsWith("Arrow")) step(event.key);
  else if (event.key === "/") $("search").focus();
  else if (card && event.key.toLowerCase() === "o") card.querySelector("a").click();
  else if (card && event.key.toLowerCase() === "c") card.querySelector(".beside")?.click();
  else if (card && event.key.toLowerCase() === "s") card.querySelector(".keep").click();
  else return;
  event.preventDefault();
});

$("main").addEventListener("click", event => { near = event.target.closest(".card")?.dataset.id || near; });

// Asking

async function ask() {
  let answer;
  try {
    answer = await fetch("/recordings/library.json?" + new URLSearchParams({ known: version }), { signal: AbortSignal.timeout(8000) });
    if (!answer.ok) throw new Error(await answer.text());
  } catch {
    say("The camera program does not answer. The list comes back by itself when it runs again.");
    return;
  }
  const changed = answer.status !== 204;
  if (changed) {
    told = await answer.json();
    all = told.recordings;
    version = told.version;
    compare = compare.filter(id => all.some(recording => recording.id === id));
  }
  say(told.problem || told.choices?.enables && told.enables_problem || "");
  if (changed) show();
}

showFilters();
opens = await fetch("/recordings/grid", { method: "HEAD" }).then(answer => answer.ok ? "grid" : "review", () => "review");
await ask();
await goOn();
for (;;) {
  if (!document.hidden || !told) await ask();
  await new Promise(done => setTimeout(done, ASK_EVERY));
}

// The evening above the films: every recording as a block on the clock, the one that is open lit, and the ways from one to
// the next. A page that plays recordings has it with one call:
//
//   import { evening } from "/recordings/timeline.js";
//   const strip = evening({ place, now, open });
//
// place: the element that the strip goes right after. now(): { id, at, end, playing, alone }, or null while nothing is
// open; alone is false where nothing should play on, as when two recordings are compared. open(id, { at, play }): open
// this one. The strip asks now() again and again, and so sees for itself that another one was opened or that one ended.
//
// The keys are n and p, or Page Down and Page Up. Space and Enter are the Driver Station's, which hears them from any window.

const LONG_GAP = 300;     // Seconds. A longer break is drawn as short as its length can be written on it.
const GAP_SHARE = 0.2;    // Between recordings the clock runs five times as fast, to leave the room to what there is to see.
const LEAST_BLOCK = 16;   // Pixels, to hit it with a mouse.
const BREAK = 46;         // A long break needs this for its words.
const FLAG = 16;          // And new code this.
const PLAY_ON_AFTER = 3;  // Seconds between the end of one and the start of the next, to stay if one wants to.

const query = new URLSearchParams(location.search);

async function ask(address, patience = 5000) {
  const response = await fetch(address, { signal: AbortSignal.timeout(patience), cache: "no-store" });
  if (!response.ok) throw new Error(`${address}: ${response.status}`);
  return response.json();
}

// Back to where one was. This runs before the page's own code, which then opens what the address asks for.
let cameBack = false;
const reloaded = performance.getEntriesByType("navigation")[0]?.type === "reload";
if (!location.search || reloaded && query.get("id") && !query.has("at") && !query.has("with")) {
  try {
    const { place } = await ask("/recordings/timeline.json", 1500);
    if (place && (!location.search || place.id === query.get("id"))) {
      history.replaceState(null, "", "?" + new URLSearchParams({ id: place.id, at: place.at }));
      cameBack = !query.has("id");
    }
  } catch { } // Then the page opens what it would have opened.
}

const kept = {
  get(key, otherwise) { try { return JSON.parse(localStorage.getItem("evening." + key)) ?? otherwise; } catch { return otherwise; } },
  set(key, value) { try { localStorage.setItem("evening." + key, JSON.stringify(value)); } catch { } },
};

// Everything given as a child is text or an element, never markup: names come from other computers.
function make(tag, properties = {}, ...children) {
  const element = document.createElement(tag);
  for (const [key, value] of Object.entries(properties)) {
    if (key in element) element[key] = value; else element.setAttribute(key, value);
  }
  element.append(...children.filter(child => child != null));
  return element;
}

const clock = (at, more = {}) => new Date(at).toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit", ...more });
const length = seconds => seconds < 60 ? `${Math.round(seconds)} s` : `${Math.floor(seconds / 60)}:${String(Math.floor(seconds % 60)).padStart(2, "0")} min`;
const many = count => count === 1 ? "1 recording" : `${count} recordings`;
const short = seconds => seconds < 3600 ? `${Math.round(seconds / 60)} min` : `${Math.floor(seconds / 3600)}:${String(Math.floor(seconds % 3600 / 60)).padStart(2, "0")} h`;
// The day as it is called here. Noon, so that no time zone makes another day of it.
const dayName = day => new Date(day + "T12:00:00").toLocaleDateString("en-GB", { weekday: "short", day: "numeric", month: "short", year: "numeric" });

const LOOK = `
  :host { display: block; position: relative; z-index: 3; flex: none; background: var(--bg-2); border-bottom: 1px solid var(--line); color: var(--text); font: 14px/1.4 var(--font); }
  :host([hidden]) { display: none; }
  * { box-sizing: border-box; }
  [hidden] { display: none !important; }
  .top { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 10px; padding: 7px 16px 0; }
  button, select { font: inherit; color: inherit; background: var(--panel-2); border: 1px solid var(--line-2); border-radius: var(--radius); padding: 4px 11px; }
  button { cursor: pointer; font-weight: 500; white-space: nowrap; }
  button:hover { border-color: var(--muted); }
  :focus-visible { outline: 3px solid var(--brand-text); outline-offset: 1px; }
  label { display: flex; align-items: center; gap: 6px; color: var(--muted); white-space: nowrap; }
  input { accent-color: var(--brand); width: 16px; height: 16px; margin: 0; }
  #says { flex: 1 1 260px; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-variant-numeric: tabular-nums; }
  #says small { color: var(--muted); font-size: 13px; }
  #next-up { display: flex; align-items: center; gap: 8px; color: var(--amber); }
  #scroll { overflow: auto hidden; margin: 5px 16px 6px; scrollbar-width: thin; }
  #line { position: relative; height: 58px; min-width: 100%; }
  #line > * { position: absolute; }
  .block { top: 6px; height: 28px; padding: 0; border-radius: 5px; border: 1px solid var(--line-2); background: var(--panel-2); overflow: hidden; }
  .block.match { background: #24424d; } .block.hand { background: #33404a; border-style: dashed; }
  .block:hover { border-color: var(--text); }
  .block:disabled { cursor: default; border-color: var(--line); color: var(--faint); background: repeating-linear-gradient(45deg, var(--panel-2) 0 6px, var(--panel) 6px 12px); }
  .block[aria-current] { background: var(--brand-fill); border: 2px solid var(--text); }
  .block i { position: absolute; bottom: 1px; width: 2px; height: 9px; margin-left: -1px; background: var(--muted); pointer-events: none; }
  .block i.marked { background: var(--text); } .block i.alert { background: var(--amber); width: 3px; } .block i.error, .block i.foul { background: var(--red); width: 3px; }
  .block u { position: absolute; top: 0; bottom: 0; width: 2px; margin-left: -1px; background: #fff; pointer-events: none; }
  .sign { top: -1px; width: 12px; height: 8px; line-height: 8px; font-size: 9px; text-align: center; pointer-events: none; }
  .sign.trouble { color: var(--red); } .sign.kept { color: var(--amber); }
  .clip { top: 36px; height: 7px; padding: 0; border-radius: 3px; border: 0; background: var(--line-2); }
  .clip[aria-current] { background: var(--text); }
  .break { top: 12px; text-align: center; color: var(--faint); font-size: 11px; pointer-events: none; white-space: nowrap; }
  .code { top: 0; width: 14px; height: 36px; padding: 0; border: 0; background: none; color: #b79cf0; font-size: 11px; line-height: 12px; border-radius: 0; }
  .code::after { content: ""; position: absolute; left: 6px; top: 13px; bottom: 0; border-left: 2px dashed #b79cf0; }
  .hour { top: 43px; color: var(--faint); font-size: 11px; line-height: 14px; pointer-events: none; font-variant-numeric: tabular-nums; }
  #picture { position: absolute; top: 100%; width: 160px; height: 90px; border: 2px solid var(--line-2); border-radius: var(--radius-s); background: var(--ink); box-shadow: var(--shadow); pointer-events: none; }
  .nothing { color: var(--muted); top: 12px; }
  @media (max-width: 700px) { .top { padding: 7px 10px 0; } #scroll { margin: 5px 10px 6px; } }
  /* In a low window all is on one line, to leave the room to the films. What is said comes over them, and only for a while. */
  @media (max-height: 799px) {
    :host { display: flex; align-items: center; gap: 6px; height: 34px; padding: 0 10px; font-size: 13px; }
    /* A page can have it beside its title: then it is only the blocks and the two buttons. */
    :host([narrow]) { height: 32px; padding: 0; border: 0; background: none; }
    :host([narrow]) :is(label, #day) { display: none; }
    .top { display: contents; }
    .long, #newest, .hour { display: none; }
    .top button, select { padding: 2px 8px; }
    #by { width: 92px; } #day { width: 118px; }
    #scroll { flex: 1 1 0; min-width: 0; margin: 0; scrollbar-width: none; order: 1; }
    #play-on, #day { order: 2; }
    #line { height: 32px; }
    .block { top: 7px; height: 19px; } .sign { top: -1px; } .clip { top: 27px; height: 4px; } .break { top: 8px; } .code { top: 0; height: 26px; }
    #says, #next-up { position: absolute; top: 100%; left: 10px; max-width: calc(100% - 20px); width: max-content; padding: 5px 10px; background: var(--panel); border: 1px solid var(--line-2); border-radius: 0 0 var(--radius) var(--radius); }
    :host(:not([talks])) #says { display: none; }
  }`;

export function evening({ place, now, open }) {
  const host = make("galaxia-evening", { role: "region", "aria-label": "The evening's recordings" }), root = host.attachShadow({ mode: "open" });
  const before = make("button", { ariaLabel: "Previous", title: "The one before (key P or Page Up)" }, "◂", make("span", { className: "long" }, " Previous"));
  const after = make("button", { ariaLabel: "Next", title: "The next one (key N or Page Down)" }, make("span", { className: "long" }, "Next "), "▸");
  const by = make("select", { id: "by", ariaLabel: "Which one is next", title: "What Previous and Next stop at" },
    make("option", { value: "any" }, "every recording"), make("option", { value: "auto" }, "same autonomous"),
    make("option", { value: "trouble" }, "brownout or alert"), make("option", { value: "kept" }, "kept"));
  const newest = make("button", { id: "newest", title: "The newest recording there is" }, "Newest");
  const says = make("div", { id: "says", role: "status" }), nextUp = make("div", { id: "next-up", hidden: true });
  const playOn = make("input", { type: "checkbox" }), day = make("select", { id: "day", ariaLabel: "Evening" });
  const line = make("div", { id: "line" }), scroll = make("div", { id: "scroll" }, line);
  root.append(make("style", {}, LOOK),
    make("div", { className: "top" }, before, after, make("label", {}, make("span", { className: "long" }, "through"), by), newest, says, nextUp,
      make("label", { id: "play-on", title: "At the end of one recording the next one starts by itself" }, playOn, "Play on"), day), scroll);
  host.hidden = true; // Until there is something to show: an older camera program has none of this.
  place.after(host);

  by.value = kept.get("by", "any");
  playOn.checked = kept.get("playOn", true);

  let told = null;       // The evening that is shown.
  let browsed = "";      // The day that somebody chose to look at, which need not be the open one's.
  let was = null;        // now(), a moment ago.
  let waiting = null;    // The next one, before it plays.
  let head = null;       // Where the open one is, in its block.
  let saved = "", savedAt = 0, going = false, sayUntil = 0, drawn = "";

  const block = id => told?.recordings.find(one => one.id === id);

  function say(...what) {
    says.replaceChildren(...what);
    says.title = says.textContent;
  }

  // For a while in place of what is said about the open one.
  function sayNow(text) {
    say(text);
    host.setAttribute("talks", "");
    sayUntil = performance.now() + 6000;
  }

  function describe() {
    if (performance.now() < sayUntil) return;
    host.removeAttribute("talks");
    const one = was && block(was.id);
    if (!one) return say(told?.reading ? make("small", {}, `Looking through ${many(told.reading)}`) : "");
    const more = [one.gap_words && `${one.gap_words}`, one.autos.length && `autonomous ${one.autos.join(", ")}`,
      one.new_code && "new code", one.code, ...one.trouble, told.reading && `looking through ${many(told.reading)}`];
    const text = more.filter(Boolean).join(" · ");
    say(`${clock(one.started, { second: "2-digit" })} ${one.name}, ${length(one.seconds)}  `, make("small", {}, text));
  }

  // ---- The strip

  function wordsOf(one) {
    return [`${clock(one.started, { second: "2-digit" })} ${one.name}, ${length(one.seconds)}`,
      one.going_on && "It is still being recorded",
      one.gap_words && `${one.gap_words[0].toUpperCase()}${one.gap_words.slice(1)}`, one.kept && "Kept",
      one.autos.length && `Autonomous: ${one.autos.join(", ")}`, one.code && `Code: ${one.code}`, ...one.trouble,
      one.films ? `${one.films} camera${one.films > 1 ? "s" : ""}` : "No film, only the robot's data"].filter(Boolean).join("\n");
  }

  // Where each block goes, as [{ one, left, width, gap }]: in the order and with the lengths of the clock, breaks drawn shorter, and
  // no block too narrow.
  function places(blocks, room) {
    const widths = scale => {
      let left = 0;
      const found = blocks.map(one => {
        const gap = Math.max(one.gap ?? 0, 0), long = gap > LONG_GAP;
        const space = (one.gap == null ? 0 : long ? BREAK : Math.max(gap * scale * GAP_SHARE, 3)) + (one.new_code ? FLAG : 0);
        const width = Math.max(one.seconds * scale, LEAST_BLOCK);
        const result = { one, left: left + space, width, space, long };
        left += space + width;
        return result;
      });
      return [found, left];
    };
    let low = 0, high = 8;
    for (let i = 0; i < 24; i++) {
      const middle = (low + high) / 2;
      if (widths(middle)[1] > room) high = middle; else low = middle;
    }
    // Where not all fit, the strip can be moved, and what is short can still be told from what is long.
    return widths(Math.max(low, 0.12));
  }

  function draw() {
    if (!told) return;
    const room = scroll.clientWidth;
    const state = JSON.stringify([told.recordings, told.codes, told.day, room, was?.id]);
    if (state === drawn) return;
    drawn = state;
    head = null;
    const inside = [], blocks = told.recordings.filter(one => one.kind !== "clip");
    const [spots, whole] = places(blocks, room);
    line.style.width = `${Math.max(whole, 0)}px`;
    let labelled = -100, current = null;
    for (const { one, left, width, space, long } of spots) {
      const button = make("button", { className: `block ${one.kind}`, title: wordsOf(one), ariaLabel: wordsOf(one).replaceAll("\n", ", "), disabled: one.going_on });
      button.style.left = `${left}px`;
      button.style.width = `${width}px`;
      button.dataset.id = one.id;
      for (const { at, kind } of one.ticks) {
        const tick = make("i", { className: kind });
        tick.style.left = `${Math.min(Math.max(at / Math.max(one.seconds, 0.1), 0), 1) * 100}%`;
        button.append(tick);
      }
      if (one.id === was?.id) {
        current = button;
        button.setAttribute("aria-current", "true");
        button.append(head = make("u"));
      }
      inside.push(button);
      const signs = [one.trouble.length && ["trouble", "▲"], one.kept && ["kept", "★"]].filter(Boolean);
      signs.forEach(([name, sign], i) => {
        const mark = make("span", { className: `sign ${name}`, ariaHidden: "true" }, sign);
        mark.style.left = `${left + i * 11}px`;
        inside.push(mark);
      });
      const code = one.new_code && told.codes.find(change => change.before === one.id);
      if (code) {
        const text = [`New code: ${code.code}`, `From ${clock(code.at)}`, code.message, code.note].filter(Boolean).join("\n");
        const flag = make("button", { className: "code", title: text, ariaLabel: text.replaceAll("\n", ", ") }, "◆");
        flag.style.left = `${left - FLAG + 1}px`;
        flag.onclick = () => sayNow(text.replaceAll("\n", " · "));
        inside.push(flag);
      }
      if (long) {
        const broken = make("span", { className: "break" }, short(one.gap));
        broken.style.left = `${left - space}px`;
        broken.style.width = `${space - (one.new_code ? FLAG : 0)}px`;
        inside.push(broken);
      }
      if (left - labelled > 46) {
        const hour = make("span", { className: "hour" }, clock(one.started));
        hour.style.left = `${left}px`;
        inside.push(hour);
        labelled = left;
      }
    }
    // A clip is under the recording that it was cut from, or that went on at its time.
    for (const one of told.recordings.filter(one => one.kind === "clip" && !one.going_on)) {
      const started = Date.parse(one.started), under = spots.findLast(spot => Date.parse(spot.one.started) <= started + 100);
      const button = make("button", { className: "clip", title: `Clip: ${wordsOf(one)}`, ariaLabel: `Clip: ${wordsOf(one).replaceAll("\n", ", ")}` });
      const share = under ? Math.min((started - Date.parse(under.one.started)) / 1000 / Math.max(under.one.seconds, 1), 1) : 0;
      button.style.left = `${under ? under.left + share * Math.max(under.width - 12, 0) : 0}px`;
      button.style.width = `${Math.max(under ? one.seconds / Math.max(under.one.seconds, 1) * under.width : 0, 12)}px`;
      button.dataset.id = one.id;
      if (one.id === was?.id) button.setAttribute("aria-current", "true");
      inside.push(button);
    }
    if (!blocks.length) inside.push(make("span", { className: "nothing" }, "Nothing was recorded on this evening."));
    // A focus that somebody has with the keyboard stays where it was.
    const focused = root.activeElement?.dataset.id;
    line.replaceChildren(...inside);
    if (focused) line.querySelector(`[data-id="${CSS.escape(focused)}"]`)?.focus({ preventScroll: true });
    if (current && draw.shown !== was.id) {
      draw.shown = was.id;
      const left = current.offsetLeft - (scroll.clientWidth - current.offsetWidth) / 2;
      scroll.scrollLeft = left;
    }
  }

  function showDays() {
    const text = JSON.stringify(told.days);
    if (showDays.told !== text) {
      showDays.told = text;
      day.replaceChildren(...told.days.map(one => make("option", { value: one.day }, `${dayName(one.day)} (${one.count})`)));
    }
    if (!told.days.some(one => one.day === told.day)) day.prepend(make("option", { value: told.day }, dayName(told.day)));
    day.value = told.day;
  }

  let asking = 0;
  async function refresh() {
    const mine = ++asking, wanted = new URLSearchParams(browsed ? { day: browsed } : was ? { id: was.id } : {});
    let answer;
    try {
      answer = await ask(`/recordings/timeline.json?${wanted}`);
    } catch {
      return; // What was shown stays. The page itself says when the camera program does not answer.
    }
    if (mine !== asking) return;
    told = answer;
    host.hidden = false;
    showDays();
    draw();
    describe();
  }

  // ---- A small picture of the moment under the mouse, where the camera program has them

  const picture = make("div", { id: "picture", hidden: true, ariaHidden: "true" });
  root.append(picture);
  const previewsOf = import("/recordings/preview.js").then(module => module.previews, () => null);
  const pictures = new Map(); // By recording: a promise of its small pictures.
  let over = null;

  async function peek(event) {
    const button = event.target.closest?.(".block");
    over = button?.disabled ? null : button;
    const mine = over, one = mine && block(mine.dataset.id), previews = one && await previewsOf;
    if (!previews) { picture.hidden = true; return; }
    if (!pictures.has(one.id)) pictures.set(one.id, previews(one.id).catch(() => null));
    const small = await pictures.get(one.id);
    if (over !== mine || !mine.isConnected) return;
    const box = mine.getBoundingClientRect(), at = Math.min(Math.max((event.clientX - box.left) / box.width, 0), 1) * one.seconds;
    const camera = one.cameras.find(name => small?.show(picture, name, at));
    picture.hidden = !camera;
    if (!camera) pictures.delete(one.id); // It may be made in a moment.
    const strip = host.getBoundingClientRect();
    picture.style.left = `${Math.min(Math.max(event.clientX - strip.left - picture.offsetWidth / 2, 0), strip.width - picture.offsetWidth)}px`;
  }

  line.addEventListener("pointermove", event => { if (event.pointerType === "mouse") peek(event); });
  line.addEventListener("pointerleave", () => { over = null; picture.hidden = true; });

  // ---- From one to the next

  async function goTo(id, what = {}) {
    stay();
    if (going) return;
    going = true;
    browsed = "";
    try {
      await open(id, what);
    } catch (problem) {
      sayNow(`It could not be opened: ${problem.message}`);
    }
    going = false;
    look();
  }

  async function step(direction, id) {
    const wanted = new URLSearchParams({ [direction > 0 ? "after" : "before"]: id, by: by.value });
    return ask(`/recordings/timeline.json?${wanted}`);
  }

  async function go(direction) {
    const from = now();
    if (!from || going) return;
    stay();
    let found;
    try { found = await step(direction, from.id); } catch { return sayNow("The camera program on this computer does not answer."); }
    if (!found.recording) return sayNow(found.words);
    await goTo(found.recording.id, { play: from.playing });
    if (!found.same_evening) sayNow(`${dayName(browsedDay(found.recording))}, ${found.words}`);
  }

  // An evening goes on after midnight, until five.
  function browsedDay({ started }) {
    const at = new Date(Date.parse(started) - 5 * 3600 * 1000);
    return [at.getFullYear(), at.getMonth() + 1, at.getDate()].map(number => String(number).padStart(2, "0")).join("-");
  }

  function stay() {
    if (waiting) clearInterval(waiting.timer);
    waiting = null;
    nextUp.hidden = true;
  }

  async function ended(id) {
    if (!playOn.checked || block(id)?.kind === "clip") return;
    let found;
    try { found = await step(1, id); } catch { return; }
    const still = now();
    if (still?.id !== id || still.playing || going) return;
    if (!found.recording) return sayNow(found.words);
    if (!found.same_evening) return sayNow("That was the last one of this evening.");
    let left = PLAY_ON_AFTER;
    const words = make("span"), tell = () => { words.textContent = `${clock(found.recording.started)}, ${found.words}: in ${left} s`; };
    nextUp.replaceChildren(words, make("button", { onclick: stay }, "Stay here"));
    nextUp.hidden = false;
    tell();
    waiting = { at: still.at, timer: setInterval(() => {
      if (--left > 0) return tell();
      goTo(found.recording.id, { play: true });
    }, 1000) };
  }

  // ---- Where one is

  function keep(state, leaving = false) {
    if (!block(state.id)) return; // Not known to the timeline, or not yet.
    const here = JSON.stringify({ id: state.id, at: Math.round(state.at * 10) / 10 });
    if (here === saved) return;
    saved = here;
    savedAt = performance.now();
    fetch("/recordings/place", { method: "POST", headers: { "Content-Type": "application/json" }, body: here, keepalive: leaving }).catch(() => {});
  }

  function look() {
    const state = now();
    if (!state) return;
    const before = was;
    was = state;
    if (before?.id !== state.id) {
      if (waiting) stay();
      sayUntil = 0;
      draw();
      refresh();
      if (cameBack) {
        cameBack = false;
        sayNow("Back where you were.");
      }
    } else if (before.playing && !state.playing && state.alone && state.at >= state.end - 0.15) {
      ended(state.id);
    } else if (waiting && (state.playing || Math.abs(state.at - waiting.at) > 0.2 || !state.alone)) {
      stay(); // Somebody looks at something in this one.
    }
    const one = block(state.id);
    if (head && one) head.style.left = `${Math.min(Math.max(state.at / Math.max(one.seconds, 0.1), 0), 1) * 100}%`;
    if (performance.now() - savedAt > (state.playing ? 5000 : 1000)) keep(state);
    describe();
  }

  before.onclick = () => go(-1);
  after.onclick = () => go(1);
  newest.onclick = async () => {
    try {
      const answer = await ask("/recordings/timeline.json");
      const last = answer.recordings.findLast(one => !one.going_on && one.kind !== "clip");
      if (last) goTo(last.id);
    } catch { sayNow("The camera program on this computer does not answer."); }
  };
  by.onchange = () => { kept.set("by", by.value); stay(); };
  playOn.onchange = () => { kept.set("playOn", playOn.checked); if (!playOn.checked) stay(); };
  day.onchange = () => { browsed = day.value; refresh(); };
  line.onclick = event => {
    const id = event.target.closest("[data-id]")?.dataset.id;
    if (id) goTo(id);
  };
  // In a low window it has no bar to pull.
  scroll.addEventListener("wheel", event => {
    if (event.ctrlKey || event.shiftKey || event.deltaX || scroll.scrollWidth <= scroll.clientWidth) return;
    event.preventDefault();
    scroll.scrollLeft += event.deltaY;
  }, { passive: false });
  // After a click with the mouse nothing here keeps the keyboard: Space and Enter are not for this page.
  root.addEventListener("click", event => { if (event.detail) root.activeElement?.blur(); });
  for (const select of [by, day]) select.addEventListener("change", () => select.blur());

  document.addEventListener("keydown", event => {
    if (event.ctrlKey || event.metaKey || event.altKey || event.defaultPrevented) return;
    if (event.composedPath()[0].matches?.("select, textarea, [contenteditable], input:not([type=checkbox])")) return;
    const direction = { n: 1, N: 1, PageDown: 1, p: -1, P: -1, PageUp: -1 }[event.key];
    if (!direction) return;
    event.preventDefault();
    if (!event.repeat) go(direction);
  });
  addEventListener("pagehide", () => { const state = now(); if (state) keep(state, true); });
  new ResizeObserver(() => { host.toggleAttribute("narrow", host.clientWidth < 700); draw(); }).observe(host);

  setInterval(look, 250);
  setInterval(() => { if (!document.hidden) refresh(); }, 5000);
  look();
  refresh();
  return { go };
}

// "In step?" on the DogLog page: what of the recordings is where, what can be mended, and sending the older ones.
// It draws itself into <div id="doglog-repair">, and doglog/repair answers it.
import { clock, getJSON, make, repeat, send } from "/static/common.js";

const ADDRESS = "/recordings/doglog/";
const place = document.getElementById("doglog-repair");
const megabytes = bytes => `${Math.round(bytes / 2 ** 20)} MB`;
const day = at => `${new Date(at).toLocaleDateString("en-GB")} ${clock(at).slice(0, 5)}`;

const problem = make("p", { className: "problem" });
problem.setAttribute("role", "alert");
const check = make("button", { onclick: () => ask("check") }, "Compare now");
const checked = make("span", { className: "muted" });
const findings = make("div"), rows = make("div"), push = make("div");
const chosen = new Map();  // Ticks that somebody changed. Without that, all are ticked but what somebody took off in Studio.
const ticked = one => chosen.get(one.id) ?? !one.optional;
let drawn = {}, state = null;

if (place) {
  place.append(
    make("h2", {}, "In step?"),
    make("p", {}, "Compares the recordings on this computer, the files in your storage and DogLog's list. Nothing here deletes a file."),
    make("p", { className: "buttons" }, check, " ", checked), problem, findings, rows, push);
  repeat(look);
}

async function look() {
  try {
    state = await getJSON(ADDRESS + "repair.json");
  } catch {
    place.hidden = !state;  // An older camera program does not know this address.
    if (state) problem.textContent = "The camera program does not answer.";
    return 5000;
  }
  place.hidden = false;
  draw();
  return state.busy ? 700 : state.push.on ? 2000 : 5000;
}

async function ask(what, more) {
  try {
    state = await send(ADDRESS + what, more);
    draw();
    // Soon again: the next regular look may be seconds away.
    setTimeout(() => look().catch(console.error), 500);
  } catch (refused) {
    problem.textContent = refused.message;
  }
}

// Draws a part again only when it changed, so that a click or a tick on it is not lost.
function part(element, what, children) {
  const now = JSON.stringify(what);
  if (drawn[element.dataset.part ||= Object.keys(drawn).length] === now) return;
  drawn[element.dataset.part] = now;
  element.replaceChildren(...children());
}

function draw() {
  const { connected, busy, report, repaired } = state;
  problem.textContent = state.problem || "";
  check.disabled = !connected || !!busy;
  checked.textContent = busy === "checking" ? "Comparing…" : busy ? "Mending…" : state.checked_at ? `Compared ${day(state.checked_at)}` : "";
  part(findings, [report?.problem, report?.note, report?.findings, repaired, busy], () => connected && report ? drawFindings(report, repaired, busy) : []);
  part(rows, [report?.rows, report?.foreign], () => connected && report ? drawRows(report) : []);
  part(push, [connected, state.push], () => connected ? drawPush(state.push) : []);
}

function drawFindings(report, repaired, busy) {
  const parts = [];
  if (repaired) {
    const words = [`${repaired.done} mended.`];
    if (repaired.asked) words.push(`To be sent again: ${repaired.asked}.`);
    if (repaired.changed) words.push(`${repaired.changed} had changed meanwhile and were left.`);
    parts.push(make("p", {}, words.join(" ")));
    for (const { id, why } of repaired.failed) parts.push(make("p", { className: "problem" }, `Not mended: ${id.split(":")[1]}. ${why}`));
  }
  if (report.problem) parts.push(make("p", { className: "problem" }, report.problem));
  if (!report.findings.length) {
    if (!report.problem) parts.push(make("p", {}, "Everything that was sent is in step."));
    return parts;
  }
  const mend = make("button", { className: "main" });
  const wanted = () => report.findings.filter(one => one.fix && ticked(one)).map(one => one.id);
  const count = () => {
    mend.textContent = `Mend ${wanted().length} chosen`;
    mend.disabled = !!busy || !wanted().length;
  };
  mend.onclick = () => ask("repair", { ids: wanted() });
  if (report.note) {
    parts.push(make("p", {}, report.note, " ", make("button", { onclick: () => {
      for (const one of report.findings) chosen.set(one.id, true);
      for (const tick of list.querySelectorAll("input")) tick.checked = true;
      count();
    } }, "Choose all")));
  }
  const list = make("ul", { style: "list-style: none; padding: 0; display: grid; gap: 10px" }, ...report.findings.map(one => {
    const words = [make("b", {}, one.path || one.recording), make("br"), one.says];
    if (!one.fix) return make("li", {}, ...words);
    const tick = make("input", { type: "checkbox", checked: ticked(one) });
    tick.onchange = () => { chosen.set(one.id, tick.checked); count(); };
    return make("li", {}, make("label", {}, tick, " ", ...words, make("br"), make("i", {}, one.fix)));
  }));
  count();
  parts.push(list);
  if (report.findings.some(one => one.fix)) parts.push(make("p", { className: "buttons" }, mend));
  return parts;
}

function drawRows({ rows: all, foreign }) {
  const parts = [];
  if (all.length) {
    const cell = text => make("td", { style: "padding-right: 14px" }, text);
    parts.push(make("details", {}, make("summary", {}, `All ${all.length} recordings`), make("table", {},
      make("thead", {}, make("tr", {}, ...["When", "Recording", "Here", "In the storage", "In DogLog", "State"].map(name => make("th", { scope: "col", style: "text-align: left; padding-right: 14px" }, name)))),
      make("tbody", {}, ...all.map(row => {
        const of = row.recording ? ` of ${row.wanted}` : "";
        return make("tr", {}, cell(row.recording ? day(row.started) : ""), cell((row.kept ? "★ " : "") + row.name), cell(row.recording ? megabytes(row.here_bytes) : "no"),
          cell(row.in_storage + of), cell(row.in_doglog + of), cell(row.why ? `${row.state}: ${row.why}` : row.state));
      })))));
  }
  if (foreign) parts.push(make("p", { className: "muted" }, `${foreign} other files in the storage or in DogLog are not Galaxia's, and are left alone.`));
  return parts;
}

function drawPush({ on, days, now, sent, waiting, why, problem: trouble }) {
  const parts = [make("h3", {}, "Older recordings")];
  if (on) {
    parts.push(make("p", {}, `${sent} sent, ${waiting} to go. ${now ? `Now: ${now}.` : ""} ${why || ""}`),
      make("p", { className: "buttons" }, make("button", { onclick: () => ask("push", { on: false }) }, "Stop sending older ones")));
    return parts;
  }
  const last = make("input", { type: "number", min: 0, max: 3650, step: 1, value: days, required: true });
  parts.push(make("p", {}, "Recordings from before DogLog was connected go up only when you ask for it. The newest go first, nothing leaves the storage for them, and it waits while you stream or record."),
    make("p", { className: "buttons" }, make("label", {}, "Only the last ", last, " days (0 for all) "),
      make("button", { onclick: () => { if (last.reportValidity()) ask("push", { on: true, days: Number(last.value) }); } }, "Send older recordings")));
  if (sent || why || trouble) parts.push(make("p", { className: trouble ? "problem" : "" }, [sent ? `${sent} sent.` : "", why, trouble].filter(Boolean).join(" ")));
  return parts;
}

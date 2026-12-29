// The page "DogLog": see doglog_page.go.
import { $, getJSON, make, repeat, send } from "/static/common.js";

let state = null, filled = "", opened = null, hurry = false;

const complain = text => { $("problem").textContent = text || ""; $("problem").hidden = !text; };

// Does what a button asks for, and says what went wrong.
async function act(button, address, what) {
  button.disabled = true;
  complain("");
  try {
    state = await send(address, what);
    show();
    return true;
  } catch (reason) {
    complain(reason.message);
    return false;
  } finally {
    button.disabled = false;
    show();
  }
}

// Which step a check belongs to, so that what to do stands where one does it.
const stepOf = { reach: "step-bucket", open: "step-token", cors: "step-cors", write: "step-token", key: "step-studio", cloud: "step-studio", run: "step-check" };
const words = { ok: "Works", warning: "Look here", failed: "Not yet", running: "Trying…", waiting: "Waits" };

function fault(step) {
  return make("div", { className: "fault " + step.state }, make("b", {}, step.says), step.fix);
}

function showSteps() {
  const { settings, check, credentials } = state, steps = check.steps ?? [];
  const went = id => ["ok", "warning"].includes(steps.find(step => step.id === id)?.state) || !!settings.checked_at;
  const fine = id => steps.find(step => step.id === id)?.state === "ok" || !steps.length && !!settings.checked_at;
  const done = {
    "step-team": went("cloud"), "step-bucket": went("open"), "step-cors": fine("cors"), "step-token": credentials && went("write"),
    "step-studio": went("cloud"), "step-check": !!settings.checked_at, "step-on": settings.on,
  };
  // The page cannot see the first steps being done. The team is known once Studio's key is there.
  let next = Object.keys(done).find(id => !done[id] && !(id === "step-team" && settings.storage.kind) &&
    !(id === "step-cors" && settings.checked_at));
  for (const [id, is] of Object.entries(done)) {
    const step = $(id);
    step.classList.toggle("done", is);
    step.classList.toggle("next", id === next);
    for (const old of step.querySelectorAll(":scope > .fault")) old.remove();
  }
  for (const step of steps) {
    if (step.says && stepOf[step.id] !== "step-check") $(stepOf[step.id]).append(fault(step));
  }
  $("checks").replaceChildren(...steps.map(step => make("li", { className: step.state }, make("b", {}, words[step.state]),
    make("span", {}, step.title), ...(step.says ? [make("div", {}, step.says + " ", make("span", {}, step.fix ?? ""))] : []))));
  $("check").disabled = !state.can || !settings.storage.kind || check.running;
  $("checked").textContent = check.running ? "This takes up to a minute." : !settings.storage.kind ? "First save the bucket in step 4." :
    settings.checked_at ? "It last worked " + new Date(settings.checked_at).toLocaleString("en-GB") + "." : "";
  $("on").disabled = !state.can || !settings.checked_at || settings.on || check.running;
  $("on-says").textContent = settings.on ? "It is on." : settings.checked_at ? "" : "First \"Check everything\" has to work.";
}

// What was typed stays, whatever comes meanwhile: the fields are filled only when the saved storage is another one.
function showStorage() {
  const { storage } = state.settings, now = JSON.stringify(storage);
  if (filled !== now) {
    filled = now;
    const account = /^https:\/\/([0-9a-f]{32})\.r2\.cloudflarestorage\.com$/.exec(storage.endpoint ?? "")?.[1];
    $("account").value = account ?? storage.endpoint ?? "";
    $("bucket").value = storage.bucket ?? "";
    $("root").value = storage.root ?? "";
    const other = !!storage.endpoint && !account;
    $("studio-r2").hidden = other;
    $("studio-other").hidden = !other;
    const put = (name, text) => { for (const element of document.querySelectorAll("#step-studio ." + name)) element.textContent = text; };
    put("account", account ?? "");
    put("endpoint", storage.endpoint ?? "");
    put("bucket", storage.bucket ?? "");
    put("root", storage.root || "leave it empty");
  }
  $("token-kept").hidden = !state.credentials;
  $("forget").hidden = !storage.kind && !state.damaged;
}

// As doglog/runs writes it when nobody chose another name.
const shownAs = name => (name[0].toUpperCase() + name.slice(1)).replaceAll("-", " ");

let cameras = null;
async function showNames() {
  if (cameras) return;
  const list = await getJSON("/cameras.json").catch(() => null);
  if (!list) return;
  const known = new Set(Object.keys(state.settings.camera_names ?? {}));
  for (const camera of list.cameras ?? list) known.add(camera.name);
  cameras = [...known].sort();
  $("notes").checked = !!state.settings.notes;
  $("names").replaceChildren(
    make("label", {}, "Team number", make("input", { id: "team", inputMode: "numeric", value: state.settings.team || "", placeholder: "None" })),
    make("label", {}, "Event", make("input", { id: "event", value: state.settings.event ?? "", maxLength: 30, placeholder: "None" }),
      make("small", {}, "Only for matches of the FMS")),
    ...cameras.map(name => make("label", {}, `Camera ${name}`,
      make("input", { name, value: state.settings.camera_names?.[name] ?? "", placeholder: shownAs(name), maxLength: 30, className: "camera" }))));
}

// Which films go blurred is chosen on another page, so it is asked again each time. A program without blur has no such list.
let blurs = true;
async function showBlur() {
  if (!blurs) return;
  const list = await getJSON("/blur.json").catch(() => null);
  if (!list) { blurs = $("blurred").textContent !== ""; return; }
  const chosen = Object.entries(list.cameras ?? {}).filter(([, one]) => one.faces || one.areas?.length);
  const called = name => state.settings.camera_names?.[name] || shownAs(name);
  const what = ([name, one]) => `${called(name)} (${[one.faces && "faces", one.areas?.length && "chosen areas"].filter(Boolean).join(" and ")})`;
  $("blurred").textContent = !chosen.length ? "No camera is set to be blurred."
    : `Blurred before they go: ${chosen.map(what).join(", ")}. Films of other cameras go as they are.`
      + (chosen.some(([, one]) => one.faces) ? " Some faces are missed: turned away, covered or very small." : "");
}

async function showWatch() {
  const { settings } = state;
  const recordings = settings.on ? await getJSON("/recordings.json").catch(() => null) : null;
  const doglog = recordings?.doglog;
  $("watch").hidden = !doglog;
  const say = (kind, text, more = "") => { $("state").className = kind; $("says").textContent = text; $("more").textContent = more; };
  const late = (recordings?.recordings ?? []).filter(one => ["waiting", "copying", "problem"].includes(one.doglog?.state));
  const wrong = late.filter(one => one.doglog.state === "problem");
  if (!state.can) say("wait", "This version cannot send to DogLog yet", "The steps below can be read already. Update Galaxia to use them.");
  else if (state.problem) say("bad", "DogLog needs you", state.problem);
  else if (!settings.storage.kind) say("", "Not set up", "Nothing leaves this computer. The steps below take about ten minutes.");
  else if (!settings.on) say("wait", "Not turned on", "Nothing is sent. " + (settings.checked_at ? "Everything works: turn it on in step 7." : "Go on with the steps below."));
  else if (settings.paused) say("wait", "Paused", `Recording goes on, and nothing is sent. ${late.length ? `${late.length} wait.` : ""}`);
  else if (!recordings) say("bad", "The recordings cannot be read", "So nobody can say here what is in DogLog. The page tries again by itself.");
  else if (!doglog) say("wait", "This version cannot send yet", "It is set up. Update Galaxia, then recordings go by themselves.");
  else if (doglog.problem) say("bad", "Nothing arrives", doglog.problem);
  else if (wrong.length) say("wait", `${wrong.length} of the recordings did not arrive`, "They are listed below, with what to do.");
  else {
    // A stream or a match goes first, and then sending waits: that is as it should be.
    const load = late.length ? await getJSON("/load.json").catch(() => null) : null;
    say("good", late.length ? `Sending: ${late.length} to go` : "Everything is in DogLog", load?.why || `Goes to ${state.storage_name}.`);
  }
  $("pause").hidden = $("off").hidden = !settings.on;
  $("pause").textContent = settings.paused ? "Go on sending" : "Pause";
  $("pause").className = settings.paused ? "main" : "";
  $("nothing").textContent = late.length ? "" : "Nothing waits.";
  $("waiting").replaceChildren(...late.slice(0, 30).map(one => {
    const again = make("button", { type: "button" }, "Try again");
    again.onclick = async () => {
      again.disabled = true;
      try { await send(`/recordings/${encodeURIComponent(one.id)}/doglog`); complain(""); } catch (reason) { complain(reason.message); }
      refresh();
    };
    const doing = { waiting: "Waits.", copying: "On its way.", problem: "" }[one.doglog.state];
    return make("li", {}, make("p", {}, make("b", {}, one.title || one.id), " ", `${doing} ${one.doglog.problem ?? ""}`.trim()),
      ...(one.doglog.state === "problem" ? [again] : []));
  }));
}

function show() {
  if (!state) return;
  showStorage();
  showSteps();
  const folded = state.settings.on && !state.problem;
  if (opened !== folded) {
    // Once it works the steps are out of the way. What a person opens stays open.
    opened = folded;
    $("setup").open = !folded;
    $("setup-title").textContent = folded ? "How it is set up" : "Set it up";
  }
}

async function refresh() {
  try {
    state = await getJSON("/doglog.json");
  } catch {
    $("state").className = "bad";
    $("says").textContent = "The camera program does not answer";
    $("more").textContent = "Look whether start-receiver.bat runs.";
    return;
  }
  show();
  await showNames();
  await showBlur();
  await showWatch();
  hurry = state.check.running;
}

$("copy").onclick = async () => {
  try { await navigator.clipboard.writeText($("cors").textContent); $("copy").textContent = "Copied"; } catch {
    getSelection().selectAllChildren($("cors"));
    $("copy").textContent = "Press Ctrl+C now";
  }
  setTimeout(() => { $("copy").textContent = "Copy"; }, 4000);
};
$("storage").onsubmit = async event => {
  event.preventDefault();
  const saved = await act(event.submitter ?? $("check"), "/doglog/storage", { account: $("account").value, bucket: $("bucket").value,
    root: $("root").value, access_key_id: $("key-id").value, secret_access_key: $("key-secret").value });
  if (!saved) return;
  $("key-id").value = $("key-secret").value = "";
  await act($("check"), "/doglog/check", {});
  refresh();
};
$("check").onclick = async () => { await act($("check"), "/doglog/check", {}); refresh(); };
$("on").onclick = async () => { await act($("on"), "/doglog/switch", { on: true }); refresh(); };
$("off").onclick = async () => { await act($("off"), "/doglog/switch", { on: false }); refresh(); };
$("pause").onclick = async () => { await act($("pause"), "/doglog/switch", { paused: !state.settings.paused }); refresh(); };
$("details").onsubmit = async event => {
  event.preventDefault();
  const names = {};
  for (const field of $("names").querySelectorAll(".camera")) names[field.name] = field.value.trim();
  const team = $("team")?.value.trim() ?? "";
  if (!/^\d*$/.test(team)) return complain("The team number is a number, or empty.");
  if (await act(event.submitter, "/doglog/details", { team: Number(team), event: $("event")?.value.trim() ?? "", notes: $("notes").checked, camera_names: names })) {
    $("saved").textContent = "Saved.";
    setTimeout(() => { $("saved").textContent = ""; }, 4000);
  }
};
// Asks once more in the page itself: a window of the browser's own would stop it.
$("forget").onclick = async () => {
  if ($("forget").textContent !== "Yes, forget them") {
    $("forget").textContent = "Yes, forget them";
    $("forget-says").textContent = "Sending ends. What is in the bucket and in DogLog stays there.";
    setTimeout(() => { $("forget").textContent = "Forget the storage and its token"; $("forget-says").textContent = ""; }, 8000);
    return;
  }
  await act($("forget"), "/doglog/forget", {});
  refresh();
};

repeat(async () => { await refresh(); return hurry ? 700 : 5000; });

"use strict";
// How this computer stands with the field and the robot, from /api/status.

const $ = (id) => document.getElementById(id);
let status = null;
let gone = false;
let leaving = false;

// How to come back to this page, and how to put the program on anew, on this kind of computer.
const again = () => status.system === "windows" ? "open Galaxia Join in the Start menu" : "open " + location.origin;
const anew = () => status.system === "windows" ? "open Galaxia Join in the Start menu and choose No, then put it on again" :
  "start galaxia-join in a terminal, as you did at first";

function step(state, title, text, fix) {
  const item = document.createElement("li");
  item.className = state;
  const add = (tag, value, name) => {
    const node = document.createElement(tag);
    node.textContent = value;
    if (name) node.className = name;
    item.append(node);
    return node;
  };
  const mark = add("span", { done: "✓", wrong: "!", later: "○" }[state], "mark");
  mark.setAttribute("aria-label", { done: "Done:", wrong: "Missing:", later: "Not yet:" }[state]);
  mark.setAttribute("role", "img");
  add("strong", title);
  if (text) add("span", text, "muted small");
  if (fix) add("span", fix, "fix small");
  return item;
}

function ago(text) {
  const minutes = Math.floor((Date.now() - new Date(text)) / 60000);
  return minutes < 1 ? "just now" : minutes === 1 ? "a minute ago" : minutes < 60 ? minutes + " minutes ago" : "at " + when(text);
}

function when(text) {
  return new Date(text).toLocaleString([], { weekday: "long", month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" });
}

// What is so, one after the other; the first that is not is what the title says.
function render() {
  const s = status;
  const letIn = s.state === "in";
  const out = s.found && s.state === "out";
  $("outCard").classList.toggle("hidden", !out);
  if (out) $("outText").textContent = s.why || "Somebody at the field took this computer off.";
  const code = s.found && !out && (!s.confirmed || !letIn) && !s.station;
  $("codeCard").classList.toggle("hidden", !code);
  $("asked").textContent = code && s.state === "asking" ? [s.asked, s.since && "You asked " + ago(s.since) + "."].filter(Boolean).join(" ") : "";
  if (code) {
    $("code").textContent = s.code;
    $("confirm").classList.toggle("hidden", s.confirmed || s.replaced);
    $("code").classList.toggle("hidden", s.replaced);
    $("codeTitle").textContent = s.replaced ? "This is not the field that let this computer in" : "This computer's code";
    $("codeText").textContent = s.replaced
      ? "Another computer answers in the field computer's place, so nothing is done. If the field computer was replaced, " + anew() + "."
      : letIn ? "Did the field show this same code when this computer was let in?"
      : s.confirmed ? "Whoever lets this computer in compares it with the one on their screen."
      : "Read it to whoever runs the field. They press Let it in, in Galaxia Field, in Galaxia or in the phone app. If they see the same code, press:";
  }
  const robot = "Team " + s.team + "'s robot";
  let title;
  const steps = [];
  if (!s.found && !s.address) {
    title = s.problem && !s.problem.includes("not on the field") ? "The field does not answer" : "Join the field's network";
    steps.push(step("wrong", "On the field's network", s.problem || "Looking for the field."));
    steps.push(step(letIn ? "done" : "later", "Let in"), step("later", "Robot"));
  } else {
    steps.push(step("done", "On the field's network", s.found ? s.field : s.problem));
    const waiting = !letIn || s.found && !s.confirmed;
    if (waiting) {
      title = out ? "This computer is not let in" : letIn ? "Compare the code" : "Wait to be let in";
      steps.push(step("wrong", letIn ? "The field let this computer in" : "Let in",
        s.station ? "Go on in Galaxia Driver Station on this computer." : letIn ? "Say here that the code is the same." : out ? "Ask again above." : "Somebody at the field says yes once. Until then nothing on this computer is changed."));
      steps.push(step("later", robot));
    } else {
      steps.push(step("done", "Let in", s.until ? "Until " + when(s.until) + ". This page says so 15 minutes before, and whoever runs the field can give it longer." : "Until somebody at the field takes it off."));
      if (s.checks && s.checks.length) {
        const bad = s.checks.find((check) => check.state === "bad");
        title = !bad ? "You can put code on the robot" : bad.id === "code" ? "The robot takes no code from here now" : "The robot cannot be reached now";
        steps.push(...s.checks.map((check) => step(check.state === "ok" ? "done" : check.state === "warn" ? "later" : "wrong", check.words, "", check.fix)));
      } else if (s.deploy) {
        title = "You can put code on the robot";
        steps.push(step("done", robot, (s.dashboard ? "It answers, and its program is running." : "It answers, but no robot program is running on it yet. Deploy one.")));
      } else if (s.dashboard) {
        title = "The robot takes no code now";
        steps.push(step("wrong", robot, "Its program answers dashboards, but the robot does not answer where code goes to (port 22). Restart the robot, and wait a minute."));
      } else {
        title = "The robot cannot be reached now";
        steps.push(step("wrong", robot, !s.address ? s.why || s.problem || "Getting an address on the robot's network." :
          s.list === "waiting" ? "It does not answer. Is it switched on, and has its radio joined the field's? If it is on, wait a minute: the field may still be putting this computer on the robot's list." :
          "It does not answer. Is it switched on, and has its radio joined the field's?"));
      }
    }
  }
  $("title").textContent = title;
  $("about").textContent = s.name;
  $("steps").replaceChildren(...steps);
  $("robotCard").classList.toggle("hidden", !s.address);
  $("again").textContent = again();
  $("team").textContent = s.team;
  $("robot").textContent = "10." + Math.floor(s.team / 100) + "." + s.team % 100 + ".2";
  $("until").textContent = (s.own ? "This computer already had " : "This computer has ") + s.address + " on the robot's network" +
    (s.own ? ", set by hand. Galaxia Join leaves it alone." : " while it is here." + (s.found ?
      " If Galaxia Field is closed, it stays for up to 30 minutes." :
      " Galaxia Field does not answer now, so it goes 30 minutes after it last did, unless Galaxia Field is back."));
}

async function look() {
  if (gone) return;
  try {
    const response = await fetch("/api/status");
    status = await response.json();
    render();
  } catch (error) {
    $("title").textContent = "Galaxia Join is not running";
    if (status) $("about").textContent = status.system === "windows" ? "Open Galaxia Join in the Start menu." : "Start galaxia-join in a terminal.";
  }
}

$("confirm").addEventListener("click", async () => {
  $("confirmProblem").textContent = "";
  const response = await fetch("/api/confirm", { method: "POST", headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ key: status.key }) });
  if (!response.ok) $("confirmProblem").textContent = (await response.json()).error + ".";
  setTimeout(look, 500);
});

$("ask").addEventListener("click", async () => {
  await fetch("/api/ask", { method: "POST" });
  setTimeout(look, 500);
});

// Asked twice, since it may be the computer that drives the robot now.
function sure(on) {
  leaving = on;
  $("leave").textContent = on ? "Yes, take it off" : "Take it off this computer";
  $("stay").classList.toggle("hidden", !on);
  $("leaveText").textContent = on ? "This computer loses the robot at once, also while somebody drives from it or puts code on it. To come back, it is let in anew." :
    "You need not do anything when you go: away from the field's network Galaxia Join does nothing. To put this computer back as it was before, take it off.";
}

$("stay").addEventListener("click", () => sure(false));

$("leave").addEventListener("click", async () => {
  if (!leaving) return sure(true);
  $("leaveProblem").textContent = "";
  $("leave").disabled = true;
  try {
    const response = await fetch("/api/leave", { method: "POST" });
    if (!response.ok) throw new Error((await response.json()).error + ".");
    gone = true;
    $("title").textContent = "Galaxia Join is gone";
    $("about").textContent = "This computer is as it was before. You can close this page.";
    for (const card of document.querySelectorAll(".card, #foot")) card.classList.add("hidden");
  } catch (error) {
    $("leaveProblem").textContent = error.message;
    sure(false);
  }
  $("leave").disabled = false;
});

look();
setInterval(look, 1500);

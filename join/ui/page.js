"use strict";
// How this computer stands with the field and the robot, from /api/status.

const $ = (id) => document.getElementById(id);
let status = null;

function step(state, title, text) {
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
  return item;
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
  if (code) {
    $("code").textContent = s.code;
    $("confirm").classList.toggle("hidden", s.confirmed || s.replaced);
    $("code").classList.toggle("hidden", s.replaced);
    $("codeTitle").textContent = s.replaced ? "This is not the field that let this computer in" : "This computer's code";
    $("codeText").textContent = s.replaced
      ? "Another computer answers in the field computer's place, so nothing is done. If the field computer was replaced, open Galaxia Join in the Start menu and choose No, then put it on again."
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
        s.station ? "Go on in Galaxia Driver Station on this computer." : letIn ? "Say here that the code is the same." : out ? "Ask again above." : "Somebody at the field says yes once."));
      steps.push(step("later", robot));
    } else {
      steps.push(step("done", "Let in", s.until ? "Until " + when(s.until) + ". From then on this computer loses the robot, also while somebody drives from it." : "Until somebody at the field takes it off."));
      if (s.deploy) {
        title = "You can put code on the robot";
        steps.push(step("done", robot, (s.dashboard ? "It answers, and its program is running." : "It answers, but no robot program is running on it yet. Deploy one.") +
          (s.list === "waiting" ? " The field is putting this computer on the robot's list." : "")));
      } else if (s.dashboard) {
        title = "The robot takes no code now";
        steps.push(step("wrong", robot, "Its program answers dashboards, but the robot does not answer where code goes to (port 22). Restart the robot, and wait a minute."));
      } else {
        title = "The robot cannot be reached now";
        steps.push(step("wrong", robot, !s.address ? s.why || s.problem || "Getting an address on the robot's network." :
          s.list === "waiting" ? "The robot lets in only computers on its list, and the field is putting this one on it. That can take a minute." :
          "It does not answer. Is it switched on, and has its radio joined the field's?"));
      }
    }
  }
  $("title").textContent = title;
  $("about").textContent = s.name;
  $("steps").replaceChildren(...steps);
  $("robotCard").classList.toggle("hidden", !s.address);
  $("team").textContent = s.team;
  $("robot").textContent = "10." + Math.floor(s.team / 100) + "." + s.team % 100 + ".2";
  $("until").textContent = (s.own ? "This computer already had " : "This computer has ") + s.address + " on the robot's network" +
    (s.own ? ", set by hand. Galaxia Join leaves it alone." : " while it is here." + (s.found ?
      " If Galaxia Field is closed, it stays for up to 30 minutes." :
      " Galaxia Field does not answer now, so it goes 30 minutes after it last did, unless Galaxia Field is back."));
}

async function look() {
  try {
    const response = await fetch("/api/status");
    status = await response.json();
    render();
  } catch (error) {
    $("title").textContent = "Galaxia Join is not running";
    $("about").textContent = "Open Galaxia Join in the Start menu.";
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

look();
setInterval(look, 1500);

"use strict";
// The card "Reach the robot too": how Galaxia Join stands on this computer, from state.reach (reach.go).

function renderReach() {
  const reach = state.reach || {};
  const joined = reach.join;
  const card = $("#reach");
  card.classList.toggle("hidden", !joined && !reach.offered);
  // On top while somebody is at work on it, and with the rest of the page once it is done.
  const asking = !!joined && joined.found && !joined.replaced && !(joined.state === "in" && joined.confirmed);
  if (card.classList.toggle("first", asking) !== (card.nextElementSibling === $("#ready"))) {
    if (asking) $("#ready").before(card);
    else $(".grid").after(card);
  }
  const shown = JSON.stringify([reach.offered, reach.code, reach.more, reach.ending, joined && { ...joined, at: "" }]);
  if (card.dataset.key === shown) return;
  card.dataset.key = shown;
  const post = (path, body) => api("/api/reach/" + path, body).then(refresh).catch((error) => toast(error.message, true));
  const say = (level, label, ...lines) => $("#reach-body").replaceChildren(
    el("p", {}, el("span", { class: "pill " + level }, label)), ...lines.filter(Boolean));
  const text = (value, muted) => el("p", muted ? { class: "muted small" } : {}, value);
  if (!joined) {
    say("", "Not set up",
      text("Gives this computer its address on the robot's network by itself, whenever it is at the field. Then the Driver Station and robot code reach the robot, with nothing to type in Windows."),
      el("button", { class: "btn primary", onclick: () => post("add", {}) }, "Reach the robot too"),
      text("Windows asks for a yes. Then somebody lets this computer in at the field, once.", true));
    return;
  }
  const letIn = joined.state === "in";
  if (joined.found && joined.state === "out") {
    say("bad", "Not let in", text(joined.why || "Somebody at the field took this computer off."),
      el("button", { class: "btn", onclick: () => post("ask", {}) }, "Ask again"));
  } else if (joined.replaced) {
    say("bad", "Another field", text("Another computer answers in the field computer's place, so nothing is done. If the field computer was replaced, open Galaxia Join in the Start menu and choose No, then put it on again."));
  } else if (joined.found && !joined.confirmed) {
    say("warn", letIn ? "Compare the code" : "Waits to be let in",
      el("p", {}, letIn ? "The field let this computer in. Did it show this same code? "
        : "Somebody who runs the field presses ", letIn ? null : el("b", {}, "Let it in"), letIn ? null : ". Do they see this same code? ",
      el("b", { class: "code" }, reach.code)),
      el("button", { class: "btn primary", onclick: () => post("confirm", { code: reach.code }) }, "Yes, the same code"));
  } else if (!letIn) {
    say(joined.found ? "warn" : "", joined.found ? "Waits to be let in" : "Not at the field",
      joined.found ? el("p", {}, "Somebody at the field lets it in once: in Galaxia Field, in Galaxia or in the phone app. They compare the code ", el("b", { class: "code" }, reach.code), ".")
        : text(joined.problem || "Looking for the field."));
  } else if (joined.address) {
    say(joined.deploy ? "ok" : "warn", joined.deploy ? "Reaches the robot" : joined.dashboard ? "The robot takes no code now" : "The robot does not answer",
      text((joined.own ? "It already had " : "It has ") + joined.address + " on the robot's network" + (joined.own ? ", set by hand, which is left alone." : ".")),
      joined.until ? text("Until " + new Date(joined.until).toLocaleString([], { weekday: "long", hour: "2-digit", minute: "2-digit" }) + "." +
        ({ asked: " More time is asked for.", no: " The field said no to more time." }[reach.more] || "")) : null,
      reach.ending ? text(reach.ending.text) : null,
      reach.more === "can" ? el("button", { class: "btn", onclick: () => post("ask", {}) }, "Ask for more time") : null,
      joined.deploy ? null : text(joined.list === "waiting" && !joined.dashboard ? "Is the robot switched on, and has its radio joined the field's? If it is on, wait a minute: the field may still be putting this computer on the robot's list."
        : joined.dashboard ? "Its program answers, but not where code goes to (port 22). Restart the robot, and wait a minute."
        : "Is the robot switched on, and has its radio joined the field's?", true));
  } else {
    say("", "No address now", text(joined.why || joined.problem || "Getting an address on the robot's network."));
  }
}

"use strict";
// Computers that come to work on the robot: those that wait, on the Field tab too so that nobody waits unseen, and those
// that were let in, on the Access tab. Uses $, el, api and toast from app.js. See docs/access.md.

(() => {
  let view = null;
  let shown = "";
  const ends = {}; // Until when, as chosen for each that waits.

  async function load() {
    try {
      view = await api("/api/robot-computers");
      render();
    } catch (error) {
      // The rest of the page says when the app does not answer.
    }
  }

  async function answer(key, body) {
    try {
      const result = await api("/api/robot-computers/" + encodeURIComponent(key), { method: "POST", body });
      view = result.computers;
      render();
      toast(result.said);
    } catch (error) {
      toast(error.message, true);
      load();
    }
  }

  function gives(computer) {
    const field = computer.wants.includes("field_mode");
    const robot = computer.wants.includes("robot");
    if (!robot) return "It can switch the field's mode. That gives it nothing in Galaxia.";
    return "This computer can then put code on the robot and can drive it. " +
      (field ? "It can also switch the field's mode, because it is a driver station. That gives it nothing in Galaxia." :
        "That gives it nothing in Galaxia, and not the field's mode.");
  }

  function waiting(computer) {
    const choice = el("select", { "aria-label": "Until when", onchange: (event) => { ends[computer.key] = event.target.value; atTheEnd.classList.toggle("hidden", !event.target.value); } },
      ...[["week", "For a week"], ["tonight", "Tonight, until 5:00"], ["", "Until I take it off"]].map(([value, name]) =>
        el("option", { value }, name)));
    choice.value = ends[computer.key] ?? "week";
    const atTheEnd = el("div", { class: "binding-what" + (choice.value ? "" : " hidden") }, "A quarter of an hour before its time ends there is a warning here and on that computer, and one press gives it one more hour. While somebody drives from it then, it keeps the robot for a while: an hour at most.");
    return el("div", { class: "joining" },
      el("div", {},
        el("div", { class: "check-title" }, computer.name + (computer.wants.includes("robot") ? " asks to work on the robot" : " asks to be this field's driver station")),
        el("div", { class: "joining-code" }, computer.code),
        el("div", { class: "binding-what" }, "Let it in only if its own screen shows this code." +
          (computer.sameName ? " More than one computer asks with this name, so go by the code." : "")),
        el("div", { class: "binding-what" }, gives(computer)),
        !computer.station && atTheEnd),
      el("div", { class: "net-buttons" },
        !computer.station && choice,
        el("button", { class: "btn", onclick: () => answer(computer.key, { letIn: false }) }, "No"),
        el("button", { class: "btn primary", onclick: () => answer(computer.key,
          { letIn: true, code: computer.code, wants: computer.wants, ends: computer.station ? "" : ends[computer.key] ?? "week" }) }, "Let it in")));
  }

  async function extend(computer) {
    try {
      const result = await api("/api/robot-computers/" + encodeURIComponent(computer.key) + "/extend", { method: "POST", body: { hours: 1 } });
      view = result.computers;
      toast(result.said);
    } catch (error) {
      toast(error.message, true);
    }
    load();
  }

  // One that ends soon, also on the Field tab, where somebody sees it while a robot is driven.
  function ending(computer) {
    return el("div", { class: "joining" },
      el("div", {},
        el("div", { class: "check-title" }, computer.name + (computer.ending.over ? ": its time is over" : " loses the robot soon")),
        computer.ending.asked && el("div", { class: "binding-what" }, "Somebody there asks for more time."),
        el("div", { class: "binding-what" }, computer.ending.text)),
      el("div", { class: "net-buttons" }, el("button", { class: "btn primary", onclick: () => extend(computer) }, "One more hour")));
  }

  function takeOff(computer) {
    modal("Take " + computer.name + " off the robot?", el("div", {},
      el("p", {}, "It loses the robot within seconds, also while it drives or puts code on it." +
        (computer.station ? " It can still switch the field's mode: that is under Driver stations." : "")),
      el("p", { class: "muted" }, "While the robot's own list is off, somebody who gives a computer an address by hand still reaches the robot.")),
    [el("button", { class: "btn", onclick: closeModal }, "Keep it"),
      el("button", { class: "btn primary", onclick: () => { closeModal(); answer(computer.key, { letIn: false, confirm: true }); } }, "Take it off")]);
  }

  const list = { on: "On the robot's list", waiting: "Not on the robot's list yet", off: "The robot's list is off" };

  function row(computer) {
    const until = computer.until && "Until " + new Date(computer.until).toLocaleString([], { weekday: "short", month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" });
    const about = [computer.owner && computer.ownerName + "'s own", computer.here && computer.robotAddress, computer.here && list[computer.list], until].filter(Boolean).join(" · ");
    return el("div", { class: "binding" },
      el("div", {}, el("div", { class: "check-title" }, computer.name), el("div", { class: "binding-what" }, about || "Until you take it off")),
      el("div", { class: "pill" + (computer.robot ? " ok" : computer.here ? " warn" : "") }, computer.state[0].toUpperCase() + computer.state.slice(1)),
      el("button", { class: "btn small", onclick: () => takeOff(computer) }, "Take it off"));
  }

  function render() {
    // Drawn again only when something changed, so that a list somebody has open stays open.
    const now = JSON.stringify(view);
    if (now === shown) return;
    shown = now;
    $("#tab-joining").classList.toggle("hidden", !view.waiting.length);
    $("#tab-joining").textContent = view.waiting.length;
    const ends = view.computers.filter((computer) => computer.ending);
    $("#joining-now").classList.toggle("hidden", !view.waiting.length && !ends.length);
    $("#joining-now").replaceChildren(...view.waiting.map(waiting), ...ends.map(ending));
    $("#joining-waiting").classList.toggle("hidden", !view.waiting.length && !ends.length);
    $("#joining-waiting").replaceChildren(...view.waiting.map(waiting), ...ends.map(ending));
    $("#joining-list").replaceChildren(...(view.computers.length ? view.computers.map(row) :
      [el("div", { class: "muted" }, "No computer was let in yet.")]));
    $("#joining-how").replaceChildren(...(view.page ? ["On the new computer, on this network, open ", el("strong", {}, view.page), ". It shows what to do."] :
      ["This computer does not have galaxia-join.exe beside Galaxia Field, so new computers cannot get it here."]));
    $("#joining-more").replaceChildren(
      el("p", {}, view.free ? "A free address on the robot's network, for a Mac, Linux or one set by hand: " + view.free + ", mask 255.255.255.0." :
        "Set your team number on the Radio tab to see free addresses on the robot's network."),
      view.sum && el("p", {}, "The program new computers get, as Get-FileHash shows it: ", el("code", {}, view.sum)));
  }

  load();
  setInterval(load, 3000);
})();

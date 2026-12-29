"use strict";
// Computers that come to work on the robot: those that wait, on the Field tab too so that nobody waits unseen, and those
// that were let in, on the Access tab. Uses $, el, api and toast from app.js. See docs/access.md.

(() => {
  let view = null;
  let shown = "";
  let sought = ""; // The code of one of many that wait.
  const ends = {}; // Until when, as chosen for each that waits.

  async function load() {
    try {
      view = await api("/api/robot-computers" + (sought ? "?code=" + encodeURIComponent(sought) : ""));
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
    if (computer.sameCode) {
      return el("div", { class: "joining" }, el("div", {},
        el("div", { class: "check-title" }, computer.name + ": do not let it in"),
        el("div", { class: "binding-what" }, "Two computers show the same code, " + computer.code + ". That does not happen by itself: one of them may pass " +
          "for the other. Take Galaxia Join off the one you know, put it on again, and compare its new code.")),
        el("div", { class: "net-buttons" }, el("button", { class: "btn", onclick: () => answer(computer.key, { letIn: false }) }, "No")));
    }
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

  // Many may ask, also one computer under many names. The one in front of you is found by its own screen.
  function many() {
    if (!view.more && !sought) return [];
    const box = el("input", { type: "text", placeholder: "ABCD-EFGH", "aria-label": "The code on the computer's screen", autocomplete: "off", spellcheck: "false" });
    box.value = sought;
    const find = () => { sought = box.value.trim(); load(); };
    return [el("div", { class: "joining" },
      el("div", {},
        el("div", { class: "check-title" }, !sought ? view.more + " more wait" : view.waiting.length ? "Found by its code" : "None that waits shows this code"),
        el("div", { class: "binding-what" }, "Type the code that is on the computer's own screen to find it.")),
      el("div", { class: "net-buttons" }, box, el("button", { class: "btn", onclick: find }, "Find it"),
        sought && el("button", { class: "btn", onclick: () => { sought = ""; load(); } }, "Show all")))];
  }

  function showSign() {
    const code = qrcode(0, "M");
    code.addData(view.page);
    code.make();
    modal("Bring a computer to the robot", el("div", { class: "screen-big" },
      el("div", { class: "screen-qr", html: code.createSvgTag({ cellSize: 4, margin: 16, scalable: true }) }),
      el("strong", {}, view.page), view.short && el("div", {}, "or " + view.short),
      el("p", { class: "muted" }, "On the computer that should reach the robot, on this network.")));
  }

  function render() {
    // Drawn again only when something changed, so that a list somebody has open stays open.
    const now = JSON.stringify(view);
    if (now === shown) return;
    shown = now;
    const ends = view.computers.filter((computer) => computer.ending);
    $("#tab-joining").classList.toggle("hidden", !view.waiting.length && !view.more);
    $("#tab-joining").textContent = view.waiting.length + view.more;
    $("#joining-now").classList.toggle("hidden", !view.waiting.length && !ends.length);
    $("#joining-now").replaceChildren(...view.waiting.map(waiting), ...ends.map(ending));
    $("#joining-waiting").classList.toggle("hidden", !view.waiting.length && !view.more && !sought && !ends.length);
    $("#joining-waiting").replaceChildren(...view.waiting.map(waiting), ...ends.map(ending), ...many());
    $("#joining-list").replaceChildren(...(view.computers.length ? view.computers.map(row) :
      [el("div", { class: "muted" }, "No computer was let in yet.")]));
    $("#joining-how").replaceChildren(...(view.page ? ["On the new computer, on this network, open ", el("strong", {}, view.page), ". It shows what to do. ",
      view.short && "Shorter: ", view.short && el("strong", {}, view.short), view.short && ". ",
      el("button", { class: "btn small", onclick: showSign }, "Show the code to scan"), " ",
      el("a", { href: "/join/sign", target: "_blank", rel: "noopener" }, "A sign for the wall")].filter(Boolean) :
      ["This computer does not have galaxia-join.exe beside Galaxia Field, so new computers cannot get it here."]));
    $("#joining-more").replaceChildren(
      el("p", {}, view.free ? "A free address on the robot's network, for a computer set by hand: " + view.free + ", mask 255.255.255.0." :
        "Set your team number on the Radio tab to see free addresses on the robot's network."),
      (view.programs || []).length > 0 && el("p", {}, "The programs that new computers get. The new computer shows the checksum of its file with the command on its page. " +
        "Compare all of it. If it is another one, somebody on this network may have given it a false file: do not start it."),
      ...(view.programs || []).map((program) => el("p", {}, program.system + ": ", el("code", {}, program.sum))));
  }

  load();
  setInterval(load, 3000);
})();

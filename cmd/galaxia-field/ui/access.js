"use strict";
// The Access tab: signing in on the field network, who has, and the way to the robot. Uses $, el, api, toast, field,
// modal and closeModal from app.js.

(() => {
  let view = null;
  let timer = null;
  let dirty = false; // Settings changed here and not saved yet.
  let shown = "";

  window.accessTab = (show) => {
    clearInterval(timer);
    if (show) {
      dirty = false;
      load();
      timer = setInterval(load, 3000);
    }
  };

  async function load() {
    try {
      view = await api("/api/access");
      render();
    } catch (error) {
      notice([error.message]);
    }
  }

  async function change(body, done) {
    try {
      view = await api("/api/access", { method: "POST", body });
      if (body.action === "settings" || body.action === "signoutall") dirty = false;
      render();
      if (done) toast(done);
    } catch (error) {
      toast(error.message, true);
    }
  }

  function notice(lines) {
    const node = $("#access-notice");
    node.className = "notice error" + (lines.length ? "" : " hidden");
    node.replaceChildren(...lines.map((line) => el("div", {}, line)));
  }

  const clock = (value) => new Date(value).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
  const isSet = (value) => !!value && new Date(value).getFullYear() > 2000;

  function row(title, what, state, button) {
    return el("div", { class: "binding" },
      el("div", {}, el("div", { class: "check-title" }, title), el("div", { class: "binding-what" }, what)),
      state ? el("div", { class: "pill" }, state) : el("div"), button || el("div"));
  }

  function list(id, rows, empty) {
    $(id).replaceChildren(...(rows.length ? rows : [el("div", { class: "muted" }, empty)]));
  }

  function render() {
    notice(view.problems);
    renderSettings();
    list("#access-devices", view.devices.map((device) => row(
      device.wifiOnly ? "Wi-Fi only" : device.person,
      [device.device, device.address, device.mac, isSet(device.until) ? "until " + clock(device.until) : "signed in to Galaxia"]
        .filter(Boolean).join(" · "),
      device.wifiOnly ? "Internet" : device.robotCode ? "Robot and its code" : device.robot ? "Robot" : "No robot",
      el("button", { class: "btn small", onclick: () => change({ action: "signout", address: device.address }, "Signed out") },
        device.connections ? `Sign out (${device.connections} open)` : "Sign out"))),
      "Nobody has signed in.");
    list("#access-waiting", view.waiting.map((device) => row(
      device.device || "A device", [device.address, device.mac].filter(Boolean).join(" · "), "",
      device.mac ? el("button", { class: "btn small", onclick: () => exempt(device) }, "Never ask this one") : null)),
      "No device is waiting.");
    $("#access-wanting-part").classList.toggle("hidden", !view.wanting.length);
    list("#access-wanting", view.wanting.map((device) => row(device.device || "A computer",
      [device.address, device.mac].filter(Boolean).join(" · "), "",
      device.mac ? el("button", { class: "btn small", onclick: () => change({ action: "control", mac: device.mac },
        "It may change the field from now on") }, "Let it, from now on") : null)), "");
    const exempted = Object.entries(view.settings.noSignIn || {}).sort((a, b) => a[1].localeCompare(b[1]));
    list("#access-exempt", exempted.map(([mac, name]) => row(name, mac, "",
      el("button", { class: "btn small", onclick: () => change({ action: "unexempt", mac }) }, "Ask it to sign in"))),
      "Every device that joins the Wi-Fi is asked.");
    list("#access-keys", view.keys.map((key) => row(key.username, `${key.label}, made ${new Date(key.created).toLocaleDateString()}`, "",
      el("button", { class: "btn small", onclick: () => change({ action: "removekey", key: key.key }, "Removed") }, "Remove"))),
      "None. People make their own on the sign-in page.");
    list("#access-log", view.log.map((event) => row(event.text, `${clock(event.at)} · ${event.address}`)), "Nothing yet.");
  }

  function exempt(device) {
    const name = el("input", { value: device.device || "", maxlength: 60, placeholder: "Pit Raspberry Pi" });
    modal("Never ask this device to sign in", field("Name", name, "For things with no browser of their own. It gets the Wi-Fi's internet, and nothing it did not have before."),
      [el("button", { class: "btn primary", onclick: () => {
        closeModal();
        change({ action: "exempt", mac: device.mac, name: name.value });
      } }, "Never ask")]);
  }

  function renderSettings() {
    // Not under the hand of whoever is changing it, nor while nothing changed.
    const key = JSON.stringify([view.settings, view.robotOpen, view.robotWhy, view.hours]);
    if (dirty || key === shown) return;
    shown = key;
    const check = (label, on) => {
      const input = el("input", { type: "checkbox", checked: on, onchange: () => { dirty = true; } });
      return [input, el("label", { class: "check-box" }, input, label)];
    };
    const settings = view.settings;
    const [on, onRow] = check("Sign-in page on", settings.on);
    const [welcome, welcomeRow] = check("Open it by itself on a device that joins the Wi-Fi", settings.welcome);
    const [robot, robotRow] = check("Let accounts that may reach the robot do so from the field network", settings.robot);
    const hours = el("input", { type: "number", min: 1, max: 168, value: view.hours, oninput: () => { dirty = true; } });
    $("#access-settings").replaceChildren(
      el("div", { class: "setup-card third" },
        el("h3", {}, "Signing in"),
        el("p", { class: "muted" }, `At http://${view.names[0]}, http://${view.names[1]} or http://${view.address}. “Just use Wi-Fi” gives the internet only. Driver stations, field devices and stop buttons never need it.`),
        onRow, welcomeRow,
        field("Hours until a device has to sign in again", hours),
        el("p", { class: "muted" }, "It keeps honest people apart and is not a lock: somebody who types in another name server gets the internet without it. Ask for a sign-in on Galaxia's own pages too, in Galaxia.")),
      el("div", { class: "setup-card third" },
        el("h3", {}, view.robotTeam ? `Team ${view.robotTeam}'s robot` : "The robot"),
        el("p", { class: "muted" }, `In normal mode, at ${settings.robotDoor || "10.0.100.6"} on the field network, or at its own address with a robot key. Web pages, dashboards and code; nobody can drive this way.`),
        robotRow,
        view.robotOpen ? el("p", {}, el("span", { class: "pill ok" }, "Open now")) : el("p", {}, view.robotWhy),
        el("p", { class: "muted" }, "A device that gives itself an address on the robot's network goes around this. Only the robot's own list of allowed devices stops that.")),
      el("div", { class: "setup-card third" },
        el("h3", {}, "Save"),
        el("p", { class: "muted" }, "Everything off puts the field back as it was. Switching the page on lets everything that is connected now, but for phones, stay without signing in."),
        el("button", { class: "btn primary", onclick: () => change({ action: "settings", on: on.checked,
          welcome: welcome.checked, robot: robot.checked, hours: Number(hours.value) || 0 }, "Saved") }, "Save")));
  }

  $("#access-signout-all").onclick = () => change({ action: "signoutall" }, "Everyone is signed out and the way to the robot is closed");
})();

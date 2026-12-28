"use strict";
// Ready to drive: everything between this computer and the robot (check.go), the first thing to put right on top.

const readyPills = { warn: ["warn", "Not yet"], fail: ["bad", "Problem"], wait: ["", "Later"] };

// What a press on a button changes is asked first where it takes the network away for a moment.
const readyQuestions = {
  "automatic-address": "This computer's network address is set to come from the field, and the connection drops for a " +
    "few seconds. The fixed address is kept, and a button puts it back.\n\nDisable the robot first. Windows asks you to allow it.",
  "fixed-address": "This computer's fixed network address is put back, and the connection drops for a few seconds." +
    "\n\nDisable the robot first. Windows asks you to allow it.",
  "robot-address": "This computer gets one more network address, on the robot's network." +
    "\n\nDisable the robot first. Windows asks you to allow it.",
};

function renderReady() {
  const box = $("#ready");
  const ready = state.ready || {};
  const checks = ready.checks || [];
  // Keep the page still, with a list being read, while nothing about it changed.
  const key = JSON.stringify(ready);
  if (box.dataset.key === key) return;
  box.dataset.key = key;
  const failed = checks.some((check) => check.state === "fail");
  box.className = "card ready-card" + (!checks.length ? " hidden" : ready.ready ? " is-ready" : failed ? " has-fail" : "");
  const good = checks.filter((check) => check.state === "ok");
  const open = checks.filter((check) => check.state !== "ok" && check.state !== "wait");
  const later = checks.filter((check) => check.state === "wait");
  const station = (state.settings.station[0] === "R" ? "Red " : "Blue ") + state.settings.station.slice(1);
  box.replaceChildren(
    el("div", { class: "ready-title" }, ready.ready ? `Ready to drive at ${station}` : "Not ready to drive yet"),
    el("div", { class: "ready-ok" }, good.map((check) => el("span", { title: check.detail }, check.title))),
    open.length || later.length ? el("ol", { class: "ready-list" },
      open.map((check) => readyItem(check, check.id === ready.next)),
      later.length ? el("li", { class: "ready-item later" }, el("span", { class: "pill" }, "Later"),
        el("div", { class: "ready-name" }, later.map((check) => check.title).join(", "))) : null) : "",
    (ready.field || []).length ? el("div", { class: "ready-field" }, "On the field computer: " + ready.field.join(". ") + ".") : "");
}

function readyItem(check, next) {
  const [level, word] = readyPills[check.state];
  const button = check.fix ? el("button", { class: "btn" }, check.fixLabel) : null;
  if (button) button.onclick = () => fixReady(check, button);
  return el("li", { class: "ready-item" }, el("span", { class: "pill " + level }, word),
    el("div", {},
      el("div", { class: "ready-name" }, check.title, next ? el("span", { class: "ready-first" }, "Do this next") : null),
      el("div", { class: "muted" }, check.detail),
      check.steps && check.steps.length ? el("ol", { class: "ready-steps" }, check.steps.map((step) => el("li", {}, step))) : null),
    button);
}

async function fixReady(check, button) {
  if (readyQuestions[check.fix] && !confirm(readyQuestions[check.fix])) return;
  button.disabled = true;
  button.textContent = "Working…";
  try {
    await api("/api/checks/fix/" + encodeURIComponent(check.fix), {});
    toast("Done. The list looks again now.");
  } catch (error) {
    toast(error.message, true);
  }
  button.disabled = false;
  button.textContent = check.fixLabel;
  refresh();
}

"use strict";
// What is wrong on the field and what to do about it, at the top of the Field tab (fieldctl/problems.go works it out).
// What only waits for something to arrive is listed apart, so that a robot still starting does not look like a fault.

const problemWords = { bad: ["bad", "Problem"], warn: ["warn", "Check"] };

function renderProblems() {
  const box = $("#problems");
  const changing = state.change && state.change.state === "running";
  const problems = changing ? [] : state.problems || [];
  const wrong = problems.filter((problem) => problem.level !== "wait");
  const waiting = problems.filter((problem) => problem.level === "wait");
  const count = $("#tab-problems");
  count.textContent = wrong.length || "";
  count.title = wrong.length === 1 ? "1 thing to put right" : wrong.length + " things to put right";
  count.classList.toggle("hidden", !wrong.length);
  // Keep the page still, with a button being held or a cable list being read, while nothing about it changed.
  const seen = state.checked && !state.checked.startsWith("0001");
  const key = JSON.stringify([problems, changing, seen]);
  if (box.dataset.key === key) return;
  box.dataset.key = key;
  box.classList.toggle("hidden", !!changing || !seen);
  if (!wrong.length) {
    box.className = "problems fine" + (changing || !seen ? " hidden" : "");
    box.replaceChildren(el("div", { class: "problems-fine" }, icon("done"),
      el("span", {}, waiting.length ? "Nothing is wrong. The field waits for:" : "Nothing is wrong. Everything this app can see is working.")),
    ...waitingList(waiting));
    return;
  }
  box.className = "problems has-" + wrong[0].level;
  box.replaceChildren(
    el("h3", {}, wrong.length === 1 ? "One thing to put right" : wrong.length + " things to put right"),
    el("ol", { class: "problem-list" }, wrong.map((problem, index) => problemRow(problem, index === 0 && wrong.length > 1, index === 0))),
    ...(waiting.length ? [el("div", { class: "problems-waiting" }, "The field also waits for:")] : []),
    ...waitingList(waiting));
}

function problemRow(problem, first, main) {
  const [level, word] = problemWords[problem.level];
  return el("li", { class: "problem" },
    el("span", { class: "pill " + level }, word),
    el("div", {},
      el("div", { class: "problem-title" }, problem.title, first ? el("span", { class: "problem-first" }, "Start here") : null),
      el("div", { class: "problem-detail" }, problem.detail),
      problem.steps ? el("ol", { class: "problem-steps" }, problem.steps.map((step) => el("li", {}, step))) : null),
    el("div", { class: "problem-actions" }, problemButtons(problem, main)));
}

function problemButtons(problem, main) {
  const buttons = [];
  if (problem.fixLabel && problem.hold) {
    buttons.push(holdButton(problem.fixLabel, () => fixProblem(problem)));
  } else if (problem.fixLabel) {
    const button = el("button", { class: "btn" + (main ? " primary" : "") }, problem.fixLabel);
    button.onclick = () => fixProblem(problem, button);
    buttons.push(button);
  }
  if (problem.tab) {
    buttons.push(el("button", { class: "btn ghost",
      onclick: () => problem.tab === "internet" ? internetGuide() : showTab(problem.tab) }, problem.tabLabel));
  }
  return buttons;
}

async function fixProblem(problem, button) {
  if (problem.confirm && !confirm(problem.confirm)) return;
  if (button) {
    button.disabled = true;
    button.textContent = "Working…";
  }
  try {
    await api("/api/problems/fix/" + encodeURIComponent(problem.id), { method: "POST" });
    if (!problem.hold) toast("Done. The list looks again now.");
  } catch (error) {
    toast(error.message, true);
  } finally {
    if (button) {
      button.disabled = false;
      button.textContent = problem.fixLabel;
    }
  }
}

function waitingList(waiting) {
  return waiting.map((problem) => el("details", { class: "problem-wait" },
    el("summary", {}, problem.title),
    el("div", { class: "problem-detail" }, problem.detail),
    problem.steps ? el("ol", { class: "problem-steps" }, problem.steps.map((step) => el("li", {}, step))) : null,
    problem.tab ? el("div", { class: "problem-actions" }, problemButtons(problem, false)) : null));
}

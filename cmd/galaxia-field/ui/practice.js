"use strict";
// Driver practice on the Field tab (practice.go). Galaxia keeps the clock; this card shows it and has the one button.
// Uses $, el and api from app.js.

(() => {
  const states = {
    idle: "Not on the field", busy: "Another match is on the field", waiting: "Not ready yet", ready: "Ready",
    countdown: "Starting", running: "Running", over: "Run over",
  };
  let practice = null;
  let received = 0;
  let pressing = false;
  let problem = "";

  const time = (seconds) => {
    const whole = Math.max(0, Math.ceil(seconds - 0.05));
    return Math.floor(whole / 60) + ":" + String(whole % 60).padStart(2, "0");
  };

  async function load() {
    if (document.hidden || !$("#page-field").classList.contains("active")) return;
    try {
      show(await api("/api/practice"));
    } catch (error) {
      // Galaxia is closed, or older than practice.
      practice = null;
      $("#practice").classList.add("hidden");
    }
  }

  function show(answer) {
    practice = answer;
    received = performance.now();
    draw();
  }

  async function press(command) {
    pressing = true;
    problem = "";
    draw();
    try {
      show(await api("/api/practice/" + command, { method: "POST", body: {} }));
    } catch (error) {
      problem = error.message;
    }
    pressing = false;
    draw();
  }

  function button() {
    const clock = !practice.robotsHeld;
    if (["countdown", "running"].includes(practice.state)) return [clock ? "Stop the clock" : "Stop", "stop"];
    const start = clock ? "Start the clock" : "Start";
    if (practice.state === "over") return [start + " again", "start"];
    if (practice.state === "ready") return [start, "start"];
    if (practice.state === "idle" && Object.keys(practice.teams).length > 0) return ["Get ready", "next"];
    return [start, ""];
  }

  function drawClock() {
    if (!practice) return;
    const passed = practice.state === "running" ? (performance.now() - received) / 1000 : 0;
    $("#practice-clock").textContent = practice.state === "over" ? "0:00" : time(practice.remainingSec - passed);
  }

  function draw() {
    if (!practice) return;
    $("#practice").classList.remove("hidden");
    const clock = !practice.robotsHeld;
    $("#practice-state").textContent = practice.state === "running" && clock ? "The clock is running" : states[practice.state];
    const teams = Object.values(practice.teams).join(", ");
    const part = practice.parts.find((part) => part.id === practice.part);
    $("#practice-detail").textContent = practice.state === "busy" ? practice.onField :
      !teams ? "Choose the team and what to practise on the practice page." :
        ["Team " + teams, practice.driver, part && part.name].filter(Boolean).join(", ");
    const [text, command] = button();
    const start = $("#practice-go");
    start.classList.toggle("hidden", !practice.here);
    start.textContent = text;
    start.dataset.command = command;
    start.disabled = pressing || !command;
    start.className = "btn practice-go " + (practice.here ? "" : "hidden ") + (command !== "stop" ? "primary" : clock ? "" : "stop");
    $("#practice-open").href = practice.url;
    const notes = [];
    if (problem) notes.push(problem);
    if (clock) notes.push("Only a clock in this mode: enable and stop the robot on its Driver Station.");
    if (practice.state === "waiting" && practice.waitingFor.length) notes.push("Waiting for: " + practice.waitingFor.join("; "));
    $("#practice-note").textContent = notes.join(" ");
    $("#practice-note").classList.toggle("hidden", notes.length === 0);
    drawClock();
  }

  $("#practice-go").addEventListener("click", (event) => event.target.dataset.command && press(event.target.dataset.command));
  load();
  setInterval(load, 1000);
  setInterval(drawClock, 200);
})();

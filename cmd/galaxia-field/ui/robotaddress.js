"use strict";
// "Reach the robot": this computer's own address on the robot's network (fieldctl/robotaddress.go), on the Field tab
// under This computer and at the top of the Network tab. Uses $, el, api and toast from app.js.

function renderRobotAddress() {
  const reach = state.robotAddress;
  const current = modeById(state.mode);
  // In FMS mode there is nothing to press, and nothing to say while the address is gone.
  const shown = reach && (reach.on || reach.busy || reach.problem || !current || !current.usesFms);
  const key = JSON.stringify([shown, reach]);
  for (const box of document.querySelectorAll("[data-robot-address]")) {
    box.classList.toggle("hidden", !shown);
    if (box.dataset.key === key) continue;
    box.dataset.key = key;
    box.replaceChildren(...(shown ? robotAddressParts(reach) : []));
  }
}

function robotAddressParts(reach) {
  let pill = null, text = "";
  if (reach.busy) {
    text = reach.busy === "on" ? "Making sure that no other computer has the address. This takes up to a minute."
      : "Taking the address off.";
  } else if (reach.on) {
    pill = reach.answers ? ["ok", "The robot answers"] : ["warn", "The robot does not answer"];
    text = `This computer is on team ${reach.team}'s robot network as ${reach.address}` +
      (reach.byHand ? ", an address that somebody typed. " : ". ") +
      (reach.answers ? "Galaxia can read the robot. " : "Check that the robot is on and linked. ") +
      (reach.byHand ? "A change to FMS mode takes it off." : "The address goes by itself before FMS mode, and when this app closes.");
  } else {
    text = reach.why || "Lets Galaxia on this computer read the robot: the Robot page, its recordings and the Programming page.";
  }
  const button = el("button", { class: "btn small" }, reach.on ? "Leave the robot's network" : "Reach the robot");
  button.disabled = !!reach.busy || (!reach.on && !!reach.why);
  button.onclick = async () => {
    if (reach.on && reach.byHand && !confirm(`Somebody typed ${reach.address}. Take it off this computer for good?`)) return;
    button.disabled = true;
    try {
      const now = await api("/api/robot-address", { method: "POST", body: { on: !reach.on } });
      toast(!now.on ? "This computer left the robot's network."
        : now.answers ? "The robot answers." : "This computer has its address, and the robot does not answer yet.");
    } catch (error) {
      toast(error.message[0].toUpperCase() + error.message.slice(1), true);
    } finally {
      button.disabled = false;
    }
  };
  return [el("div", { class: "robot-reach" },
    el("div", {}, pill ? el("span", { class: "pill " + pill[0] }, pill[1]) : null, pill ? " " : null, text), button),
  reach.problem ? el("div", { class: "notice error", style: "margin-top:8px" }, reach.problem) : null].filter(Boolean);
}

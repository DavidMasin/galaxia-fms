"use strict";
// The Radio tab: the robot's Wi-Fi (one team number and key for every mode), programming a robot radio plugged into
// the field, where that network is kept now (the field radio and Galaxia), and the field radio itself. It edits the
// same profile as Setup (app.js's setup), and saves with it.

(function () {
  let places = null;
  let lastReport = null;

  function robot() {
    const profile = setup.profile;
    return profile.robot_radio || (profile.robot_radio = {});
  }

  // randomKey makes a key the radio takes: letters and digits, 12 of them, without ones that are easy to misread.
  function randomKey() {
    const letters = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnpqrstuvwxyz23456789";
    const bytes = new Uint8Array(12);
    crypto.getRandomValues(bytes);
    return Array.from(bytes, (byte) => letters[byte % letters.length]).join("");
  }

  function keyInput(key, label, hint) {
    const input = el("input", { type: "text", spellcheck: "false", autocomplete: "off", placeholder: "8 to 16 letters and digits" });
    input.value = robot()[key] || "";
    input.onchange = () => { robot()[key] = input.value.trim(); };
    const make = el("button", { class: "btn ghost small", type: "button", onclick: () => {
      input.value = randomKey();
      robot()[key] = input.value;
    } }, "Make one");
    return field(label, el("div", { class: "inline" }, input, make), hint);
  }

  function teamText() {
    return robot().team_number ? String(robot().team_number) : "your team number";
  }

  function placeRow(icon, title, place, extra) {
    const level = (place && place.level) || "off";
    const pill = { ok: "Matches", warn: "Check", bad: "Does not match", off: "Not now" }[level];
    return el("div", { class: "radio-place" },
      el("div", { class: "radio-place-icon" }, icon),
      el("div", { class: "radio-place-body" },
        el("div", { class: "radio-place-title" }, title, " ", el("span", { class: "pill " + (level === "off" ? "" : level) }, pill)),
        el("div", { class: "muted" }, (place && place.detail) || "Looking…"),
        extra || null));
  }

  function renderPlaces() {
    const box = $("#radio-places");
    if (!box) return;
    if (!places) {
      box.replaceChildren(el("div", { class: "muted" }, el("span", { class: "spinner" }), " Looking at the field radio and Galaxia…"));
      return;
    }
    const fix = places.galaxia.canFix
      ? el("button", { class: "btn small", style: "margin-top:8px", onclick: giveGalaxiaKey }, "Give Galaxia the key")
      : null;
    const fieldFix = places.fieldRadio.canFix
      ? el("button", { class: "btn small", style: "margin-top:8px", onclick: giveFieldRadioKey }, "Give the field radio the saved team and key")
      : null;
    box.replaceChildren(
      placeRow("📡", "Field radio", places.fieldRadio, fieldFix),
      placeRow("🏁", "Galaxia's key for team " + (places.teamNumber || "?"), places.galaxia, fix));
  }

  async function loadPlaces() {
    try {
      places = await api("/api/radio");
    } catch (error) {
      places = { teamNumber: 0, fieldRadio: { level: "off", detail: error.message }, galaxia: { level: "off", detail: "" } };
    }
    renderPlaces();
  }

  async function giveGalaxiaKey() {
    try {
      places = await api("/api/radio/galaxia", { method: "POST" });
      renderPlaces();
      toast("Galaxia has the robot's key");
    } catch (error) { toast(error.message, true); }
  }

  async function giveFieldRadioKey(event) {
    event.target.disabled = true;
    event.target.replaceChildren(el("span", { class: "spinner" }), " Applying (under a minute)…");
    try {
      places = await api("/api/radio/field", { method: "POST" });
      renderPlaces();
      toast("The field radio has the saved team and key");
    } catch (error) {
      toast(error.message, true);
      renderPlaces();
    }
  }

  async function save() {
    try {
      await saveSetup(true);
      $("#radio-notice").className = "notice hidden";
      toast("Saved");
      await loadSetup();
      loadPlaces();
    } catch (error) {
      $("#radio-notice").className = "notice error";
      $("#radio-notice").textContent = error.message;
      throw error;
    }
  }
  $("#radio-save").onclick = () => save().catch(() => {});

  // The robot radio check and programming, with the team and key they use.
  const program = { address: "", password: "", team: "", key: "" };

  function renderReport(report, error) {
    const box = $("#robot-report");
    if (!box) return;
    if (!report && !error) {
      box.replaceChildren();
      return;
    }
    const level = error ? "error" : report && report.ready ? "ok" : "info";
    const facts = report && report.reachable
      ? [report.kind, report.teamNumber ? "team " + report.teamNumber : null, report.version,
        report.linked ? "linked to the field" : null].filter(Boolean).join(" · ")
      : "";
    box.replaceChildren(el("div", { class: "notice " + level, style: "margin:12px 0 0" },
      error ? el("div", {}, el("strong", {}, error)) : null,
      report && (!error || report.detail !== error) ? el("div", {}, report.detail) : null,
      facts ? el("div", { class: "muted", style: "margin-top:4px" }, facts) : null));
  }

  function programBody() {
    const body = { address: program.address, password: program.password };
    if (program.team) body.teamNumber = Number(program.team);
    if (program.key) body.wpaKey6 = program.key;
    return body;
  }

  async function checkRobot() {
    const box = $("#robot-report");
    box.replaceChildren(el("div", { class: "muted", style: "margin-top:12px" }, el("span", { class: "spinner" }), " Asking the radio…"));
    try {
      lastReport = await api("/api/radio/robot/check", { method: "POST", body: programBody() });
      renderReport(lastReport);
    } catch (error) { renderReport(null, error.message); }
  }

  async function programRobot() {
    const team = program.team || robot().team_number;
    if (!confirm(`Program the radio at ${program.address || robot().address || "192.168.69.1"} as team ${team}'s robot radio? ` +
      "Its Wi-Fi restarts for under a minute.")) return;
    const box = $("#robot-report");
    box.replaceChildren(el("div", { class: "muted", style: "margin-top:12px" }, el("span", { class: "spinner" }),
      " Programming the radio and waiting for it to come back (up to two minutes)…"));
    try {
      const response = await fetch("/api/radio/robot/program", { method: "POST", headers: { "Content-Type": "application/json" },
        body: JSON.stringify(programBody()) });
      const data = await response.json().catch(() => ({}));
      if (!response.ok) {
        lastReport = data.report || null;
        renderReport(lastReport, data.error || response.statusText);
        return;
      }
      lastReport = data;
      renderReport(lastReport);
      toast("The robot radio is programmed");
      loadPlaces();
    } catch (error) { renderReport(null, error.message); }
  }

  function input(key, attributes, placeholder) {
    const node = el("input", Object.assign({ placeholder }, attributes));
    node.value = program[key];
    node.oninput = () => { program[key] = node.value.trim(); };
    return node;
  }

  function steps(items) {
    return el("ol", { class: "radio-steps" }, items.map((item) => el("li", {}, item)));
  }

  function render() {
    if (!setup || !$("#radio")) return;
    const profile = setup.profile;
    const modes = profile.modes || {};
    const team = teamText();
    const ports = (profile.switch && profile.switch.ports) || {};
    const cards = [];

    cards.push(el("div", { class: "setup-card" },
      el("h3", {}, "Your robot's Wi-Fi"),
      el("p", { class: "muted" }, "The robot radio joins a 6 GHz network named after its team number, with this key. " +
        "Normal mode makes the field radio that network; FMS mode gives Galaxia the same key for the team. Press Save after a change."),
      field("Team number", bind(["robot_radio", "team_number"], { type: "number" })),
      keyInput("wpa_key_6ghz", "6 GHz key (field Wi-Fi)", "What the robot radio and the field radio share. Keep it the same unless you program the robot radio again."),
      keyInput("wpa_key_24ghz", "2.4 GHz key (optional)", "For the 2.4 GHz network the robot radio puts up for a laptop when it has no field to join (DIP switch 3 on). Empty uses the 6 GHz key.")));

    cards.push(el("div", { class: "setup-card" },
      el("h3", {}, "Where it is set now"),
      el("p", { class: "muted" }, "The field radio and Galaxia, checked against the saved team number and key."),
      el("div", { id: "radio-places" }),
      el("div", { class: "inline", style: "margin-top:12px" },
        el("button", { class: "btn ghost", onclick: () => { places = null; renderPlaces(); loadPlaces(); } }, "Check again"))));

    cards.push(el("div", { class: "setup-card wide" },
      el("h3", {}, "Program a robot radio"),
      el("p", { class: "muted" }, "Gives a VH-109 robot radio the team number and key above, over a cable from the field. " +
        "Do it once: the radio then links in FMS mode and in normal mode."),
      steps([
        "Save the team number and key above.",
        "Power the robot radio: the robot switched on, or the radio on its 12 V or PoE adapter.",
        el("span", {}, "Cable its ", el("strong", {}, "DS"), " or ", el("strong", {}, "RIO"), " port into a spare switch port on the field network " +
          "(not a driver station port: those are on their own VLANs in FMS mode), or into the port this computer uses (" +
          (ports.fms || 8) + ") through a small switch."),
        el("span", {}, "Have the field in ", el("strong", {}, "FMS mode"), ". In normal mode the field radio has the same address (192.168.69.1), " +
          "so unplug the field radio's cable (port " + (ports.ap || 7) + ") for the minute this takes."),
        "Press Check, then Program. The radio's Wi-Fi restarts; its address stays 192.168.69.1 on the cable and becomes 10." +
          (robot().team_number ? Math.floor(robot().team_number / 100) + "." + (robot().team_number % 100) : "TE.AM") + ".1 on the robot's network.",
        "Unplug it and put it back on the robot.",
      ]),
      el("div", { class: "row" },
        field("Radio address", input("address", {}, robot().address || "192.168.69.1"), "Its management address on the cable. A radio already on a team's network is also at 10.TE.AM.1."),
        field("Radio API password", input("password", { type: "password", autocomplete: "off" }, "Usually none"), "Only if one was set on the robot radio. Not kept.")),
      el("details", { class: "radio-other" },
        el("summary", {}, "A visiting team's radio"),
        el("p", { class: "muted" }, "For another team's robot in FMS mode: its team number and the WPA key Galaxia has for it " +
          "(Galaxia → Setup → Teams, or Reports → WPA Keys). These are used for this radio only and not saved."),
        el("div", { class: "row" },
          field("Team number", input("team", { type: "number" }, team)),
          field("6 GHz key", input("key", { spellcheck: "false", autocomplete: "off" }, "Galaxia's key for the team")))),
      el("div", { class: "inline", style: "margin-top:10px" },
        el("button", { class: "btn", onclick: checkRobot }, "Check"),
        el("button", { class: "btn primary", onclick: programRobot }, "Program")),
      el("div", { id: "robot-report" })));

    cards.push(el("div", { class: "setup-card" },
      el("h3", { style: `color:${(modes.fms && modes.fms.color) || "inherit"}` }, "How it works in FMS mode"),
      steps([
        "The field radio runs Vivid-Hosting's practice access point firmware. Before each match Galaxia gives it a network for each team in the match, named after the team number, with the WPA key Galaxia has for that team.",
        `Your robot (team ${team}): each switch to FMS mode gives Galaxia the key above, and so does the button under "Where it is set now". Nothing else to do.`,
        "Other teams: in Galaxia → Setup → Teams, give each team a WPA key (Generate Missing WPA Keys), then program their radio with it under \"A visiting team's radio\".",
        "Load a match with the team in it: its robot links once the field radio has its network, and the Field monitor shows the radio link.",
        "Driver station: plug it into the station's switch port. Galaxia's address for it is 10.TE.AM.x, given out by the field radio.",
      ])));

    cards.push(el("div", { class: "setup-card" },
      el("h3", { style: `color:${(modes.normal && modes.normal.color) || "inherit"}` }, "How it works in normal mode"),
      steps([
        `The field radio runs the ordinary VH-109 firmware in access point mode: one network, named ${team}, with the key above. The field app sets this on each switch to normal mode.`,
        "Your robot radio joins it as it would at home. Only one robot drives in normal mode: the one with this team number.",
        "Driver station: plug it into any station port (every port is on one network) and drive with the FRC Driver Station as usual.",
        "To change the team or key: change them here and Save, press \"Give the field radio the saved team and key\" above, and program the robot radio again.",
      ])));

    // The field radio: its password and each mode's firmware, which were on Setup.
    const fieldCard = [el("h3", {}, "Field radio (" + ((profile.radio && profile.radio.model) || "VH-109") + ")"),
      el("p", { class: "muted" }, "The VH-109 on switch port " + (ports.ap || 7) + ". Each mode change flashes the firmware for that mode " +
        "and checks it. Put both .img.enc files from Vivid-Hosting in the firmware folder beside this app; the checksums of the current releases are built in."),
      secret("radioPassword", "Field radio password"),
      el("div", { class: "hint", style: "margin:-4px 0 12px" }, "The VH-109's API password, if one was set on it. Leave it empty if none was set.")];
    for (const [id, mode] of Object.entries(modes).sort((a, b) => (a[1].order || 0) - (b[1].order || 0))) {
      fieldCard.push(el("h4", { style: `color:${mode.color};margin:14px 0 6px` }, mode.title), ...modeRadioFields(id, mode, modes));
    }
    cards.push(el("div", { class: "setup-card wide" }, ...fieldCard));

    $("#radio").replaceChildren(...cards);
    renderPlaces();
    renderReport(lastReport);
  }

  window.renderRadioTab = render;
  window.radioTab = (active) => {
    if (active) {
      places = null;
      loadPlaces();
    }
  };
  if (location.hash === "#radio") window.radioTab(true);
})();

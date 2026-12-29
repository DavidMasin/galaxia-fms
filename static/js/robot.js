// The robot page: how the robot is now, the values that somebody pinned, and the recordings. It asks for them again and
// again, so what is on the page is never older than it says.

$(function () {
  const {ask, chart, codeOf, fieldOf, icon, length, make, modes, nameOf, query, shown, valueName, when} = RobotShared;
  const graphSeconds = 30;
  const oldest = 2; // Seconds after which what the robot said is not known any more.
  let status = null;
  let statusAt = 0;
  let charts = {};         // By the name of the value.
  let chosen = [];         // The recordings to compare.
  let list = [];
  let listed = "";         // What the list was made for, to make it anew only when something changed.
  let hovering = null;

  // --- Now ---

  const drawState = function () {
    const waited = statusAt ? (performance.now() - statusAt) / 1000 : Infinity;
    const age = status && status.age !== null ? status.age + waited : null;
    const known = status && status.enabled !== null && status.connected && age !== null && age <= oldest;
    let state = "unknown";
    let words = "Not known whether it is enabled";
    if (status && !status.connected) {
      words = status.resting ? "Left alone during the match" : "Not connected";
    } else if (known) {
      state = status.enabled ? "enabled" : "disabled";
      words = status.eStop ? "Emergency stopped, says the robot" : !status.enabled ? "Disabled, says the robot" :
        "Enabled" + (status.mode ? ": " + modes[status.mode].toLowerCase() : "");
    }
    $("#robotState").attr("data-state", state).text(words);
    $("#robotBattery").text(known || status && status.battery !== null && age <= oldest ?
      shown(status.battery, "V") : "–");
    return age;
  };

  const warning = (level, name, text) => make("li", "robot-" + level).append(icon(name), make("span", "", text));

  const drawStatus = function () {
    $("#robotName").text(status.team ? "Robot " + status.team : "Robot");
    $("#robotTeamFrom").text({
      team_list: "Team " + status.team + " is the only one on the team list.",
      field_app: "Team " + status.team + " is the one that Galaxia Field has for normal mode.",
    }[status.teamFrom] || "");
    const age = drawState();
    let problem = status.problem;
    if (!status.connected && !status.resting && status.team && age !== null) {
      problem += " It was last heard " + (age < 90 ? length(age) : Math.round(age / 60) + " min") + " ago.";
    }
    if (!status.connected && !status.resting && status.team) {
      problem += " Check that the robot is on.";
    }
    $("#robotProblem").toggleClass("d-none", !problem);
    $("#robotProblemText").text(problem);
    const network = "10." + Math.floor(status.team / 100) + "." + status.team % 100;
    $("#robotAddressHelp").toggleClass("d-none", status.connected || status.resting || !status.team);
    $("#robotAddressAdd").text("netsh interface ipv4 add address \"Ethernet\" " + network + ".250 255.255.255.0");
    $("#robotAddressRemove").text("netsh interface ipv4 delete address \"Ethernet\" " + network + ".250");
    $("#robotCode").text(codeOf(status.code) || (status.connected ? "The program does not say" : "–"));
    const recording = status.recording;
    $("#robotRecording").text(recording ? "Now, " + length(recording.seconds) : status.connected ?
      "Starts when it is enabled" : "–");
    $("#robotRecord").empty().append(icon(recording && recording.byHand ? "bi-stop-fill" : "bi-record-circle"),
      recording && recording.byHand ? " End the recording" : recording ? " Keep recording when disabled" : " Record now")
      .prop("disabled", !status.connected);
    $("#robotHolder").text(!status.holder ? "Nobody said" : status.holder.name +
      (status.holder.note ? ", " + status.holder.note : "") + ", since " + moment(status.holder.since).format("HH:mm"));
    const warnings = status.limits.filter((limit) => limit.over).map((limit) => warning("error", "bi-exclamation-triangle",
      limit.name + " is " + (limit.kind === "above" || limit.kind === "below" ?
        shown(limit.now) + ", " + limit.kind + " its limit of " + limit.value : limit.kind)));
    status.alerts.forEach((alert) => warnings.push(warning(alert.level,
      {error: "bi-x-octagon", warning: "bi-exclamation-triangle", info: "bi-info-circle"}[alert.level], alert.text)));
    $("#robotWarnings").empty().append(warnings);

    const box = $("#robotConsole");
    const atEnd = box[0].scrollHeight - box[0].scrollTop - box[0].clientHeight < 40;
    box.text(status.console.map((line) => line.text).join("\n") || "Nothing yet. It shows what the program puts on a " +
      "topic named Console, as logging libraries do.");
    if (atEnd) {
      box.scrollTop(box[0].scrollHeight);
    }
    drawPins();
  };

  const readStatus = async function () {
    try {
      const asked = performance.now();
      status = await ask("GET", "");
      statusAt = asked;
      $("#robotFailed").addClass("d-none");
      drawStatus();
      const key = [status.recording && status.recording.id, status.newest && JSON.stringify(status.newest)].join();
      if (key !== listed) {
        listed = key;
        await readRecordings(true);
      }
    } catch (error) {
      $("#robotFailed").removeClass("d-none").text(error.message);
      drawState();
    }
  };

  // --- Pinned values ---

  const hover = function (at) {
    hovering = at;
    Object.values(charts).forEach((one) => one.point(at));
  };

  const drawPins = function () {
    const names = status.pins;
    $("#robotNoPins").toggleClass("d-none", names.length > 0);
    Object.keys(charts).filter((name) => !names.includes(name)).forEach(function (name) {
      charts[name].box.remove();
      delete charts[name];
    });
    names.filter((name) => !charts[name]).forEach(function (name) {
      charts[name] = chart(name, hover);
      charts[name].actions.append(make("button", "btn btn-link btn-sm p-0", "Unpin").attr({type: "button",
        "aria-label": "Unpin " + name}).on("click", () => pin(name, false)));
      $("#robotCharts").append(charts[name].box);
    });
  };

  const readHistory = async function () {
    if (!status || !status.pins.length || !status.connected) {
      return;
    }
    const names = status.pins;
    const [history, now] = await Promise.all([ask("GET", "/history" + query(names, {seconds: graphSeconds})),
      ask("GET", "/values" + query(names))]);
    const values = Object.fromEntries(now.values.map((value) => [value.name, value]));
    history.series.forEach(function (series) {
      const value = values[series.name];
      if (!charts[series.name]) {
        return;
      }
      if (value && !series.times.length) {
        series.times = [-graphSeconds]; // Not a number: only what it is now.
        series.values = [value.value];
      }
      series.kind = value ? value.kind : "number";
      series.color = "var(--robot-first)";
      charts[series.name].draw({
        live: true, from: -graphSeconds, to: 0, series: [series],
        limits: status.limits.filter((limit) => limit.topic === series.name && ["above", "below"].includes(limit.kind))
          .map((limit) => limit.value),
      });
      charts[series.name].point(hovering);
    });
  };

  const failed = (error) => $("#robotFailed").removeClass("d-none").text(error.message);

  const pin = async function (name, on) {
    const pins = status.pins.filter((one) => one !== name);
    try {
      status.pins = (await ask("PATCH", "/settings", {pins: on ? pins.concat(name) : pins})).pins;
      drawPins();
      await readValues();
    } catch (error) {
      failed(error);
    }
  };

  // --- All values ---

  let rows = {};
  const readValues = async function () {
    const search = $("#valuesSearch").val();
    const answer = await ask("GET", "/values?" + new URLSearchParams({search: search, limit: 150}));
    if (search !== $("#valuesSearch").val()) {
      return;
    }
    const next = {};
    const body = $("#values");
    answer.values.forEach(function (value) {
      let row = rows[value.name];
      if (!row) {
        row = {now: make("td", "num"), button: make("button", "btn btn-secondary btn-sm").attr("type", "button")};
        row.button.on("click", () => pin(value.name, !status.pins.includes(value.name)));
        row.node = make("tr").append(valueName(value.name), row.now, make("td").append(row.button));
      }
      const pinned = status && status.pins.includes(value.name);
      row.now.toggleClass("robot-text", value.kind === "text").text(shown(value.value, value.unit));
      row.button.text(pinned ? "Unpin" : "Pin").attr("aria-label", (pinned ? "Unpin " : "Pin ") + value.name);
      next[value.name] = row;
    });
    if (Object.keys(next).join("\n") !== Object.keys(rows).join("\n")) {
      body.children().detach();
      body.append(Object.values(next).map((row) => row.node));
    }
    rows = next;
    $("#valuesMore").text(answer.total > answer.values.length ? answer.values.length + " of " + answer.total +
      " values. Type a part of a name to find the others." : answer.total ? answer.total + " values" :
      search ? "No value has this in its name." : "They show once a robot is connected.");
  };

  // --- Recordings ---

  const line = function (recording) {
    const check = make("input", "form-check-input").attr({type: "checkbox",
      "aria-label": "Compare " + nameOf(recording)}).prop("checked", chosen.includes(recording.id))
      .prop("disabled", recording.goingOn).on("change", function () {
        chosen = chosen.filter((id) => id !== recording.id);
        if (this.checked) {
          chosen = chosen.concat(recording.id).slice(-2);
        }
        drawRecordings();
      });
    const result = {good: ["bi-hand-thumbs-up", " Worked"], bad: ["bi-hand-thumbs-down", " Did not work"]}[recording.result];
    const troubles = recording.limits.length + recording.alerts.filter((alert) => alert.level !== "info").length;
    const name = make("div").append(recording.goingOn ? make("span", "", nameOf(recording)) :
      make("a", "", nameOf(recording)).attr("href", "/robot/recordings/" + recording.id),
    make("small", "", [when(recording.started), fieldOf(recording), codeOf(recording.code),
      recording.note.slice(0, 80)].filter(Boolean).join(" · ")));
    const star = make("button", "btn btn-secondary btn-sm").attr({type: "button", "aria-pressed": recording.starred,
      "aria-label": (recording.starred ? "Take the star off " : "Put a star on ") + nameOf(recording),
      title: "A recording with a star is kept when room is made"})
      .append(icon(recording.starred ? "bi-star-fill" : "bi-star")).on("click", async function () {
        try {
          Object.assign(recording, await ask("PATCH", "/recordings/" + recording.id, {starred: !recording.starred}));
          drawRecordings();
        } catch (error) {
          failed(error);
        }
      });
    return make("div", "robot-recording").append(check, name,
      make("span", "robot-fact", recording.goingOn ? "Going on" : length(recording.seconds)),
      make("span", "robot-fact", recording.batteryLow ? "Lowest " + shown(recording.batteryLow, "V") : ""),
      make("span", "robot-fact").append(result ? [icon(result[0]), result[1]] : troubles ?
        [icon("bi-exclamation-triangle"), troubles === 1 ? " 1 warning" : " " + troubles + " warnings"] : ""), star);
  };

  const drawRecordings = function () {
    $("#recordings").empty().append(list.map(line));
    $("#recordingsCompare").prop("disabled", chosen.length !== 2);
  };

  // The page of driver practice links to the recordings of one run.
  let run = new URLSearchParams(location.search).get("run") || "";
  $("#recordingsAll").toggleClass("d-none", !run).on("click", function () {
    run = "";
    history.replaceState(null, "", location.pathname);
    $(this).addClass("d-none");
    readAgain();
  });

  const readRecordings = async function (anew) {
    const search = {limit: 25, search: $("#recordingsSearch").val()};
    if (run) {
      search.run = run;
    }
    if ($("#recordingsStarred").prop("checked")) {
      search.starred = "1";
    }
    if (!anew && list.length) {
      search.before = list.at(-1).id;
    } else if (anew) {
      search.limit = Math.max(list.length, 25);
    }
    const answer = await ask("GET", "/recordings?" + new URLSearchParams(search));
    if (search.search !== $("#recordingsSearch").val()) {
      return;
    }
    list = anew ? answer.recordings : list.concat(answer.recordings);
    chosen = chosen.filter((id) => list.some((recording) => recording.id === id));
    $("#recordingsMore").toggleClass("d-none", answer.recordings.length < search.limit);
    const nothing = !search.search && !search.starred && !run;
    $("#recordingsNone").toggleClass("d-none", list.length > 0).text(nothing ? "Each time the robot is enabled, what it " +
      "does is recorded here by itself." : "No recording fits.");
    $("#recordingsUsed").text(answer.usedBytes ? (answer.usedBytes / 1e9).toFixed(2) + " of " +
      Number((answer.mostBytes / 1e9).toFixed(1)) + " GB used" : "");
    drawRecordings();
  };
  const readAgain = () => readRecordings(true).catch(failed);
  let typing = 0;
  $("#recordingsSearch").on("input", function () {
    clearTimeout(typing);
    typing = setTimeout(readAgain, 250);
  });
  $("#recordingsStarred").on("change", readAgain);
  $("#recordingsMore").on("click", () => readRecordings(false).catch(failed));
  $("#recordingsCompare").on("click", function () {
    const [newer, older] = [...chosen].sort().reverse();
    location.href = "/robot/recordings/" + newer + "?with=" + older;
  });

  // --- Buttons and boxes ---

  $("#robotRecord").on("click", async function () {
    try {
      await ask("POST", "/record", {on: !(status.recording && status.recording.byHand)});
      await readStatus();
    } catch (error) {
      failed(error);
    }
  });

  // The moment is kept at the press; the words can come after it. So the box says when the press was.
  let markedAt = 0;
  $("#robotMark").on("click", function () {
    markedAt = performance.now();
    $("#markFailed").text("");
    $("#markText").val("");
    bootstrap.Modal.getOrCreateInstance("#robotMarkBox").show();
  });
  $("#robotMarkBox").on("shown.bs.modal", () => $("#markText").trigger("focus"));
  $("#markForm").on("submit", async function (event) {
    event.preventDefault();
    try {
      await ask("POST", "/marks", {text: $("#markText").val(), ago: (performance.now() - markedAt) / 1000});
      bootstrap.Modal.getInstance("#robotMarkBox").hide();
    } catch (error) {
      $("#markFailed").text(error.message);
    }
  });

  const saveHolder = async function (name, note) {
    try {
      status = Object.assign(status, await ask("POST", "/holder", {name: name, note: note}));
      drawStatus();
      bootstrap.Modal.getInstance("#robotHolderBox").hide();
    } catch (error) {
      $("#holderFailed").text(error.message);
    }
  };
  $("#robotHolderBox").on("show.bs.modal", function () {
    $("#holderFailed").text("");
    $("#holderName").val(status && status.holder ? status.holder.name : "");
    $("#holderNote").val(status && status.holder ? status.holder.note : "");
  });
  $("#holderForm").on("submit", function (event) {
    event.preventDefault();
    saveHolder($("#holderName").val(), $("#holderNote").val());
  });
  $("#holderNobody").on("click", () => saveHolder("", ""));

  const kinds = {above: "is above", below: "is below", on: "is on", off: "is off"};
  const limitRow = function (limit) {
    const kind = make("select", "form-select").attr({"data-of": "kind", "aria-label": "When"}).append(
      Object.entries(kinds).map(([value, words]) => make("option", "", words).val(value))).val(limit.kind);
    const value = make("input", "form-control").attr({type: "number", step: "any", "data-of": "value",
      "aria-label": "Limit"}).val(limit.value);
    kind.on("change", () => value.toggleClass("invisible", !["above", "below"].includes(kind.val()))).trigger("change");
    const row = make("div", "robot-limit").data("id", limit.id).append(
      make("input", "form-control").attr({type: "text", list: "valueNames", "data-of": "topic", placeholder: "Value",
        "aria-label": "Value", autocomplete: "off"}).val(limit.topic),
      make("input", "form-control").attr({type: "text", "data-of": "name", placeholder: "Call it", maxlength: 80,
        "aria-label": "Name of the limit"}).val(limit.name), kind, value);
    return row.append(make("button", "btn btn-outline-danger", "Remove").attr("type", "button")
      .on("click", () => row.remove()));
  };
  $("#limitAdd").on("click", () => $("#limits").append(limitRow({id: "", topic: "", name: "", kind: "above", value: ""})));
  $("#limits").on("input", "[data-of=topic]", async function () {
    const search = this.value;
    const answer = await ask("GET", "/values?" + new URLSearchParams({search: search, limit: 20})).catch(() => null);
    if (answer && search === this.value) {
      $("#valueNames").empty().append(answer.values.filter((value) => value.kind !== "text")
        .map((value) => make("option").val(value.name)));
    }
  });
  $("#robotSettings").on("show.bs.modal", async function () {
    $("#settingsFailed").text("");
    try {
      const settings = await ask("GET", "/settings");
      $("#settingsTeam").val(settings.team || "").attr("placeholder", status && status.team || "");
      $("#settingsAddress").val(settings.address);
      $("#settingsRecord").prop("checked", settings.record);
      $("#settingsMost").val(Number((settings.mostBytes / 1e9).toFixed(2)));
      $("#limits").empty().append(settings.limits.map(limitRow));
    } catch (error) {
      $("#settingsFailed").text(error.message);
    }
    $("#settingsRobot").prop("disabled", !(status && status.manage));
    $("#settingsWatch").toggleClass("d-none", !status || status.manage);
  });
  $("#settingsForm").on("submit", async function (event) {
    event.preventDefault();
    const change = {
      limits: $("#limits .robot-limit").get().map(function (row) {
        const of = (name) => $(row).find("[data-of=" + name + "]").val().trim();
        return {id: $(row).data("id") || "", topic: of("topic"), name: of("name"), kind: of("kind"),
          value: Number(of("value"))};
      }),
    };
    if (status && status.manage) {
      Object.assign(change, {team: Number($("#settingsTeam").val()), address: $("#settingsAddress").val().trim(),
        record: $("#settingsRecord").prop("checked"), mostBytes: Math.round(Number($("#settingsMost").val()) * 1e9)});
    }
    try {
      await ask("PATCH", "/settings", change);
      bootstrap.Modal.getInstance("#robotSettings").hide();
      await readStatus();
    } catch (error) {
      $("#settingsFailed").text(error.message);
    }
  });

  // Each reading waits for the one before, so that a slow network does not pile them up; and nothing is asked for while
  // nobody looks.
  const again = async function (read, pause) {
    if (!document.hidden) {
      await read().catch(() => {}); // The status says it when Galaxia does not answer.
    }
    setTimeout(() => again(read, pause), pause);
  };
  again(readStatus, 500).then(() => {
    again(readHistory, 200);
    again(readValues, 500);
  });
  setInterval(drawState, 500);
  $(window).on("resize", () => Object.values(charts).forEach((one) => one.redraw()));
});

// The page of one recording: what people say about it, its values over time, and next to those of another recording.

$(function () {
  const {ask, chart, codeOf, ends, fieldOf, icon, length, make, modes, nameOf, number, query, shown, valueName,
    when} = RobotShared;
  const mostGraphs = 12;
  const id = decodeURIComponent(location.pathname.split("/").pop());
  const path = "/recordings/" + encodeURIComponent(id);
  const address = new URLSearchParams(location.search);
  let recording = null;
  let other = null;
  let values = [];
  let names = address.getAll("value");
  let align = address.get("align") || "start";
  let zoom = null; // From and to in seconds, or null for all of it.
  let charts = [];
  let asked = 0;

  // What is on the page is in its address, so that it can be sent to somebody.
  const keepAddress = function () {
    const search = new URLSearchParams();
    names.forEach((name) => search.append("value", name));
    if (other) {
      search.set("with", other.id);
      search.set("align", align);
    }
    history.replaceState(null, "", location.pathname + (search.size ? "?" + search : ""));
  };
  const failed = (error) => $("#recordingFailed").removeClass("d-none").text(error.message);

  // startOf is the second at which a mode began, from which two recordings are laid over each other.
  const startOf = function (one) {
    const change = align === "start" ? null : one.modes.find((change) => change.mode === align);
    return change ? change.at : 0;
  };
  // How far the other recording's times have to move.
  const shift = () => other ? startOf(recording) - startOf(other) : 0;

  const bands = function () {
    return recording.modes.map(function (change, i) {
      const next = recording.modes[i + 1];
      return {name: modes[change.mode] || change.mode, off: change.mode === "disabled", from: change.at,
        to: next ? next.at : recording.seconds};
    }).filter((band) => !band.off);
  };
  const moments = () => recording.marks.concat((recording.fieldMarks || []).slice(0, 300),
    recording.alerts.filter((alert) => alert.at > 0), recording.limits).map((one) => one.at);

  const hover = (at) => charts.forEach((one) => one.point(at));
  const choose = function (from, to) {
    zoom = {from: from, to: to};
    drawCharts();
  };

  const seriesOf = async function (one, by, color, label) {
    if (!names.length) {
      return [];
    }
    const range = {points: 1500};
    if (zoom) {
      range.from = Math.max(zoom.from - by, 0);
      range.to = Math.max(zoom.to - by, 0.001);
    }
    const answer = await ask("GET", "/recordings/" + one.id + "/series" + query(names, range));
    return answer.series.map((series) => Object.assign(series, {
      times: series.times.map((time) => time + by), color: color, label: label, end: one.seconds + by,
    }));
  };

  const drawCharts = async function () {
    keepAddress();
    const mine = ++asked;
    const by = shift();
    let all;
    try {
      all = await Promise.all([seriesOf(recording, 0, "var(--robot-first)", other ? "This one" : ""),
        other ? seriesOf(other, by, "var(--robot-second)", "The other") : []]);
    } catch (error) {
      failed(error);
      return;
    }
    if (mine !== asked) {
      return;
    }
    $("#recordingFailed").addClass("d-none");
    const from = zoom ? zoom.from : Math.min(0, by);
    const to = zoom ? zoom.to : Math.max(recording.seconds, other ? other.seconds + by : 0, 0.1);
    $("#recordingCharts").empty();
    charts = names.map(function (name) {
      const one = chart(name, hover, choose);
      one.actions.append(make("button", "btn btn-link btn-sm p-0", "Remove").attr({type: "button",
        "aria-label": "Remove the graph of " + name}).on("click", () => show(name, false)));
      $("#recordingCharts").append(one.box);
      one.draw({from: from, to: to, series: all.flatMap((list) => list.filter((series) => series.name === name)),
        bands: bands(), moments: moments()});
      return one;
    });
    if (!names.length) {
      $("#recordingCharts").append(make("p", "text-secondary", "No value is chosen yet."));
    }
    $("#recordingWhole").toggleClass("d-none", !zoom);
    $("#recordingAlign").toggleClass("d-none", !other);
    $("#recordingLegend").empty().append(other ? [
      make("span").append(make("span", "robot-key").css("background", "var(--robot-first)"),
        document.createTextNode("This one: " + nameOf(recording) + ", " + when(recording.started))),
      make("span").append(make("span", "robot-key").css("background", "var(--robot-second)"),
        make("a", "", "The other: " + nameOf(other) + ", " + when(other.started))
          .attr("href", "/robot/recordings/" + other.id)),
    ] : []);
    $("#recordingCsv").attr("href", "/api/v1/robot" + path + "/log.csv" + query(names))
      .toggleClass("disabled", !names.length);
  };

  const show = function (name, on) {
    names = names.filter((one) => one !== name);
    if (on) {
      names = names.concat(name).slice(-mostGraphs);
    }
    drawValues();
    drawCharts();
  };

  const drawValues = function () {
    const words = $("#recordingSearch").val().toLowerCase().split(/\s+/);
    const found = values.filter((value) => words.every((word) => value.name.toLowerCase().includes(word)));
    $("#recordingValues").empty().append(found.slice(0, 200).map(function (value) {
      const on = names.includes(value.name);
      return make("tr").append(valueName(value.name),
        make("td", "num", value.kind === "number" ? number(value.min) : ""),
        make("td", "num", value.kind === "number" ? number(value.max) : ""),
        make("td", value.kind === "text" ? "robot-text" : "num", shown(value.last)),
        make("td").append(value.kind === "text" ? "" : make("button", "btn btn-secondary btn-sm", on ? "Remove" : "Graph")
          .attr({type: "button", "aria-label": (on ? "Remove the graph of " : "Graph of ") + value.name})
          .on("click", () => show(value.name, !on))));
    }));
    $("#recordingValuesMore").text(found.length > 200 ? "200 of " + found.length +
      " values. Type a part of a name to find the others." : found.length + " values");
  };

  const drawEvents = function () {
    const events = recording.modes.map((change) => [change.at, "bi-circle", modes[change.mode] || change.mode]);
    recording.alerts.forEach((alert) => events.push([alert.at, alert.level === "info" ? "bi-info-circle" :
      "bi-exclamation-triangle", alert.text]));
    recording.limits.forEach((limit) => events.push([limit.at, "bi-exclamation-triangle", limit.name +
      " beyond its limit for " + number(limit.seconds) + " s" + (limit.worst ? ", at worst " + number(limit.worst) : "")]));
    recording.marks.forEach((mark) => events.push([mark.at, "bi-pin-angle", (mark.text || "Marked") +
      (mark.by ? " (" + mark.by + ")" : "")]));
    (recording.fieldMarks || []).slice(0, 300).forEach((mark) => events.push([mark.at, "bi-broadcast-pin", mark.text +
      (mark.exactMs >= 1 ? ", give or take " + number(mark.exactMs) + " ms" : "")]));
    events.sort((a, b) => a[0] - b[0]);
    if (recording.end) {
      events.push([recording.seconds, "bi-flag", ends[recording.end] || recording.end]);
    }
    $("#recordingEvents").empty().append(events.map(([at, name, text]) => make("li").append(
      make("span", "num", at.toFixed(1) + " s"), icon(name), make("span", "", text))));
  };

  const drawNotes = function () {
    const pressed = (button, on) => button.attr("aria-pressed", on);
    pressed($("#recordingGood"), recording.result === "good");
    pressed($("#recordingBad"), recording.result === "bad");
    pressed($("#recordingStar"), recording.starred).empty().append(icon(recording.starred ? "bi-star-fill" : "bi-star"),
      recording.starred ? " Kept" : " Keep it");
    document.title = nameOf(recording) + " - Robot - Galaxia FMS";
  };

  const drawFacts = function () {
    const facts = ["Robot " + recording.team, when(recording.started), length(recording.seconds)];
    if (recording.batteryLow) {
      facts.push("battery " + shown(recording.batteryStart, "V") + ", at its lowest " + shown(recording.batteryLow, "V"));
    }
    if (fieldOf(recording)) {
      facts.push(fieldOf(recording));
    }
    if (recording.code) {
      facts.push("code " + codeOf(recording.code));
    }
    if (recording.incomplete) {
      facts.push("some values are missing, as the disk was too slow");
    }
    $("#recordingFacts").text(facts.join(" · "));
  };

  let saving = 0;
  const save = async function (change) {
    const mine = ++saving;
    $("#recordingSaved").text("Saving…");
    try {
      const answer = await ask("PATCH", path, change);
      Object.assign(recording, {title: answer.title, note: answer.note, result: answer.result, starred: answer.starred});
      drawNotes();
      if (mine === saving) {
        $("#recordingSaved").text("Saved");
      }
    } catch (error) {
      $("#recordingSaved").text("Not saved: " + error.message);
    }
  };
  let typing = 0;
  $("#recordingTitle, #recordingNote").on("input", function () {
    clearTimeout(typing);
    $("#recordingSaved").text("Not saved yet");
    typing = setTimeout(() => save({title: $("#recordingTitle").val(), note: $("#recordingNote").val()}), 600);
  }).on("change", function () {
    clearTimeout(typing);
    save({title: $("#recordingTitle").val(), note: $("#recordingNote").val()});
  });
  $("#recordingGood").on("click", () => save({result: recording.result === "good" ? "" : "good"}));
  $("#recordingBad").on("click", () => save({result: recording.result === "bad" ? "" : "bad"}));
  $("#recordingStar").on("click", () => save({starred: !recording.starred}));
  $("#recordingSearch").on("input", drawValues);
  $("#recordingWhole").on("click", function () {
    zoom = null;
    drawCharts();
  });
  $("#recordingAlign").val(align).on("change", function () {
    align = this.value;
    zoom = null;
    drawCharts();
  });
  $("#recordingWith").on("change", async function () {
    try {
      other = this.value ? await ask("GET", "/recordings/" + this.value) : null;
      zoom = null;
      drawCharts();
    } catch (error) {
      failed(error);
    }
  });
  let sure = false;
  $("#recordingDelete").on("click", async function () {
    if (!sure) {
      sure = true;
      $(this).text("Press again to delete it for good");
      setTimeout(() => {
        sure = false;
        $(this).text("Delete");
      }, 5000);
      return;
    }
    const answer = await fetch("/api/v1/robot" + path, {method: "DELETE"}).catch(() => null);
    if (answer && answer.ok) {
      location.href = "/robot";
      return;
    }
    failed(new Error(answer ? (await answer.json().catch(() => ({}))).error || "It could not be deleted." :
      "Galaxia does not answer."));
  });
  $(window).on("resize", () => charts.forEach((one) => one.redraw()));

  const start = async function () {
    const [mine, summary, robot, list] = await Promise.all([ask("GET", path), ask("GET", path + "/values"), ask("GET", ""),
      ask("GET", "/recordings?limit=100")]);
    recording = mine;
    values = summary.values;
    if (!names.length) {
      // What was pinned is what somebody works on; without that, the battery at least.
      const there = new Set(values.map((value) => value.name));
      names = robot.pins.filter((name) => there.has(name));
      if (!names.length) {
        names = values.filter((value) => /batteryvoltage$/i.test(value.name)).slice(0, 1).map((value) => value.name);
      }
    }
    $("#recordingWith").append(make("option", "", "nothing").val(""), list.recordings.filter((one) =>
      one.id !== id && !one.goingOn).map((one) => make("option", "", nameOf(one) + ", " + when(one.started)).val(one.id)));
    const wanted = address.get("with");
    if (wanted) {
      other = await ask("GET", "/recordings/" + encodeURIComponent(wanted)).catch(() => null);
      if (other && !$("#recordingWith option").get().some((option) => option.value === wanted)) {
        $("#recordingWith").append(make("option", "", nameOf(other) + ", " + when(other.started)).val(other.id));
      }
      $("#recordingWith").val(other ? wanted : "");
    }
    $("#recordingTitle").val(recording.title).attr("placeholder", nameOf(recording));
    $("#recordingNote").val(recording.note);
    $("#recordingLog").attr("href", "/api/v1/robot" + path + "/log.wpilog");
    $("#recordingFilm").append(FilmLinks.place("robot", id, "", {started: recording.started, more: true}));
    $("#recordingDeleteBox").toggleClass("d-none", !robot.manage);
    $("#recordingAll").removeClass("d-none");
    drawFacts();
    drawNotes();
    drawEvents();
    drawValues();
    await drawCharts();
  };
  start().catch(failed);
});

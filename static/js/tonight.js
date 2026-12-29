// The page of the evening. The day is in the page's address, so that it can be sent to somebody.

$(function () {
  const {ask, length, make, number} = RobotShared;
  const {clock, counted, draw, isWriting} = CodeEntry;
  const asked = new URLSearchParams(location.search).get("day") || "today";
  let drawn = "";

  const row = (time, text) => make("li").append(make("span", "num", clock(time)), make("span", "", text));
  const list = (box, rows, none) => $(box).empty().append(rows.length ? rows : make("li", "text-secondary", none));

  const drawAll = function (evening) {
    const day = moment(evening.day, "YYYY-MM-DD");
    const current = moment().isBefore(evening.to);
    $("#tonightDay").text((current ? "Tonight, " : "") + day.format("dddd D MMMM"));
    $("#tonightBefore").attr("href", "/tonight?day=" + day.clone().subtract(1, "day").format("YYYY-MM-DD"));
    $("#tonightAfter").toggleClass("d-none", current)
      .attr("href", "/tonight?day=" + day.clone().add(1, "day").format("YYYY-MM-DD"));
    $("#tonightPdf").attr("href", "/reports/pdf/tonight?day=" + evening.day);

    $("#tonightStarts").text(evening.starts);
    $("#tonightCodes").text(evening.codes + " surely with new code");
    $("#tonightDriven").text(evening.secondsDriven < 3600 ? length(evening.secondsDriven) :
      Math.floor(evening.secondsDriven / 3600) + " h " + Math.floor(evening.secondsDriven / 60) % 60 + " min");
    $("#tonightEnables").text(counted(evening.enables, "time", "times"));
    $("#tonightBattery").text(evening.battery ? number(evening.battery.volts) + " V" : "–");
    $("#tonightBatteryAt").empty().append(evening.battery ? make("a", "", "Recording of " + clock(evening.battery.started))
      .attr("href", "/robot/recordings/" + encodeURIComponent(evening.battery.recording)) : "No recording says it");
    const runs = evening.practice.reduce((sum, one) => sum + one.runs, 0);
    $("#tonightRuns").text(counted(runs, "run", "runs"));
    $("#tonightDrivers").text(evening.practice.filter((one) => one.driver).map((one) => one.driver + " " + one.runs)
      .join(", "));
    $("#tonightFromRecordings").toggleClass("d-none", !evening.fromRecordings);

    $("#tonightCode").empty().append(evening.code.length ? evening.code.map((entry) => draw(entry, evening.from)) :
      make("p", "text-secondary mb-0", "No code was seen on a robot."));
    list("#tonightFaults", evening.faults.map((fault) => row(fault.first, (fault.level === "error" ? "Error: " :
      "Warning: ") + fault.text + (fault.count > 1 ? " (" + fault.count + " times)" : ""))),
    "None that the robot or Galaxia told of.");
    list("#tonightNotes", evening.notes.map((note) => make("li").append(make("span", "num", clock(note.started)),
      make("a", "", [{good: "Worked", bad: "Did not work"}[note.result], note.title, note.note].filter(Boolean).join(". "))
        .attr("href", "/robot/recordings/" + encodeURIComponent(note.recording)),
      FilmLinks.place("robot", note.recording, "recording of " + clock(note.started),
        {started: note.started}))), "Nobody wrote any.");
    $("#tonightLetInBox").toggleClass("d-none", !evening.letIn);
    list("#tonightLetIn", (evening.letIn || []).map((one) => row(one.at, one.text + ", by " + one.by)),
      "None in Galaxia. Those from before may still have been there.");
    $("#tonightAll").removeClass("d-none");
  };

  const read = async function () {
    try {
      const evening = await ask("GET", "/tonight?" + new URLSearchParams({day: asked}));
      $("#tonightFailed").addClass("d-none");
      const key = JSON.stringify(evening);
      if (key !== drawn && !isWriting()) {
        drawn = key;
        drawAll(evening);
      }
    } catch (error) {
      $("#tonightFailed").removeClass("d-none").text(error.message);
    }
  };
  const loop = () => read().then(() => setTimeout(loop, 15000));
  loop();
});

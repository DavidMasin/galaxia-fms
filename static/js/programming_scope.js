// Side by side: a sensor of the field above a value of the robot, on one time line. Galaxia has both by its own clock.

$(function () {
  const {ask, chart, query} = RobotShared;
  const length = 20; // Seconds.
  let paused = false;
  let charts = {};
  let polled = {name: "", times: [], values: []}; // What is not a number has no history, so it is kept here.

  const hover = function (at) { Object.values(charts).forEach(function (one) { one.point(at); }); };
  const show = function (which, series) {
    if (!charts[which] || charts[which].name !== series.name) {
      if (charts[which]) { charts[which].box.remove(); }
      charts[which] = Object.assign(chart(series.name, hover), {name: series.name});
      $("#scope")[which === "sensor" ? "prepend" : "append"](charts[which].box);
    }
    series.color = which === "sensor" ? "var(--robot-second)" : "var(--robot-first)";
    charts[which].draw({live: true, from: -length, to: 0, series: [series]});
  };
  const drop = function (which) {
    if (charts[which]) { charts[which].box.remove(); }
    delete charts[which];
  };

  const readRobot = async function (name) {
    const [now, history] = await Promise.all([ask("GET", "/values" + query([name])),
      ask("GET", "/history" + query([name], {seconds: length}))]);
    const value = now.values[0];
    if (!value) { return "The robot has no value of this name now."; }
    if (value.kind === "text") { return "This value is a text, and a graph takes a number, or on and off."; }
    const series = history.series[0];
    if (value.kind === "flag") {
      const at = performance.now() / 1000;
      if (polled.name !== name) { polled = {name: name, times: [], values: []}; }
      // It is asked for ten times a second and says since when it is so, unless it changed twice in between.
      if (polled.values.at(-1) !== value.value) {
        polled.times.push(polled.times.length ? Math.max(at - value.age, polled.times.at(-1)) : at - value.age);
        polled.values.push(value.value);
      }
      while (polled.times.length > 1 && polled.times[1] < at - length) {
        polled.times.shift();
        polled.values.shift();
      }
      Object.assign(series, {kind: "flag", times: polled.times.map(function (time) { return Math.max(time - at, -length); }),
        values: polled.values.slice()});
    }
    show("robot", series);
    return "";
  };

  const read = async function () {
    const sensor = $("#scopeSensor").val();
    const value = $("#scopeValue").val().trim();
    let problem = "";
    if (!paused && document.visibilityState === "visible") {
      if (sensor) {
        try {
          const answer = await DevicePages.request("GET", "/api/v1/bench/history" + query([sensor], {seconds: length}));
          show("sensor", answer.series[0]);
        } catch (error) {
          problem = error.message;
        }
      } else {
        drop("sensor");
      }
      if (value) {
        try {
          problem = await readRobot(value) || problem;
        } catch (error) {
          problem = error.message;
        }
        if (problem) { drop("robot"); }
      } else {
        drop("robot");
      }
      $("#scopeProblem").text(problem);
      $("#scopePause").prop("disabled", !sensor && !value);
    }
    setTimeout(read, sensor || value ? 100 : 500);
  };

  let searched = null;
  $("#scopeValue").on("input focus", function () {
    clearTimeout(searched);
    searched = setTimeout(async function () {
      try {
        const answer = await ask("GET", "/values?" + new URLSearchParams({search: $("#scopeValue").val(), limit: 40}));
        $("#scopeValues").empty().append(answer.values.filter(function (one) { return one.kind !== "text"; })
          .map(function (one) { return $("<option>").val(one.name); }));
      } catch (error) {
        $("#scopeProblem").text(error.message);
      }
    }, 200);
  });
  $("#scopePause").on("click", function () {
    paused = !paused;
    $(this).text(paused ? "Go on" : "Hold still");
  });

  let known = "";
  $(document).on("bench", function (_, status) {
    const sensors = status.sensors.filter(function (one) { return one.type !== "text"; });
    const names = sensors.map(function (one) { return one.device + "/" + one.channel; });
    if (names.join() === known) { return; }
    known = names.join();
    const chosen = $("#scopeSensor").val();
    $("#scopeSensor").empty().append($("<option value=''>Choose</option>"), sensors.map(function (one, i) {
      return $("<option>").val(names[i]).text(one.name === one.deviceName ? one.name : one.deviceName + ", " + one.name);
    })).val(names.includes(chosen) ? chosen : "");
  });
  read();
});

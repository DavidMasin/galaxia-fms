// The check of the robot on the robot page: a strip that is always live, the whole check with what to do, and the
// connection over the evening. Words that come from the robot go in as text.

$(function () {
  const {ask, chart, icon, make} = RobotShared;
  const oldest = 6000; // Milliseconds after which the strip says nothing any more.
  const states = {
    ok: ["bi-check-circle", "well"], warn: ["bi-exclamation-triangle", "look at it"], bad: ["bi-x-octagon", "wrong"],
    unknown: ["bi-question-circle", "not known"],
  };
  let open = false;     // The whole check is shown, not only the strip.
  let measuring = false;
  let result = null;
  let resultAt = 0;

  const linesOf = (check) => check.lines.concat(check.notKnown.map((one) => Object.assign({state: "unknown"}, one)));

  const drawStrip = function () {
    const fresh = result && performance.now() - resultAt < oldest;
    $("#robotCheckWords").text(!fresh ? "Galaxia does not answer, so it is not known how the robot is." : result.words)
      .attr("data-state", fresh ? result.state : "");
    $("#robotCheckStrip").empty().append(fresh ? linesOf(result).map(function (line) {
      const [picture, word] = states[line.state] || states.unknown;
      return make("li", "robot-chip").attr({"data-state": line.state, title: line.words})
        .append(icon(picture), make("span", "", line.name), make("span", "visually-hidden", ": " + word));
    }) : []);
  };

  const drawLines = function () {
    $("#robotCheckAll").toggleClass("d-none", !open || !result);
    if (!open || !result) {
      return;
    }
    const order = ["bad", "warn", "ok"];
    const lines = [...result.lines].sort((a, b) => order.indexOf(a.state) - order.indexOf(b.state));
    const row = function (line) {
      const [picture, word] = states[line.state] || states.unknown;
      const text = make("div").append(make("strong", "", line.name), " ", make("span", "visually-hidden", word + "."),
        make("span", "", line.words));
      if (line.quote) {
        text.append(make("div", "robot-quote", line.quote));
      }
      if (line.fix) {
        text.append(make("div", "robot-fix", line.fix));
      }
      return make("li").attr("data-state", line.state).append(icon(picture), text);
    };
    $("#robotCheckLines").empty().append(lines.map(row));
    $("#robotCheckUnknown").toggleClass("d-none", !result.notKnown.length);
    $("#robotCheckUnknownLines").empty().append(result.notKnown.map((one) => row(Object.assign({state: "unknown"}, one))));
    $("#robotCheckAt").text("Checked at " + moment(result.at).format("HH:mm:ss") + ".");
  };

  const take = function (check) {
    result = check;
    resultAt = performance.now();
  };

  const look = async function () {
    if (!document.hidden && !measuring) {
      const check = await ask("GET", "/check").catch(() => null);
      if (check && !measuring) {
        take(check);
      }
    }
    drawStrip();
    setTimeout(look, 1500);
  };

  $("#robotCheckRun").on("click", async function () {
    const button = $(this).prop("disabled", true);
    measuring = true;
    $("#robotCheckFailed").text("");
    $("#robotCheckWords").attr("data-state", "").text("Measuring the link to the robot for 3 seconds");
    try {
      take(await ask("GET", "/check?measure=1"));
      open = true;
    } catch (error) {
      $("#robotCheckFailed").text(error.message);
    }
    measuring = false;
    button.prop("disabled", false);
    drawStrip();
    drawLines();
  });
  $("#robotCheckClose").on("click", function () {
    open = false;
    drawLines();
    $("#robotCheckRun").trigger("focus");
  });

  // --- The connection over the evening ---

  let evening = null;
  let graphs = [];
  const hover = (at) => graphs.forEach((one) => one.point(at));
  const seconds = (time) => new Date(time).getTime() / 1000;

  const drawEvening = function () {
    const {points, every} = evening;
    $("#robotLagWords").empty().append(evening.words.map((words) => make("p", "mb-1", words)));
    $("#robotLagGraphs").empty();
    graphs = [];
    const there = points.filter((point) => point.state === "connected" || point.state === "silent");
    if (!there.length) {
      return;
    }
    const to = seconds(evening.now);
    const from = Math.max(seconds(points[0].at), to - 60 * Number($("#robotLagLength").val()));
    // Each stretch in which it was slow or gone, as one band.
    const bands = [];
    points.forEach(function (point, i) {
      if (point.state === "connected") {
        return;
      }
      const start = seconds(point.at);
      const end = point.state === "silent" ? start + every : i + 1 < points.length ? seconds(points[i + 1].at) : to;
      const name = {silent: "Lost", away: "Not there", resting: "Match"}[point.state];
      const last = bands.at(-1);
      if (last && last.name === name && start - last.to < every) {
        last.to = end;
      } else {
        bands.push({from: start, to: end, name: name});
      }
    });
    const series = function (key, color, label, unit) {
      const one = {color: color, label: label, unit: unit, kind: "number", times: [], values: []};
      points.forEach(function (point, i) {
        const at = seconds(point.at);
        one.times.push(at);
        one.values.push(point[key]);
        // Nothing holds longer than its ten seconds: a robot that is away has no delay.
        if (i + 1 === points.length || seconds(points[i + 1].at) - at > every * 2) {
          one.times.push(at + every);
          one.values.push(null);
        }
      });
      return one;
    };
    const first = "var(--robot-first)";
    const second = "var(--robot-second)";
    [
      ["Delay to the robot and back, in ms: as a rule, and above it the worst", [series("delayMs", first, "As a rule", "ms"),
        series("worstMs", second, "At worst", "ms")], [100]],
      ["Radio signal above the noise, in dB", [series("signalDb", first, "", "dB")], [20]],
      ["Used by the robot, in Mbit/s", [series("usedMbps", first, "", "Mbit/s")], []],
      ["Battery at its lowest, in V", [series("battery", first, "", "V")], []],
    ].filter(([, list]) => list[0].values.some((value) => value !== null)).forEach(function ([name, list, limits]) {
      const one = chart(name, hover);
      $("#robotLagGraphs").append(one.box);
      one.draw({from: from, to: to, series: list, bands: bands, limits: limits,
        moments: points.filter((point) => point.started).map((point) => seconds(point.at)),
        clock: (at) => moment(at * 1000).format("HH:mm"), exactClock: (at) => moment(at * 1000).format("HH:mm:ss")});
      graphs.push(one);
    });
  };

  const readEvening = async function () {
    try {
      evening = await ask("GET", "/connection?minutes=" + $("#robotLagLength").val());
      drawEvening();
      $("#robotLagFailed").text("");
    } catch (error) {
      $("#robotLagFailed").text(error.message);
    }
  };
  $("#robotLag").on("toggle", function () {
    if (this.open) {
      readEvening();
    }
  });
  $("#robotLagLength").on("change", readEvening);
  setInterval(() => $("#robotLag").prop("open") && !document.hidden && readEvening(), 10000);
  $(window).on("resize", () => graphs.forEach((one) => one.redraw()));

  look();
});

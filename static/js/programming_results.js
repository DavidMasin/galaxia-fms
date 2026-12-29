// The results of one measurement. It asks for them once a second, which also keeps a test going that was started here.

$(function () {
  const id = decodeURIComponent(location.pathname.split("/").pop());
  const api = "/api/v1/bench";
  const path = api + "/measurements/" + encodeURIComponent(id);
  const {value, verdict, what} = ProgrammingShared;
  let one = null;
  let drawn = "";

  const cell = function (text, number) { return $("<td>").toggleClass("num", !!number).text(text); };
  const change = function (method, where, body) {
    return DevicePages.request(method, where, body).then(read).catch(DevicePages.fail);
  };

  // One line for each group with a dot for each result: what lies apart is different, what mixes is not.
  const plot = function (results) {
    const groups = one.groups.filter(function (group) { return group.count > 0; }).slice(0, 6);
    const box = $("#plot").empty();
    if (!groups.length) { return; }
    const counted = results.filter(function (result) { return !result.leftOut && !result.missed; });
    const rows = groups.map(function (group) {
      return counted.filter(function (result) { return result.group === group.key; });
    });
    const all = rows.flat().map(function (result) { return result.value; });
    let low = Math.min.apply(null, all);
    let high = Math.max.apply(null, all);
    if (high - low < 1e-6) { low -= 0.5; high += 0.5; }
    const width = Math.max(box.width(), 280);
    const height = 34;
    const x = function (at) { return 12 + (at - low) / (high - low) * (width - 24); };
    const svg = function (tag, attributes, text) {
      const node = document.createElementNS("http://www.w3.org/2000/svg", tag);
      Object.keys(attributes).forEach(function (name) { node.setAttribute(name, attributes[name]); });
      if (text !== undefined) { node.textContent = text; }
      return node;
    };
    const image = svg("svg", {viewBox: "0 0 " + width + " " + (groups.length * (height + 18) + 20), role: "img",
      "aria-label": "A dot for each result, a line for each code", class: "bench-plot"});
    groups.forEach(function (group, i) {
      const top = i * (height + 18);
      const middle = top + 18 + height / 2;
      image.append(svg("text", {x: 12, y: top + 13}, group.words.slice(0, Math.floor(width / 7))),
        svg("line", {class: "base", x1: 12, x2: width - 12, y1: middle, y2: middle}));
      rows[i].forEach(function (result) {
        const dot = svg("circle", {class: i === 0 ? "newest" : "", cx: x(result.value), cy: middle, r: 6});
        dot.append(svg("title", {}, value(result.value, one.unit)));
        image.append(dot);
      });
      image.append(svg("line", {class: "average", x1: x(group.average), x2: x(group.average), y1: middle - 13,
        y2: middle + 13}));
    });
    const bottom = groups.length * (height + 18) + 14;
    image.append(svg("text", {x: 12, y: bottom}, value(low, one.unit)),
      svg("text", {x: width - 12, y: bottom, "text-anchor": "end"}, value(high, one.unit)));
    box.append(image);
  };

  const draw = function (answer) {
    one = answer.measurement;
    $("#content").removeClass("d-none");
    $("#results").toggleClass("may-change-it", answer.mayChange);
    $("#name").text(one.name);
    $("#what").text(what(one));
    $("#note").text(one.note);
    $("#test").toggleClass("d-none", one.kind !== "test").text(one.test ? "End the test" : "Start the test");
    $("#now").text(!one.test ? "" : (one.test.lampOn ? "Lamp on, " : "Get ready, ") + (one.test.done + 1) + " of " +
      (one.test.done + one.test.left));
    const key = JSON.stringify([one.groups, answer.results, one.unit]);
    if (key === drawn) { return; }
    drawn = key;
    verdict($("#verdict"), one.verdict);
    $("#table").attr("href", path + "/results.csv");
    $("#unit").text({s: "Seconds", times: "Times", "m/s": "Metres a second"}[one.unit]);
    $("#groups").empty().append(one.groups.map(function (group) {
      return $("<tr>").append(cell(group.words), cell(group.count, true), cell(group.missed, true),
        cell(value(group.average, one.unit), true), cell(value(group.best, one.unit), true),
        cell(value(group.spread, one.unit), true));
    }));
    const words = {};
    one.groups.forEach(function (group) { words[group.key] = group.words; });
    $("#list").empty().append(answer.results.length ? answer.results.map(function (result) {
      const toggle = $("<button type='button' class='btn btn-secondary btn-sm'>")
        .text(result.leftOut ? "Count it" : "Leave it out")
        .on("click", function () { change("POST", path + "/results/" + result.id, {leftOut: !result.leftOut}); });
      return $("<tr>").toggleClass("left-out", result.leftOut).append(cell(moment(result.at).format("D MMM HH:mm:ss")),
        cell(result.missed ? "No answer" : value(result.value, one.unit, result.exact) +
          (result.leftOut ? ", left out" : ""), true),
        cell(words[result.group] || ""),
        $("<td>").append(result.recording ?
          $("<a>").attr("href", "/robot/recordings/" + result.recording).text("Open") : ""),
        $("<td class='may-change no-print'>").append(toggle));
    }) : $("<tr>").append($("<td colspan='5' class='text-secondary'>").text("Nothing yet.")));
    plot(answer.results);
  };

  const read = function () {
    return DevicePages.request("GET", path).then(function (answer) {
      $("#problem").addClass("d-none");
      draw(answer);
    }).catch(function (error) {
      $("#problem").text(error.message).removeClass("d-none");
    });
  };

  $("#test").on("click", function () { change("POST", path + "/test", {on: one.test === null}); });
  $("#forget").on("click", function () {
    // The second press does it, so that one slip of a finger deletes nothing.
    if ($(this).data("sure")) {
      $(this).data("sure", false).text("Delete all results");
      change("DELETE", path + "/results");
      return;
    }
    $(this).data("sure", true).text("Really delete all?");
    setTimeout(() => $(this).data("sure", false).text("Delete all results"), 4000);
  });
  $(window).on("resize", function () { drawn = ""; });
  const again = function () { read().then(function () { setTimeout(again, one && one.test ? 250 : 1000); }); };
  again();
});

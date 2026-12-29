// The Programming page. Everything it shows comes from the feed, and every button is a request to /api/v1/bench, so a
// phone and a laptop beside each other show the same.

$(function () {
  const api = "/api/v1/bench";
  const colours = {
    green: "#00ff00", red: "#ff0000", blue: "#0000ff", yellow: "#ffc800", purple: "#a000ff", white: "#ffffff",
  };
  let status = null;
  let clockOffset = 0; // The FMS's clock minus this browser's, in milliseconds.
  let editing = null;
  let typing = false; // Somebody types what they try now.
  let setsUpDevices = false;
  const drawn = {};

  const seconds = function (value, digits) {
    return value === null ? "–" : value.toFixed(digits === undefined ? 2 : digits) + " s";
  };
  const line = function (text) { return $("<div class='small-line'>").text(text); };
  const link = function (href, text) { return $("<a>").attr("href", href).text(text); };
  const button = function (text, action) {
    return $("<button type='button' class='btn btn-secondary btn-sm'>").text(text).on("click", action);
  };

  const send = function (method, path, body) {
    return DevicePages.request(method, api + path, body);
  };
  const post = function (path, body) { return send("POST", path, body || {}).catch(DevicePages.fail); };
  const pathOf = function (item) {
    return "/outputs/" + encodeURIComponent(item.device) + "/" + encodeURIComponent(item.channel);
  };

  const ago = function (since) {
    const passed = Math.max(0, (Date.now() + clockOffset - Date.parse(since)) / 1000);
    if (passed < 10) { return passed.toFixed(1) + " s"; }
    if (passed < 120) { return Math.floor(passed) + " s"; }
    if (passed < 7200) { return Math.floor(passed / 60) + " min"; }
    return Math.floor(passed / 3600) + " h";
  };

  // What an item is called: a device with one part goes by its own name.
  const nameOf = function (item) {
    return item.name === item.deviceName ? item.name : item.deviceName + ", " + item.name;
  };

  // Keeps one box for each item of a list, and builds it anew only when what it is made of changes, so that a finger or
  // a text being typed never loses the box it is in.
  const boxes = function (list, items, keyOf, shapeOf, build, update, empty) {
    const known = drawn[list] = drawn[list] || {};
    const box = $("#" + list);
    const keys = items.map(keyOf);
    Object.keys(known).filter(function (key) { return !keys.includes(key); }).forEach(function (key) {
      known[key].element.remove();
      delete known[key];
    });
    items.forEach(function (item, i) {
      const key = keys[i];
      const shape = JSON.stringify(shapeOf(item));
      if (!known[key] || known[key].shape !== shape) {
        const element = $("<div class='bench-item'>");
        build(element, item);
        if (known[key]) { known[key].element.replaceWith(element); }
        known[key] = {element: element, shape: shape};
      }
      const element = known[key].element;
      if (box.children(".bench-item").get(i) !== element[0]) {
        const before = box.children(".bench-item").eq(i);
        if (before.length) { before.before(element); } else { box.append(element); }
      }
      update(element, item);
    });
    box.children(".empty").remove();
    if (items.length === 0) { box.append($("<div class='empty text-secondary'>").append(empty)); }
  };

  const channelKey = function (item) { return item.device + "/" + item.channel; };

  const sensorValue = function (sensor) {
    if (!sensor.online) { return "Not connected"; }
    if (sensor.value === null) { return "Nothing yet"; }
    if (sensor.type === "digital") {
      if (sensor.safety) { return sensor.value ? "Safe" : "STOP pressed"; }
      return sensor.value ? "On" : "Off";
    }
    if (typeof sensor.value === "number") {
      return Math.round(sensor.value * 1000) / 1000 + (sensor.unit ? " " + sensor.unit : "");
    }
    return sensor.value === "" ? "(empty)" : sensor.value;
  };

  const drawSensors = function () {
    boxes("sensors", status.sensors, channelKey, function (sensor) { return [nameOf(sensor), sensor.topic]; },
      function (element, sensor) {
        element.append($("<div class='name'>").text(nameOf(sensor)), $("<div class='value'>"),
          $("<div class='small-line since'>"), $("<div class='small-line count'>"), $("<code>").text(sensor.topic));
      }, function (element, sensor) {
        element.toggleClass("on", sensor.online && sensor.type === "digital" && !sensor.safety && sensor.value === 1)
          .toggleClass("away", !sensor.online);
        element.find(".value").text(sensorValue(sensor));
        element.find(".since").text(sensor.since === null ? "" : "For " + ago(sensor.since));
        let count = "";
        if (sensor.count !== null && !sensor.safety) {
          count = (sensor.type === "counter" ? "Counted " : "Came on ") + sensor.count +
            (sensor.count === 1 ? " time" : " times");
          if (sensor.lastOnSec !== null) { count += ", last for " +
            (sensor.lastOnSec < 0.1 ? Math.round(sensor.lastOnSec * 1000) + " ms" : seconds(sensor.lastOnSec)); }
        }
        element.find(".count").text(count);
      }, ["No sensor yet. ", link("/setup/electronics", "Add one"), ", or ",
        link("/setup/devices/virtual", "make a virtual one"), " to try this page."]);
  };

  const groupRow = function (group, unit) {
    return $("<tr>").append($("<td>").text(group.words), $("<td class='num'>").text(group.count),
      $("<td class='num'>").text(ProgrammingShared.value(group.average, unit)),
      $("<td class='num'>").text(ProgrammingShared.value(group.best, unit)));
  };

  const drawMeasurements = function () {
    boxes("measurements", status.measurements, function (one) { return one.id; },
      function (one) { return [one.name, one.kind, one.lamp, one.windowSec, one.distanceM, one.times, one.startText, one.stopText]; },
      function (element, one) {
        const buttons = $("<div class='buttons'>");
        if (one.kind === "test") {
          buttons.append(button("", function () {
            const now = status.measurements.find(function (item) { return item.id === one.id; });
            post("/measurements/" + one.id + "/test", {on: now.test === null});
          }).addClass("test may-change"));
        }
        buttons.append($("<a class='btn btn-secondary btn-sm'>").attr("href", "/programming/measurements/" + one.id)
          .text("Results"),
        button("Drop the last", function () { post("/stopwatches/" + one.id + "/clear", {last: true}); })
          .addClass("may-change"),
        button("Change", function () { edit(one.id); }).addClass("may-change"));
        element.append($("<div class='name'>").text(one.name), line(ProgrammingShared.what(one)),
          $("<div class='value' role='status'>"), $("<div class='bench-verdict'>"),
          $("<table class='table table-sm mb-0 bench-groups'>").append($("<thead>").append($("<tr>").append(
            $("<th>").text("Code and what was tried"), $("<th class='num'>").text("Results"),
            $("<th class='num'>").text("Average"), $("<th class='num'>").text("Best"))), $("<tbody>")),
          $("<div class='small-line text-warning note'>"), buttons);
      }, function (element, one) {
        element.toggleClass("on", one.since !== null || one.test !== null);
        ProgrammingShared.verdict(element.find(".bench-verdict"), one.verdict);
        element.find("table").toggleClass("d-none", one.groups.length === 0)
          .find("tbody").empty().append(one.groups.slice(0, 3).map(function (group) { return groupRow(group, one.unit); }));
        element.find(".note").text(one.note);
        element.find(".test").text(one.test === null ? "Start the test" : "End the test");
      }, "None yet. Measure the time from when the robot is enabled to a sensor, for example, change the code, and see " +
        "whether it got faster.");
    if (!typing) { $("#trying").val(status.trying); }
    $("#tryingSave").prop("disabled", $("#trying").val().trim() === status.trying);
    drawClocks();
  };

  // What runs between two messages of the feed.
  const drawClocks = function () {
    if (status === null) { return; }
    status.measurements.forEach(function (one) {
      const known = (drawn.measurements || {})[one.id];
      if (!known) { return; }
      let text = one.last === null ? "Ready" : ProgrammingShared.value(one.last, one.unit, one.lastExact);
      if (one.test !== null) {
        const which = (one.test.done + 1) + " of " + (one.test.done + one.test.left);
        text = one.test.lampOn && one.since !== null ? "Lamp on, " + which + ": " + ago(one.since) : "Get ready, " + which;
      } else if (one.since !== null) {
        text = one.kind === "count" ? one.counted + " times in " + ago(one.since) : "Running, " + ago(one.since);
      }
      known.element.find(".value").text(text);
    });
    status.sensors.forEach(function (sensor) {
      const known = (drawn.sensors || {})[channelKey(sensor)];
      if (known && sensor.since !== null) { known.element.find(".since").text("For " + ago(sensor.since)); }
    });
  };

  const showing = function (output) {
    const shows = output.shows;
    if (!output.online) { return "Not connected"; }
    if (output.type === "sound") { return "Sound"; }
    if (shows === null) { return "Off"; }
    if (shows.text !== undefined) { return shows.text === "" ? "Empty" : shows.text; }
    if (output.type === "display") { return String(shows.v); }
    if (shows.seg) { return "In parts"; }
    if (shows.p) {
      const words = (shows.c || []).map(function (colour) {
        return Object.keys(colours).find(function (name) { return colours[name] === colour; }) || colour;
      });
      return shows.p === "off" ? "Off" : (shows.p === "solid" ? words : [shows.p].concat(words)).join(" ");
    }
    if (output.type === "pwm") { return Math.round(shows.v * 100) + " %"; }
    return shows.v ? "On" : "Off";
  };

  const controls = function (output) {
    const set = function (value) { return post(pathOf(output), {value: value}); };
    const row = $("<div class='buttons may-change'>");
    const typed = function (placeholder, label) {
      const input = $("<input class='form-control form-control-sm'>")
        .attr({placeholder: placeholder, "aria-label": label});
      const form = $("<form class='d-flex gap-2 w-100'>").append(input,
        $("<button type='submit' class='btn btn-secondary btn-sm'>").text(output.type === "sound" ? "Play" : "Show"));
      return form.on("submit", function (event) {
        event.preventDefault();
        if (input.val().trim() !== "") { set(input.val().trim()); }
      });
    };
    switch (output.type) {
      case "led_strip":
        Object.keys(colours).forEach(function (name) {
          row.append($("<button type='button' class='swatch'>").css("background", colours[name])
            .attr({"aria-label": name, title: name}).on("click", function () { set(name); }));
        });
        row.append(button("Off", function () { set("off"); }), typed("blink red 300", "Lights in words"));
        break;
      case "display":
        row.append(typed("A text or a number", "Text to show"));
        break;
      case "sound":
        return row.append(typed("buzzer", "Name of the sound"));
      case "pwm":
        [0, 0.25, 0.5, 1].forEach(function (level) {
          row.append(button(level === 0 ? "Off" : level * 100 + " %", function () { set(level); }));
        });
        break;
      default:
        row.append(button("On", function () { set(true); }), button("Off", function () { set(false); }));
    }
    return row.append(button("As usual", function () { set(null); }).addClass("release"));
  };

  // A box that is ticked by the feed and not by the click, since the feed says whether it is so.
  const box = function (output, kind, label, change) {
    const id = kind + "-" + output.device + "-" + output.channel;
    const tick = $("<input type='checkbox' class='form-check-input'>").addClass(kind).attr("id", id)
      .on("change", function () {
        const on = this.checked;
        this.checked = !on;
        change(on);
      });
    return $("<div class='form-check'>").append(tick,
      $("<label class='form-check-label'>").attr("for", id).text(label));
  };

  const drawOutputs = function () {
    boxes("outputs", status.outputs, channelKey, function (output) {
      return [nameOf(output), output.type, output.topic, output.nothingMoves, setsUpDevices];
    }, function (element, output) {
      const lamp = output.nothingMoves === null ? null : box(output, "lamp",
        "It is a lamp or the like. Nothing on it moves.",
        function (sure) { post(pathOf(output) + "/nothing_moves", {sure: sure}); });
      if (lamp !== null) { lamp.find("input").prop({checked: output.nothingMoves, disabled: !setsUpDevices}); }
      if (output.nothingMoves === false) {
        element.append($("<div class='name'>").text(nameOf(output)), $("<div class='value'>"),
          line("Is it a motor? Galaxia cannot tell, so it stays off here until somebody who sets up devices is sure."),
          lamp, $("<div class='small-line asks'>"), $("<code>").text(output.topic));
        return;
      }
      element.append($("<div class='name'>").text(nameOf(output)), $("<div class='value'>"),
        $("<div class='small-line hand'>"), controls(output),
        box(output, "robot", "Robot code may switch it", function (may) {
          post(pathOf(output) + "/robot", {may: may});
        }).addClass("may-change"), lamp,
        $("<div class='small-line asks'>"), $("<code>").text(output.topic));
    }, function (element, output) {
      element.toggleClass("on", output.byHand).toggleClass("away", !output.online);
      element.find(".value").text(showing(output));
      element.find(".hand").text(output.byHand ? "Switched by hand" : "");
      element.find(".release").prop("disabled", !output.byHand);
      element.find(".robot").prop("checked", output.robot);
      element.find(".asks").toggleClass("text-warning", output.problem !== "").text(
        output.robotAsks === null || output.robotAsks === undefined ? "" :
          "Robot code asks for " + JSON.stringify(output.robotAsks) + (output.problem ? ": " + output.problem : ""));
    }, ["No lamp, light or sound yet. ", link("/setup/electronics", "Add one"), "."]);
  };

  const drawRobot = function () {
    const robot = status.robot;
    const state = !robot.on ? ["secondary", "Not shared"] :
      robot.connected ? ["success", "Connected"] : ["warning", "Not connected"];
    $("#robotState").attr("class", "badge text-bg-" + state[0]).text(state[1]);
    $("#robotLink").text(robot.on ? "Stop sharing" : "Share with the robot");
    $("#robotText").text(!robot.on ?
      "Share the field's sensors with the robot's program, and let it switch the lights you allow below." :
      robot.connected ? "The sensors are on the robot's NetworkTables at " + robot.address + "." : robot.problem +
        (robot.address ? " If it is on and the field is in normal mode, press Reach the robot in Galaxia Field on the field " +
          "computer." : ""));
    const refused = JSON.stringify(robot.refused);
    if (drawn.refused !== refused) {
      drawn.refused = refused;
      $("#robotRefused").empty().append(robot.refused.slice(0, 3).map(function (problem) {
        return line(new Date(problem.time).toLocaleTimeString() + "  Not done for robot code: " + problem.text)
          .addClass("text-warning");
      }));
    }
  };

  const drawMissing = function () {
    const missing = JSON.stringify(status.robot.missing);
    if (drawn.missing !== missing) {
      drawn.missing = missing;
      $("#robotMissing").empty().append(status.robot.missing.map(function (one) {
        return line(one.words).addClass("text-warning");
      }));
    }
  };

  const drawAlerts = function () {
    const alerts = [];
    if (status.stop) {
      alerts.push(["danger", status.stop[0].toUpperCase() + status.stop.slice(1) + ". The field's moving parts stay " +
        "still. A robot is stopped by it only while Galaxia controls the robots."]);
    }
    if (status.inMatch) {
      alerts.push(["info", "A match is running. The lights belong to the match until it is over."]);
    }
    const key = JSON.stringify(alerts);
    if (drawn.alerts !== key) {
      drawn.alerts = key;
      $("#alerts").empty().append(alerts.map(function (alert) {
        return $("<div class='alert py-2'>").addClass("alert-" + alert[0]).text(alert[1]);
      }));
    }
    $("#outputs button, #outputs input:not([type=checkbox])").not(".release").prop("disabled", status.inMatch);
  };

  const drawExample = function () {
    const sensor = status.sensors.find(function (item) { return item.type === "digital" && !item.safety; });
    const output = status.outputs.find(function (item) { return item.type === "led_strip"; }) ||
      status.outputs.find(function (item) { return item.type === "digital" || item.type === "relay"; });
    const strip = !output || output.type === "led_strip";
    $("#codeExample").text(
      "val nt = NetworkTableInstance.getDefault()\n" +
      "val sensor = nt.getBooleanTopic(\"" + (sensor ? sensor.topic : "/Galaxia/Field/goal/beam") +
      "\").subscribe(false)\n" +
      "val light = nt.get" + (strip ? "String" : "Boolean") + "Topic(\"" +
      (output ? output.topic : "/Galaxia/Ask/goal/strip") + "\").publish()\n\n" +
      (strip ? "light.set(if (sensor.get()) \"green\" else \"blink red\")" : "light.set(sensor.get())"));
  };

  const fillTriggers = function (select, chosen) {
    select.empty().append($("<option value=''>Choose</option>"));
    const add = function (trigger, text) {
      select.append($("<option>").text(text).val(JSON.stringify([trigger.device, trigger.channel, trigger.off])));
    };
    status.triggers.forEach(function (trigger) { add(trigger, trigger.text); });
    if (chosen) {
      const value = JSON.stringify([chosen.device, chosen.channel, chosen.off]);
      if (!select.children().toArray().some(function (option) { return option.value === value; })) {
        add(chosen, chosen.text);
      }
      select.val(value);
    }
  };

  const words = {
    time: {stop: "Stops when", longest: "Leave out runs longer than (seconds)"},
    count: {stop: "What to count"},
    speed: {stop: "Stops when", longest: "Leave out runs longer than (seconds)"},
    test: {stop: "The sensor that answers", longest: "Wait for the answer at most (seconds)"},
  };
  const drawKind = function () {
    const kind = $("#measureKind").val();
    $("#measureForm [data-kinds]").each(function () {
      const used = $(this).attr("data-kinds").split(" ").includes(kind);
      $(this).toggleClass("d-none", !used).find("input, select").prop("disabled", !used)
        .not("#measureShow").prop("required", used);
    });
    $("#measureStopLabel").text(words[kind].stop);
    $("#measureLongestLabel").text(words[kind].longest || "");
  };

  const edit = function (id) {
    const one = status.measurements.find(function (item) { return item.id === id; });
    const now = Object.assign({kind: "time", name: "", longestSec: 60, windowSec: 30, distanceM: 1, times: 10, pauseSec: 3,
      show: ""}, one);
    editing = one ? one.id : "";
    $("#measureTitle").text(one ? "Change the measurement" : "Add a measurement");
    $("#measureError").addClass("d-none");
    $("#measureKind").val(now.kind);
    $("#measureName").val(now.name);
    $("#measureLongest").val(now.longestSec);
    $("#measureWindow").val(now.windowSec);
    $("#measureDistance").val(now.distanceM);
    $("#measureTimes").val(now.times);
    $("#measurePause").val(now.pauseSec);
    $("#measureShow").val(now.show);
    $("#measureLamp").empty().append($("<option value=''>Choose</option>"),
      status.outputs.filter(function (output) { return output.nothingMoves !== false; }).map(function (output) {
        return $("<option>").val(channelKey(output)).text(nameOf(output));
      })).val(now.lamp || "");
    fillTriggers($("#measureStart"), one && one.kind !== "test" && Object.assign({text: one.startText}, one.start));
    fillTriggers($("#measureStop"), one && Object.assign({text: one.stopText}, one.stop));
    $("#measureDelete, #measureChanges").toggleClass("d-none", !one);
    drawKind();
    bootstrap.Modal.getOrCreateInstance("#measureModal").show();
  };

  const trigger = function (select) {
    const parts = JSON.parse(select.val());
    return {device: parts[0], channel: parts[1], off: parts[2]};
  };

  const closing = function (request) {
    request.then(function () {
      bootstrap.Modal.getOrCreateInstance("#measureModal").hide();
    }).catch(function (error) {
      $("#measureError").text(error.message).removeClass("d-none")[0].scrollIntoView();
    });
  };

  $("#measureKind").on("change", drawKind);
  $("#measureForm").on("submit", function (event) {
    event.preventDefault();
    const kind = $("#measureKind").val();
    const def = {id: editing, name: $("#measureName").val(), kind: kind, stop: trigger($("#measureStop")),
      longestSec: Number($("#measureLongest").val())};
    if (kind === "test") {
      Object.assign(def, {lamp: $("#measureLamp").val(), show: $("#measureShow").val(),
        times: Number($("#measureTimes").val()), pauseSec: Number($("#measurePause").val())});
    } else {
      def.start = trigger($("#measureStart"));
    }
    if (kind === "count") { def.windowSec = Number($("#measureWindow").val()); }
    if (kind === "speed") { def.distanceM = Number($("#measureDistance").val()); }
    closing(send("POST", "/stopwatches", def));
  });
  $("#measureDelete").on("click", function () { closing(send("DELETE", "/stopwatches/" + editing)); });
  $("#addMeasurement").on("click", function () { edit(""); });
  $("#trying").on("focus", function () { typing = true; }).on("blur", function () {
    // What was typed and not saved stays, so that a press on Save finds it.
    typing = $(this).val().trim() !== status.trying;
  }).on("input", function () {
    $("#tryingSave").prop("disabled", $(this).val().trim() === status.trying);
  });
  $("#tryingForm").on("submit", function (event) {
    event.preventDefault();
    send("POST", "/trying", {text: $("#trying").val()}).then(function () { typing = false; }).catch(DevicePages.fail);
  });
  $("#zero").on("click", function () { post("/zero"); });
  $("#robotLink").on("click", function () { post("/robot", {on: !status.robot.on}); });

  setInterval(drawClocks, 100);
  new CheesyWebsocket("/programming/websocket", {
    may: function (event) {
      setsUpDevices = event.data.devices;
      $("#programming").toggleClass("may-change-it", event.data.change)
        .toggleClass("sees-results", event.data.results);
    },
    bench: function (event) {
      status = event.data.status;
      clockOffset = Date.parse(event.data.now) - Date.now();
      drawRobot();
      drawMissing();
      drawSensors();
      drawMeasurements();
      drawOutputs();
      drawAlerts();
      drawExample();
      $(document).trigger("bench", [status]);
    },
  }, {
    open: function () { $("#feedStatus").addClass("d-none"); },
    close: function () { $("#feedStatus").removeClass("d-none"); },
  });
});

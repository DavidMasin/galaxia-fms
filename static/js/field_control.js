// The Field control page. Everything it shows comes from the feed, so every tablet shows the same; every button is a
// request to the version 1 API, and the page changes when the feed says so, not when the button was pressed.

$(function () {
  // How often a held button says that it is still held. The FMS stops the part after 700 ms without it.
  const holdRepeatMs = 250;
  const matchStates = {
    pre_match: "Before the match", countdown: "Countdown", in_match: "Match running", post_match: "Match over",
    timeout: "Timeout", post_timeout: "Timeout over",
  };
  const api = "/api/v1/";
  let status = null;
  // Whether the status came over the connection that is open now.
  let current = false;
  let may = {run: false, stop: false, signal: false, rehearse: false, manage: false};
  let holding = null;

  const post = function (path, body) {
    return DevicePages.post(path.startsWith("/") ? path : api + path, body).catch(DevicePages.fail);
  };

  const badge = function (kind, text) { return $("<span class='badge'>").addClass("text-bg-" + kind).text(text); };

  // Redraws a list only when what it shows has changed, so that a finger never loses the button it is on.
  const drawn = {};
  const redraw = function (name, value, draw) {
    const key = JSON.stringify([value, may]);
    if (drawn[name] !== key) {
      drawn[name] = key;
      draw(value);
    }
  };

  const moveUrl = function (output) {
    const parts = output.split("/").map(encodeURIComponent);
    return api + "devices/" + parts[0] + "/channels/" + parts[1] + "/move";
  };

  const letGo = function () {
    if (holding === null) {
      return;
    }
    const held = holding;
    holding = null;
    clearInterval(held.timer);
    held.button.removeClass("holding");
    // After whatever is still on its way, so that the last word is to stop.
    held.last.finally(function () {
      DevicePages.post(moveUrl(held.output), {level: 0}).catch(function () {});
    });
  };

  const hold = function (button, output) {
    letGo();
    const held = {button: button, output: output, last: Promise.resolve(), busy: false};
    const send = function () {
      if (held.busy) {
        return;
      }
      held.busy = true;
      held.last = DevicePages.post(moveUrl(output), {level: 1}).then(function () {
        held.busy = false;
      }, function (error) {
        held.busy = false;
        if (holding === held) {
          letGo();
          DevicePages.fail(error);
        }
      });
    };
    holding = held;
    button.addClass("holding");
    send();
    held.timer = setInterval(send, holdRepeatMs);
  };

  // A button that is pressed and then loses the finger, the page or the focus lets go.
  $(window).on("blur pagehide", letGo);
  $(document).on("visibilitychange", function () { if (document.hidden) { letGo(); } });

  const drawAlerts = function (current) {
    const box = $("#alerts").empty();
    const add = function (kind, text) {
      box.append($("<div class='alert py-2 mb-2'>").addClass("alert-" + kind).text(text));
    };
    if (current.broken) { add("danger", "The automations stopped working: " + current.broken); }
    if (current.loadError) { add("danger", current.loadError); }
    if (current.stop) { add("danger", "Stopped: " + current.stop + "."); }
    if (current.lock && current.movingParts && !(current.lock.active && current.stop)) {
      add("warning", "Moving parts are kept still: " + current.lock.reason + ".");
    }
    if (current.outputsOff) { add("warning", "Every output of the field is switched off."); }
    if (current.paused) { add("warning", "The automations are paused."); }
  };

  const drawNotices = function (notices) {
    $("#notices").empty().append(notices.map(function (notice) {
      return $("<div class='alert py-2 mb-2 d-flex align-items-center gap-2'>")
        .addClass(notice.warning ? "alert-warning" : "alert-info")
        .append($("<span class='me-auto'>").text(notice.text))
        .append($("<button type='button' class='btn btn-sm btn-secondary may-stop'>OK</button>")
          .on("click", function () {
          post("field_control/dismiss", {seq: notice.seq});
        }));
    }));
  };

  const drawChecks = function (checks) {
    $("#checksCard").toggleClass("d-none", checks.length === 0);
    $("#checks").empty().append(checks.map(function (check) {
      const line = $("<div class='check'>");
      line.append(check.ok ? badge("success", "OK") :
        check.ignored ? badge("secondary", "Ignored") : badge(check.onlyWarn ? "warning" : "danger", "Not ready"));
      line.append($("<span class='me-auto'>").text(check.name + (check.ok || !check.problem ? "" : ": " +
        check.problem)));
      if (!check.ok && !check.onlyWarn && may.run) {
        line.append($("<button type='button' class='btn btn-secondary btn-touch'>")
          .text(check.ignored ? "Check it again" : "Ignore for this match").on("click", function () {
            post("field_control/checks/" + check.id + "/ignore", {ignore: !check.ignored});
          }));
      }
      return line;
    }));
  };

  const drawParts = function (parts) {
    $("#movingCard").toggleClass("d-none", parts.length === 0);
    $("#partButtons").empty().append(parts.map(function (part) {
      const output = part.device + "/" + part.channel;
      const button = $("<button type='button' class='btn btn-secondary btn-touch btn-hold'>").attr("data-output",
        output)
        .append($("<span>").text("Hold: " + part.name)).prop("disabled", !may.run || !part.online);
      button.on("pointerdown", function (jqueryEvent) {
        const event = jqueryEvent.originalEvent; // This jQuery does not copy the pointer's fields.
        if (event.button === 0) {
          event.preventDefault();
          this.setPointerCapture(event.pointerId);
          hold(button, output);
        }
      }).on("pointerup pointercancel lostpointercapture", letGo).on("contextmenu", function () { return false; });
      return $("<div class='cell'>").append(button).append($("<small>"));
    }));
  };

  // The state under each part changes often, and must not replace the button being held.
  const showParts = function (parts) {
    parts.forEach(function (part, i) {
      const text = !part.online ? "Its device is offline" : part.moving ? "Moving" : part.blocked || "Still";
      $("#partButtons small").eq(i).text(text).toggleClass("text-warning", part.moving);
    });
  };

  // Which outputs do not do what they are asked to, under the reason they share.
  const drawHeld = function (outputs) {
    const reasons = new Map();
    outputs.forEach(function (output) {
      const names = reasons.get(output.reason) || [];
      names.push(output.name + " (" + output.deviceName + ")");
      reasons.set(output.reason, names);
    });
    const box = $("#heldOutputs").empty();
    reasons.forEach(function (names, reason) {
      box.append($("<div class='held'>").append(badge("warning", "Held off"))
        .append($("<div>").append($("<strong>").text(names.join(", ")))
          .append($("<div class='text-secondary'>").text(reason.charAt(0).toUpperCase() + reason.slice(1) + "."))));
    });
    if (outputs.length === 0) {
      box.append($("<span class='text-secondary'>")
        .text("Nothing is held off now."));
    }
  };

  const drawButtons = function (rules) {
    $("#noButtons").toggleClass("d-none", rules.length > 0);
    $("#runButtons").empty().append(rules.map(function (rule) {
      const button = $("<button type='button' class='btn btn-touch'>")
        .addClass(rule.running ? "btn-warning" : "btn-secondary")
        .prop("disabled", rule.off || rule.broken || (rule.running ? !may.stop : !may.run))
        .text(rule.running ? "End: " + rule.name : rule.name).on("click", function () {
          post("automations/" + rule.id + (rule.running ? "/end" : "/run"));
        });
      const text = rule.off ? "Switched off" : rule.broken ? "It has mistakes to correct" :
        rule.running ? "Step " + rule.step + " of " + rule.steps :
          rule.failed ? rule.lastText : rule.moves ? "Moves something" : "";
      return $("<div class='cell'>").append(button).append($("<small>").text(text));
    }));
  };

  const show = function () {
    if (status === null) {
      return;
    }
    $("#matchName").text(status.match);
    $("#matchState").text(matchStates[status.matchState] || status.matchState.replaceAll("_", " "))
      .toggleClass("text-bg-success", status.matchState === "in_match")
      .toggleClass("text-bg-secondary", status.matchState !== "in_match");
    redraw("alerts", {broken: status.broken, loadError: status.loadError, stop: status.stop, lock: status.lock,
      movingParts: status.movingParts.length > 0,
      outputsOff: status.outputsOff, paused: status.paused}, drawAlerts);
    redraw("notices", status.notices, drawNotices);
    redraw("checks", status.checks, drawChecks);
    redraw("parts", status.movingParts.map(function (part) {
      return {device: part.device, channel: part.channel, name: part.name, online: part.online};
    }), drawParts);
    showParts(status.movingParts);
    redraw("held", status.heldOutputs || [], drawHeld);
    redraw("buttons", status.automations.filter(function (rule) { return rule.button; }).map(function (rule) {
      return {id: rule.id, name: rule.name, running: rule.running, step: rule.step, steps: rule.steps, off: rule.off,
        broken: rule.broken, failed: rule.failed, lastText: rule.lastText, moves: rule.moves};
    }), drawButtons);
    $("#allowMoving").toggleClass("d-none", !status.lock)
      .prop("disabled", !may.run || (status.lock !== null && status.lock.active));
    $("#pauseAll").text(status.paused ? "Let automations go on" : "Pause automations")
      .prop("disabled", status.paused ? !may.run : !may.stop);
    $("#outputsOff").text(status.outputsOff ? "Let outputs work again" : "Switch every output off")
      .toggleClass("btn-outline-danger", !status.outputsOff).toggleClass("btn-secondary", status.outputsOff)
      .prop("disabled", status.outputsOff ? !may.run : !may.stop);
    if (current) {
      showFieldState(status.safeToEnter ? "success" : "danger",
        status.safeToEnter ? "Safe to enter" : "Stay off the field");
    }
    $(".signal").each(function () {
      const signal = $(this).data("signal");
      $(this).toggleClass("active", signal === "volunteers" && status.volunteers ||
        signal === "field_reset" && status.safeToEnter);
    });
    $(".may-stop").prop("disabled", !may.stop);
    $(".signal").prop("disabled", !may.signal);
    $("#rehearse").toggleClass("d-none", !may.rehearse);
    $("#setUp").toggleClass("d-none", !may.manage);
  };

  // Whether people may walk onto the field, in a word. Without a connection it is not known, and never says safe.
  const showFieldState = function (kind, text) {
    $("#fieldState").removeClass("text-bg-success text-bg-danger text-bg-secondary").addClass("text-bg-" + kind)
      .text(text);
  };

  const showLog = function (entries) {
    $("#log").empty().append((entries || []).map(function (entry) {
      return $("<div class='entry'>")
        .append($("<span class='when'>").text(new Date(entry.time).toLocaleTimeString()))
        .append($("<span>").append(entry.name ? $("<strong>").text(entry.name + ": ") : "")
          .append(document.createTextNode(entry.text)));
    }));
    if (!entries || entries.length === 0) {
      $("#log").html("<span class='text-secondary'>Nothing yet.</span>");
    }
  };

  $("#stopMoving").on("click", function () { letGo(); post("device-motion/stop"); });
  $("#allowMoving").on("click", function () { post("device-motion/allow"); });
  $("#pauseAll").on("click", function () { post(status.paused ? "automations/resume" : "automations/pause"); });
  $("#outputsOff").on("click", function () { post("field_control/outputs", {off: !status.outputsOff}); });
  $(".signal").on("click", function () { post("field_control/signal", {signal: $(this).data("signal")}); });
  $("#rehearse").on("click", function () {
    if (confirm("This plays a real match on the field: lights, sounds and moving parts work, and every robot is " +
      "bypassed. Is everyone off the field?")) {
      post("/setup/automation/rehearsal");
    }
  });

  new CheesyWebsocket("/field_control/websocket", {
    may: function (event) { may = event.data; show(); },
    status: function (event) { status = event.data; current = true; show(); },
    log: function (event) { showLog(event.data); },
  }, {
    open: function () { $("#feedStatus").addClass("d-none"); },
    close: function () {
      letGo();
      current = false;
      showFieldState("secondary", "Not known");
      $("#feedStatus").removeClass("d-none");
    },
  });
});

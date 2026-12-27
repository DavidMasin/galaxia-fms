// What Match Play shows of the field's automations: messages, checks that are not in order, and what keeps moving parts
// still. It has a feed of its own, so that nothing here can disturb the page that runs the match. The page needs only
// an element with the id fieldNotes.

$(function () {
  const box = $("#fieldNotes");
  let may = {};
  let drawn = "";
  let status = null;

  const post = function (path, body) {
    fetch("/api/v1/" + path, {
      method: "POST", headers: {"Content-Type": "application/json"}, body: JSON.stringify(body || {}),
    }).then(function (response) {
      if (!response.ok) {
        return response.json().then(function (answer) { throw new Error(answer.error); });
      }
    }).catch(function (error) {
      box.append($("<div class='alert alert-danger py-2 mb-1'>").text(error.message));
    });
  };

  const line = function (kind, text, label, action) {
    const note = $("<div class='alert d-flex align-items-center gap-2 py-2 mb-1'>").addClass("alert-" + kind)
      .append($("<span class='me-auto'>").text(text));
    if (label) {
      note.append($("<button type='button' class='btn btn-sm btn-secondary'>").text(label).on("click", action));
    }
    box.append(note);
  };

  const draw = function () {
    if (status === null) {
      return;
    }
    const notes = {
      may: may, notices: status.notices, broken: status.broken, off: status.outputsOff, paused: status.paused,
      checks: status.checks.filter(function (check) { return !check.ok && !check.ignored; }),
      lock: status.movingParts.length > 0 ? status.lock : null,
      waiting: status.automations.filter(function (rule) { return rule.moves && !rule.off && !rule.broken; }).length,
      state: status.matchState,
    };
    const key = JSON.stringify(notes);
    if (key === drawn) {
      return;
    }
    drawn = key;
    box.empty();
    if (notes.broken) { line("danger", "The automations stopped working: " + notes.broken); }
    if (notes.off) {
      line("warning", "Every output of the field is switched off.", may.run ? "Let them work" : "", function () {
        post("field_control/outputs", {off: false});
      });
    }
    if (notes.paused) {
      line("warning", "The automations are paused.", may.run ? "Let them go on" : "", function () {
        post("automations/resume");
      });
    }
    if (notes.lock) {
      line("warning", "Moving parts are kept still: " + notes.lock.reason + "." + (notes.waiting === 0 ? "" :
        " The automations that move something will not work in the match until you let them move."),
        may.run && !notes.lock.active ? "Let them move" : "", function () { post("device-motion/allow"); });
    }
    if (status.matchState === "pre_match" || status.matchState === "countdown") {
      notes.checks.forEach(function (check) {
        line(check.onlyWarn ? "warning" : "danger", check.name + ": " + check.problem,
          may.run && !check.onlyWarn ? "Ignore for this match" : "", function () {
            post("field_control/checks/" + check.id + "/ignore", {ignore: true});
          });
      });
    }
    notes.notices.forEach(function (notice) {
      line(notice.warning ? "warning" : "info", notice.text, "OK", function () {
        post("field_control/dismiss", {seq: notice.seq});
      });
    });
  };

  new CheesyWebsocket("/field_control/websocket", {
    may: function (event) { may = event.data; draw(); },
    status: function (event) { status = event.data; draw(); },
    log: function () {},
  }, {close: function () {}});
});

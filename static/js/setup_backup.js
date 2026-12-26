// The Back up and move page: downloads the field as a file, shows what restoring one would change, restores it, and goes
// back to what was there before.

$(function () {
  const showProblem = function (message) {
    $("#problem").toggleClass("d-none", !message).text(message ? message.charAt(0).toUpperCase() + message.slice(1) : "");
    if (message) {
      document.getElementById("problem").scrollIntoView({block: "center"});
    }
  };

  // Sends a form and gives its answer, or shows what is wrong. Every button waits meanwhile.
  const send = async function (path, form) {
    showProblem("");
    const buttons = $("button").not(":disabled").prop("disabled", true);
    try {
      const response = await fetch(path, {method: "POST", body: form});
      if (response.ok) {
        return response;
      }
      let answer = {};
      const text = await response.text();
      try {
        answer = JSON.parse(text);
      } catch (error) {
        answer.error = text;
      }
      if (answer.fieldApp) {
        $("#withoutFieldAppRow").removeClass("d-none");
        answer.error += ". Start it and try again, or tick “Make it without the field app's setup”.";
      }
      showProblem(answer.error || "Galaxia answered " + response.status + ".");
    } catch (error) {
      showProblem("Galaxia did not answer. Check that it is running, then open this page again to see where things stand.");
    } finally {
      buttons.prop("disabled", false);
    }
    return null;
  };

  // --- Making a backup ---

  $("#noPassword").on("change", function () {
    $("#filePassword, #filePasswordAgain").prop("disabled", this.checked);
  });

  $("#backupForm").on("submit", async function (event) {
    event.preventDefault();
    const without = $("#noPassword").prop("checked");
    const password = without ? "" : $("#filePassword").val();
    if (!without && !password) {
      showProblem("Choose a password for the file, or tick “Leave the passwords out”.");
      return;
    }
    if (!without && password !== $("#filePasswordAgain").val()) {
      showProblem("The two passwords are not the same.");
      return;
    }
    $("#backupDone").addClass("d-none");
    const response = await send("/setup/backup/file", new URLSearchParams({
      password: password, withoutFieldApp: $("#withoutFieldApp").prop("checked"),
    }));
    if (!response) {
      return;
    }
    const name = /filename="([^"]+)"/.exec(response.headers.get("Content-Disposition") || "");
    const link = document.createElement("a");
    link.href = URL.createObjectURL(await response.blob());
    link.download = name ? name[1] : "field.galaxia-field.json";
    document.body.appendChild(link);
    link.click();
    link.remove();
    setTimeout(function () { URL.revokeObjectURL(link.href); }, 60000);
    $("#backupDone").removeClass("d-none").text("Saved as " + link.download + (without ? ", without passwords." :
      ". Keep its password somewhere else than the file."));
    $("#filePassword, #filePasswordAgain").val("");
  });

  // --- Restoring one ---

  // The file and password that were looked at: what is restored is what was shown.
  let looked = null;

  const restoreForm = function (parts) {
    const form = new FormData();
    form.append("password", looked.password);
    parts.forEach(function (part) { form.append("part", part); });
    form.append("file", looked.file);
    return form;
  };

  const chosenParts = function () {
    return $("#reportParts input:checked").map(function () { return this.value; }).get();
  };

  const fillList = function (selector, lines) {
    $(selector).toggleClass("d-none", !lines || lines.length === 0);
    $(selector + " ul").empty().append((lines || []).map(function (line) { return $("<li>").text(line); }));
  };

  const showLists = function (report) {
    fillList("#reportRemoved", report.removed);
    fillList("#reportAccess", report.access);
    fillList("#reportLeft", report.left);
    const problem = report.problem || (report.locked && !report.opened && !report.done ?
      "This file has a password. Without it, no password is restored: type it in above and look again." : "");
    $("#reportProblem").toggleClass("d-none", !problem)
      .text(problem ? problem.charAt(0).toUpperCase() + problem.slice(1) : "");
    $("#restore").prop("disabled", !!report.problem || (!report.done && chosenParts().length === 0));
  };

  const showParts = function (report) {
    const body = $("#reportParts tbody").empty();
    (report.parts || []).forEach(function (part) {
      const id = "part-" + part.id;
      const box = $('<input type="checkbox" class="form-check-input">')
        .attr({id: id, value: part.id}).prop({checked: !part.problem, disabled: !!part.problem});
      const name = $('<div class="form-check">').append(box, $('<label class="form-check-label">').attr("for", id)
        .text(part.name));
      if (part.problem) {
        name.append($('<div class="small text-warning">').text("Can't be restored now: " + part.problem + "."));
      }
      body.append($("<tr>").append($("<td>").append(name), $("<td>").text(part.file), $("<td>").text(part.here)));
    });
  };

  const showReport = function (report) {
    $("#report").removeClass("d-none");
    $("#reportTitle").text(report.done ? "Restored: " + report.fieldName : "Backup of " + report.fieldName);
    $("#reportFrom").text("Made " + moment(report.madeAt).format("MMM D, YYYY, HH:mm") +
      (report.madeWith ? " with Galaxia " + report.madeWith : "") + ".");
    $("#reportParts, #reportButtons").toggleClass("d-none", report.done);
    $("#reportNext").toggleClass("d-none", !report.done);
    if (report.done) {
      $("#backupForm, #checkForm, .undo").find("button").addBack("button").prop("disabled", true);
      $("#reportNext a").attr("href", report.signIn ? "/login?redirect=/setup/backup" : "/setup/backup")
        .text(report.signIn ? "Sign in" : "Continue");
    }
    showLists(report);
    const card = document.getElementById("report");
    card.scrollIntoView({block: "start"});
    card.focus({preventScroll: true});
  };

  $("#checkForm").on("submit", async function (event) {
    event.preventDefault();
    looked = {file: document.getElementById("restoreFile").files[0], password: $("#restorePassword").val()};
    $("#report").addClass("d-none");
    const response = await send("/setup/backup/check", restoreForm([]));
    if (response) {
      const report = await response.json();
      showParts(report);
      showReport(report);
      if (report.parts.some(function (part) { return part.problem; })) {
        look();
      }
    }
  });

  // A part left out changes what goes away and what is left to do.
  const look = async function () {
    const parts = chosenParts();
    if (parts.length === 0) {
      showLists({});
      return;
    }
    const response = await send("/setup/backup/check", restoreForm(parts));
    if (response) {
      showLists(await response.json());
    }
  };
  $("#reportParts").on("change", "input", look);

  $("#cancel").on("click", function () {
    looked = null;
    $("#report").addClass("d-none");
  });

  $("#restore").on("click", async function () {
    const response = await send("/setup/backup/restore", restoreForm(chosenParts()));
    if (response) {
      showReport(await response.json());
    }
  });

  // --- Going back ---

  let undoFile = "";
  $(".undo").on("click", function () {
    undoFile = $(this).data("file");
    bootstrap.Modal.getOrCreateInstance("#undoDialog").show();
  });
  $("#undoConfirm").on("click", async function () {
    bootstrap.Modal.getOrCreateInstance("#undoDialog").hide();
    const response = await send("/setup/backup/undo", new URLSearchParams({file: undoFile}));
    if (response) {
      showReport(await response.json());
    }
  });
});

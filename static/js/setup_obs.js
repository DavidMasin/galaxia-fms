// Client-side logic for the OBS page. Everything OBS reports (scene names, file paths, messages) is put on the page
// as text, never as HTML.

const ObsPage = (function () {
  const REFRESH_MS = 2000;

  // The pages to add to OBS as browser sources. Each has a fixed display id, so that OBS reloading a source does
  // not add another display to Display Configuration.
  const SOURCES = [
    {
      name: "Match overlay",
      help: "Score bar, timer and countdown during a match; intro, final score and alliance selection when " +
        "Match Play's audience display buttons show them.",
      path: "/displays/audience",
      params: {displayId: "obs-audience", nickname: "OBS overlay", background: "transparent", sound: "true",
        countdown: "overlay"},
    },
    {
      name: "Rankings",
      help: "For a scene between matches.",
      path: "/displays/rankings",
      params: {displayId: "obs-rankings", nickname: "OBS rankings"},
    },
    {
      name: "Upcoming matches",
      help: "The queue, for a scene between matches.",
      path: "/displays/queueing",
      params: {displayId: "obs-queueing", nickname: "OBS queueing"},
    },
    {
      name: "Playoff bracket",
      help: "For a scene during the playoffs.",
      path: "/displays/bracket",
      params: {displayId: "obs-bracket", nickname: "OBS bracket"},
    },
  ];

  let settingsLoaded = false;

  const request = function (method, path, body) {
    const deferred = $.Deferred();
    $.ajax({
      method: method,
      url: "/setup/obs" + path,
      data: body === undefined ? undefined : JSON.stringify(body),
      contentType: body === undefined ? undefined : "application/json",
      dataType: "json",
    }).done(function (answer) {
      deferred.resolve(answer);
    }).fail(function (xhr) {
      let message = "The FMS did not answer.";
      if (xhr.responseJSON && xhr.responseJSON.error) {
        message = xhr.responseJSON.error;
      } else if (xhr.status) {
        message = "The FMS answered " + xhr.status + ".";
      }
      deferred.reject(message);
    });
    return deferred.promise();
  };

  const showMessage = function (text, kind) {
    const alert = $("<div class='alert alert-dismissible fade show' role='alert'></div>")
      .addClass("alert-" + kind).text(text);
    alert.append("<button type='button' class='btn-close' data-bs-dismiss='alert' aria-label='Close'></button>");
    $("#obsMessages").empty().append(alert);
  };

  const fillSettings = function (settings) {
    $("#obsEnabled").prop("checked", settings.enabled);
    $("#obsAddress").val(settings.address);
    $("#obsPassword").val("");
    $("#obsPasswordHelp").text(settings.passwordSet ?
      "A password is saved. Leave this empty to keep it, or type a new one." :
      "None is saved. Copy it from OBS, or turn off Enable Authentication there.");
    $("#obsRecordMatches").prop("checked", settings.recordMatches);
    $("#obsRecordAfterSec").val(settings.recordAfterSec);
    $("#obsPreMatchScene").val(settings.preMatchScene);
    $("#obsMatchScene").val(settings.matchScene);
    $("#obsResultsScene").val(settings.resultsScene);
  };

  const readSettings = function () {
    const settings = {
      enabled: $("#obsEnabled").prop("checked"),
      address: $("#obsAddress").val(),
      recordMatches: $("#obsRecordMatches").prop("checked"),
      recordAfterSec: parseInt($("#obsRecordAfterSec").val(), 10) || 0,
      preMatchScene: $("#obsPreMatchScene").val(),
      matchScene: $("#obsMatchScene").val(),
      resultsScene: $("#obsResultsScene").val(),
    };
    if ($("#obsPassword").val() !== "") {
      settings.password = $("#obsPassword").val();
    }
    return settings;
  };

  const formatTime = function (time) {
    return new Date(time).toLocaleTimeString();
  };

  const showStatus = function (status) {
    const badge = $("#obsConnection").removeClass("text-bg-secondary text-bg-success text-bg-danger");
    if (!status.enabled) {
      badge.addClass("text-bg-secondary").text("Off");
    } else if (status.connected) {
      badge.addClass("text-bg-success").text("Connected");
    } else {
      badge.addClass("text-bg-danger").text("Not connected");
    }
    $("#obsConnection").attr("title", status.problem || "");

    $("#obsVersion").text(status.connected ? "OBS " + status.obsVersion :
      (status.problem || (status.enabled ? "Connecting…" : "Not in use")));
    $("#obsScene").text(status.scene || "–");
    $("#obsStream").empty().append(status.streaming ?
      $("<span class='badge text-bg-danger'></span>").text("LIVE") : $("<span></span>").text("Not streaming"));

    let recording = "Not recording";
    if (status.recording && status.recordingMatch) {
      recording = "Recording " + (status.recordingMatch === "T" ? "the test match" : status.recordingMatch);
      if (status.stopsAt) {
        const seconds = Math.max(0, Math.round((new Date(status.stopsAt) - new Date()) / 1000));
        recording += ", stops in " + seconds + " s";
      }
    } else if (status.recording) {
      recording = "Recording (started by hand)";
    }
    $("#obsRecording").text(recording);
    $("#obsLastFile").text(status.lastFile || "–");

    const sceneList = $("#obsSceneList").empty();
    $.each(status.scenes, function (i, scene) {
      sceneList.append($("<option></option>").attr("value", scene));
    });

    const log = $("#obsLog").empty();
    if (status.log.length === 0) {
      log.append($("<li class='text-secondary'></li>").text("Nothing yet."));
    }
    $.each(status.log.slice().reverse(), function (i, entry) {
      const item = $("<li></li>").toggleClass("text-danger", entry.problem);
      item.append($("<span class='text-secondary me-2'></span>").text(formatTime(entry.time)));
      item.append($("<span></span>").text(entry.text));
      log.append(item);
    });
  };

  const refresh = function () {
    request("GET", "/state").done(function (state) {
      if (!settingsLoaded) {
        fillSettings(state.settings);
        settingsLoaded = true;
      }
      showStatus(state.status);
    });
  };

  const sourceUrl = function (source) {
    const base = $("#obsFmsAddress").val().trim().replace(/\/+$/, "");
    return base + source.path + "?" + $.param(source.params);
  };

  const drawSources = function () {
    const list = $("#obsSources").empty();
    $.each(SOURCES, function (i, source) {
      const url = sourceUrl(source);
      const row = $("<div class='mb-2'></div>");
      row.append($("<div class='fw-semibold small'></div>").text(source.name));
      const group = $("<div class='input-group input-group-sm'></div>");
      group.append($("<input type='text' class='form-control font-monospace' readonly>").val(url));
      const copy = $("<button type='button' class='btn btn-outline-secondary'>Copy</button>");
      copy.on("click", function () {
        navigator.clipboard.writeText(url).then(function () {
          copy.text("Copied");
          setTimeout(function () { copy.text("Copy"); }, 1500);
        });
      });
      group.append(copy);
      group.append($("<a class='btn btn-outline-secondary' target='_blank'>Open</a>").attr("href", url));
      row.append(group);
      row.append($("<div class='form-text mt-0'></div>").text(source.help));
      list.append(row);
    });
  };

  const start = function () {
    $("#obsFmsAddress").val(window.location.origin).on("input", drawSources);
    drawSources();

    $("#obsSettings").on("submit", function (event) {
      event.preventDefault();
      request("POST", "/settings", readSettings()).done(function (state) {
        fillSettings(state.settings);
        showStatus(state.status);
        showMessage("Saved.", "success");
      }).fail(function (message) {
        showMessage(message, "danger");
      });
    });

    const runCommand = function (button, command) {
      button.prop("disabled", true);
      request("POST", "/command", {command: command}).done(function (state) {
        showStatus(state.status);
        $("#obsMessages").empty();
      }).fail(function (message) {
        showMessage(message, "danger");
      }).always(function () {
        button.prop("disabled", false);
      });
    };
    $("#obsConnect").on("click", function () {
      runCommand($(this), "connect");
    });
    $("[data-command]").on("click", function () {
      const button = $(this);
      const command = button.data("command");
      if (command === "stopStream" && !confirm("End the live stream?")) {
        return;
      }
      runCommand(button, command);
    });

    refresh();
    setInterval(refresh, REFRESH_MS);
  };

  return {start: start, sourceUrl: sourceUrl, SOURCES: SOURCES};
})();

$(function () {
  if ($("#obsPage").length) {
    ObsPage.start();
  }
});

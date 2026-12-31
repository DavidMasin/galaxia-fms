// Client-side logic for the cameras: the Cameras page, and the small sign and links on other pages (an element with
// data-cameras-badge, and links with data-cameras-match). What cameras and their computers report is put on the page
// as text, never as HTML.

const Cameras = (function () {
  const REFRESH_MS = 2000;
  const RECEIVER_PORT = 8791;
  const KINDS = {hand: "By hand", clip: "Clip", enable: "Enabled"};

  let view = null;

  const plural = function (count, noun) {
    return count + " " + noun + (count === 1 ? "" : "s");
  };

  const length = function (seconds) {
    const whole = Math.round(seconds);
    return Math.floor(whole / 60) + ":" + String(whole % 60).padStart(2, "0");
  };

  const gigabytes = function (bytes) {
    if (bytes < 1 << 30) {
      return Math.round(bytes / (1 << 20)) + " MB";
    }
    return (bytes / (1 << 30)).toFixed(bytes < 10 * (1 << 30) ? 1 : 0) + " GB";
  };

  // The pictures can be seen only on the computer that has them, so a link there works only on that computer.
  const receiverLink = function (hash) {
    return "http://localhost:" + RECEIVER_PORT + "/" + (hash || "");
  };

  const cameraCard = function (camera, receiver) {
    const off = !camera.live && camera.state === "off";
    const card = $("<div class='col-sm-6 col-lg-4 col-xl-3'><div class='card h-100'><div class='card-body py-2'></div>" +
      "</div></div>");
    const body = card.find(".card-body");
    const head = $("<div class='d-flex align-items-center gap-2'></div>").appendTo(body);
    $("<strong class='me-auto text-break'></strong>").text(camera.label || camera.name).appendTo(head);
    $("<span class='badge'></span>").addClass(camera.live ? "text-bg-success" : off ? "text-bg-secondary" :
      "text-bg-danger").text(camera.live ? "Live" : off ? "Turned off" : "No picture").appendTo(head);
    const details = [];
    if (camera.label && camera.label !== camera.name) {
      details.push(camera.name);
    }
    if (camera.from) {
      details.push("on " + (camera.computer ? camera.computer + " (" + camera.from + ")" : camera.from));
    }
    if (camera.live && camera.width) {
      details.push(camera.width + " × " + camera.height + (camera.video ? "" : ", pictures only"));
    }
    if (!camera.live && receiver.live && !camera.last_seen.startsWith("0001")) {
      details.push("last picture at " + new Date(camera.last_seen).toLocaleTimeString());
    }
    $("<div class='small text-secondary text-break'></div>").text(details.join(" · ")).appendTo(body);
    if (camera.live && camera.warning) {
      $("<div class='small text-warning-emphasis text-break'></div>").text(camera.warning).appendTo(body);
    }
    if (camera.live && camera.check) {
      $("<div class='small text-warning-emphasis text-break'></div>").text("Check what it sees: " + camera.check)
        .appendTo(body);
    }
    if (camera.problem) {
      $("<div class='small text-danger-emphasis text-break'></div>").text(camera.problem).appendTo(body);
    }
    return card;
  };

  // How it goes with DogLog, for the whole field. It is no problem of the cameras: no match waits for it. An older
  // camera program does not tell of it, and then nothing is said.
  const doglogLine = function (receiver) {
    const doglog = receiver.doglog;
    if (!doglog || !receiver.live) {
      return null;
    }
    const words = [doglog.connected ? "Connected" + (doglog.storage ? " to " + doglog.storage : "") : "Not connected"];
    if (doglog.waiting > 0) {
      words.push(plural(doglog.waiting, "recording") + " waiting");
    }
    const line = $("<p class='d-flex flex-wrap gap-2 mb-2'></p>")
      .append($("<strong></strong>").text("DogLog"), $("<span class='text-secondary'></span>").text(words.join(" · ")));
    if (doglog.problem) {
      $("<span class='text-warning-emphasis text-break'></span>").text(doglog.problem).appendTo(line);
    }
    if (receiver.here) {
      $("<a target='_blank' rel='noopener'></a>").text(doglog.connected ? "Look after it" : "Set it up")
        .attr("href", receiverLink("doglog")).appendTo(line);
    }
    return line;
  };

  const drawReceivers = function () {
    const all = $("<div></div>");
    for (const receiver of view.receivers) {
      const section = $("<section class='mb-3'></section>").appendTo(all);
      const head = $("<div class='d-flex align-items-center flex-wrap gap-2 mb-2'></div>").appendTo(section);
      const words = ["Collected by " + (receiver.computer || receiver.address) + " (" + receiver.address + ")"];
      if (!receiver.live) {
        words.push("silent since " + new Date(receiver.lastSeen).toLocaleTimeString());
      } else {
        words.push(receiver.recorder ? "records every match" : "does not record matches");
        words.push(gigabytes(receiver.usedBytes) + " of recordings, " + gigabytes(receiver.freeBytes) + " free");
        // The marks in the recordings take it into account, so it is only good to know.
        if (Math.abs(receiver.clockAhead) >= 1) {
          words.push("its clock is " + Math.abs(receiver.clockAhead).toFixed(0) + " s " +
            (receiver.clockAhead > 0 ? "behind" : "ahead of") + " this FMS's");
        }
      }
      $("<span class='text-secondary me-auto'></span>").text(words.join(" · ")).appendTo(head);
      if (receiver.here && receiver.live) {
        $("<a class='btn btn-primary btn-sm' target='_blank' rel='noopener'>Watch live</a>")
          .attr("href", receiverLink()).appendTo(head);
        $("<a class='btn btn-secondary btn-sm' target='_blank' rel='noopener'>3D field</a>")
          .attr("href", receiverLink("field3d")).appendTo(head);
      }
      section.append(doglogLine(receiver));
      const cards = $("<div class='row g-2'></div>").appendTo(section);
      for (const camera of receiver.cameras) {
        cards.append(cameraCard(camera, receiver));
      }
      if (receiver.cameras.length === 0) {
        cards.append($("<div class='text-secondary'></div>").text("It has no cameras yet."));
      }
    }
    $("#camerasReceivers").empty().append(all.children());
  };

  const drawRecordings = function () {
    const wanted = String($("#camerasFilter").val()).trim().toLowerCase();
    const asked = new URLSearchParams(window.location.search);
    const matchId = parseInt(asked.get("match"), 10);
    const recordingId = asked.get("recording");
    const recordings = view.receivers.flatMap((receiver) =>
      receiver.recordings.map((recording) => ({recording: recording, receiver: receiver})));
    recordings.sort((a, b) => new Date(b.recording.started) - new Date(a.recording.started));
    const shown = recordings.filter((entry) =>
      (!matchId || entry.recording.matchId === matchId) && (!recordingId || entry.recording.id === recordingId) &&
      entry.recording.match.toLowerCase().includes(wanted));

    const withDoglog = view.receivers.some((receiver) => receiver.doglog);
    $("#camerasDoglogHead").toggleClass("d-none", !withDoglog);
    const rows = shown.map(function (entry) {
      const recording = entry.recording;
      const row = $("<tr></tr>");
      const name = $("<td></td>").append($("<strong></strong>").text(recording.match)).appendTo(row);
      if (KINDS[recording.kind]) {
        name.append(" ", $("<span class='badge text-bg-secondary'></span>").text(KINDS[recording.kind]));
      }
      if (recording.run) {
        name.append(" ", $("<span class='text-secondary'></span>").text("run " + recording.run));
      }
      if (recording.kept) {
        name.append(" ", $("<i class='bi bi-star-fill' role='img' aria-label='Kept' title='Never deleted by itself'></i>"));
      }
      if (recording.goingOn) {
        name.append(" ", $("<span class='badge text-bg-danger'></span>").text("Now"));
      }
      $("<td></td>").text(new Date(recording.started).toLocaleString()).appendTo(row);
      $("<td></td>").text(length(recording.seconds)).appendTo(row);
      $("<td></td>").text(recording.cameras.join(", ") || "none").appendTo(row);
      $("<td></td>").text(recording.fouls || "").appendTo(row);
      if (withDoglog) {
        $("<td></td>").append(FilmLinks.doglogNode(recording, recording.match)).appendTo(row);
      }
      const action = $("<td class='text-end'></td>").appendTo(row);
      if (entry.receiver.here && entry.receiver.live && !recording.goingOn) {
        $("<a class='btn btn-outline-primary btn-sm' target='_blank' rel='noopener'>Open</a>")
          .attr("href", receiverLink("#recording=" + encodeURIComponent(recording.id))).appendTo(action);
        if (recording.robotLog || recording.robotData) {
          $("<a class='btn btn-primary btn-sm ms-1' target='_blank' rel='noopener'>With robot data</a>")
            .attr("title", "The film and the robot's data on one time line")
            .attr("href", receiverLink("recordings/review?id=" + encodeURIComponent(recording.id))).appendTo(action);
        }
      }
      return row;
    });
    $("#camerasRecordingRows").empty().append(rows);
    $("#camerasRecordings").toggleClass("d-none", view.receivers.length === 0);
    $("#camerasNoRecordings").toggleClass("d-none", shown.length > 0)
      .text(recordings.length ? "No recording fits." : "Nothing has been recorded yet.");

    const elsewhere = view.receivers.filter((receiver) => !receiver.here && receiver.recordings.length > 0)
      .map((receiver) => receiver.computer || receiver.address);
    let where = "The videos are on the computer that recorded them, and only there.";
    if (elsewhere.length > 0) {
      where += " To watch them, open this page on " + elsewhere.join(" or ") + ".";
    }
    $("#camerasWhere").text(where);
  };

  const drawPage = function () {
    $("#camerasNone").toggleClass("d-none", view.receivers.length > 0);
    $("#camerasCount").text(view.live + " of " + plural(view.total, "camera") + " live")
      .attr("class", "badge " + (view.total === 0 ? "text-bg-secondary" : view.live === view.total ? "text-bg-success" :
        "text-bg-danger"));
    $("#camerasRecording").toggleClass("d-none", !view.recording);
    $("#camerasMessages").empty().append(view.problems.map((problem) =>
      $("<div class='alert alert-warning py-2 mb-2'></div>").text(problem)));
    drawReceivers();
    drawRecordings();
  };

  // The sign on Match Play: hidden on a field without cameras.
  const drawBadge = function (badge) {
    const some = view.receivers.length > 0;
    const good = view.problems.length === 0;
    badge.closest("[data-cameras-section]").toggleClass("d-none", !some);
    badge.text(view.live + "/" + view.total + (view.recording ? " · recording" : ""))
      .removeClass("text-bg-success text-bg-danger text-bg-secondary")
      .addClass(!good ? "text-bg-danger" : view.total === 0 ? "text-bg-secondary" : "text-bg-success")
      .attr("title", good ? "All cameras send pictures" : view.problems.join("\n"));
  };

  // Under the Start Match button, where the scorekeeper looks before a match. It only tells: a match needs no camera.
  const drawWarning = function (warning) {
    const text = view.problems.join(" ");
    warning.toggleClass("d-none", text === "");
    if (warning.text() !== text) {
      warning.text(text);
    }
  };

  const drawLinks = function (links) {
    const recorded = new Set(view.receivers.flatMap((receiver) =>
      receiver.recordings.map((recording) => recording.matchId)));
    links.each(function () {
      $(this).toggleClass("d-none", !recorded.has(parseInt(this.dataset.camerasMatch, 10)));
    });
  };

  const draw = function () {
    if ($("#camerasPage").length) {
      drawPage();
    }
    const badge = $("[data-cameras-badge]");
    if (badge.length) {
      drawBadge(badge);
    }
    const warning = $("[data-cameras-warning]");
    if (warning.length) {
      drawWarning(warning);
    }
    const links = $("[data-cameras-match]");
    if (links.length) {
      drawLinks(links);
    }
  };

  const refresh = function () {
    $.getJSON("/api/v1/cameras").done(function (answer) {
      view = answer;
      draw();
    }).fail(function () {
      $("#camerasMessages").empty().append($("<div class='alert alert-danger py-2'></div>")
        .text("The FMS does not answer."));
    }).always(function () {
      setTimeout(refresh, REFRESH_MS);
    });
  };

  $(function () {
    $("#camerasFilter").on("input", function () {
      if (view) {
        drawRecordings();
      }
    });
    refresh();
  });

  return {view: () => view};
})();

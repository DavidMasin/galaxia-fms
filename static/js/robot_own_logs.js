// The logs that the robot's program writes on the robot itself: their part of the robot page's settings, and of the page
// of a recording. Whatever comes from the robot goes in as text.

$(function () {
  const {ask, make} = RobotShared;
  const size = (bytes) => bytes < 1e6 ? Math.ceil(bytes / 1e3) + " kB" : (bytes / 1e6).toFixed(bytes < 1e7 ? 1 : 0) + " MB";
  const sentence = (text) => text ? text.charAt(0).toUpperCase() + text.slice(1).replace(/([^.!?])$/, "$1.") : "";

  // What the settings say below the button: what goes on, and what was found on the robot the last time.
  const drawStatus = function (status) {
    const lines = [];
    if (!status.on) {
      lines.push("Off. Nothing is fetched from the robot.");
    } else {
      if (status.copying) {
        lines.push("Fetching" + (status.of ? ": " + size(status.done) + " of " + size(status.of) : "") + ".");
      } else if (status.holds) {
        lines.push("Not now: " + status.holds + ".");
      }
      if (status.waiting) {
        lines.push(status.waiting === 1 ? "One recording waits for its log." : status.waiting + " recordings wait for theirs.");
      }
      if (status.checkedAt) {
        const newest = status.files[0];
        lines.push("Signed in as " + status.signedInAs + " at " + new Date(status.checkedAt).toLocaleTimeString() + ". " +
          (newest ? "The newest log is " + newest.folder + "/" + newest.name + ", " + size(newest.bytes) + "." :
            "There is no log on the robot yet. Its program writes one when it uses DogLog or WPILib's DataLogManager."));
      }
    }
    $("#ownLogsStatus").empty().append(lines.map((line) => make("p", "mb-1", line)));
    $("#ownLogsFailed").text(status.on ? sentence(status.problem) : "");
  };
  const readSettings = async function () {
    try {
      const status = await ask("GET", "/own-logs");
      $("#ownLogsOn").prop("checked", status.on);
      $("#ownLogsUser").val(status.user);
      $("#ownLogsPassword").val("").attr("placeholder", status.hasPassword ? "Saved" : "");
      drawStatus(status);
    } catch (error) {
      $("#ownLogsFailed").text(error.message);
    }
  };
  $("#robotSettings").on("show.bs.modal", async function () {
    $("#ownLogs").addClass("d-none");
    try {
      if ((await ask("GET", "")).manage) {
        $("#ownLogs").removeClass("d-none");
        await readSettings();
      }
    } catch (error) {
      // The settings above say that Galaxia does not answer.
    }
  });
  $("#ownLogsSave").on("click", async function () {
    const button = $(this).prop("disabled", true);
    $("#ownLogsFailed").text("");
    try {
      const change = {on: $("#ownLogsOn").prop("checked"), user: $("#ownLogsUser").val().trim()};
      if ($("#ownLogsPassword").val()) {
        change.password = $("#ownLogsPassword").val();
      }
      let status = await ask("PATCH", "/own-logs", change);
      $("#ownLogsPassword").val("").attr("placeholder", status.hasPassword ? "Saved" : "");
      drawStatus(status);
      if (status.on) {
        $("#ownLogsStatus").prepend(make("p", "mb-1", "Saved. Looking at the robot…"));
        status = await ask("POST", "/own-logs/check");
        drawStatus(status);
      }
    } catch (error) {
      $("#ownLogsFailed").text(error.message);
    }
    button.prop("disabled", false);
  });

  // The page of a recording.
  if (!$("#recordingOwn").length) {
    return;
  }
  const path = "/recordings/" + encodeURIComponent(decodeURIComponent(location.pathname.split("/").pop()));
  const drawOwn = function (recording, on) {
    const own = recording.ownLog;
    const box = $("#recordingOwn").empty().toggleClass("d-none", !own && !on);
    if (!own && !on) {
      return;
    }
    if (own && own.state === "ready") {
      box.append(make("a", "btn btn-secondary", "Download the robot's own log").attr("href", "/api/v1/robot" + path +
        "/own.wpilog"), make("p", "text-secondary small mt-1 mb-0", "Everything its program logged in this recording, " +
        size(own.bytes) + "." + (own.sure ? "" : " It was found by the clocks alone, so check that it is the right one.")));
      return;
    }
    if (own && own.state !== "none") {
      box.append(make("p", "text-secondary small mb-0", own.state === "copying" ? "The robot's own log is being fetched." :
        "The robot's own log comes when the robot is connected and has been disabled for a few seconds."));
      setTimeout(readOwn, 3000);
      return;
    }
    box.append(make("button", "btn btn-secondary", "Fetch the robot's own log").attr("type", "button")
      .on("click", async function () {
        try {
          drawOwn(await ask("POST", path + "/own-log"), true);
        } catch (error) {
          box.append(make("p", "robot-refused small mb-0", error.message));
        }
      }), make("p", "text-secondary small mt-1 mb-0", own ? own.problem : ""));
  };
  const readOwn = async function () {
    if (document.hidden) {
      setTimeout(readOwn, 3000);
      return;
    }
    try {
      const [recording, status] = await Promise.all([ask("GET", path), ask("GET", "/own-logs")]);
      drawOwn(recording, status.on && !recording.goingOn);
      if (recording.goingOn) {
        setTimeout(readOwn, 5000);
      }
    } catch (error) {
      setTimeout(readOwn, 10000); // The rest of the page says what is wrong.
    }
  };
  readOwn();
});

// Copyright 2014 Team 254. All Rights Reserved.
// Author: pat@patfairbank.com (Patrick Fairbank)
//
// Client-side logic for the match play page.

// pageText reads the text of a part of the page fetched from the server, refusing an error or a login page (after a
// session ends) so that what is on screen is kept instead.
const pageText = function (response) {
  if (!response.ok || response.redirected) {
    return Promise.reject(new Error(response.redirected ? "a login is needed" : response.status + " " + response.statusText));
  }
  return response.text();
};

var websocket;
let isReplay;
const lowBatteryThreshold = 8;

// The value of model.MatchType for a test match.
const testMatchType = 0;

// The latest of each message whose presentation depends on the active game. They are kept so that the page can be
// drawn again when the game arrives or changes, whatever order the messages came in.
let lastMatchTime = null;
let lastRealtimeScore = null;
let lastScoringStatus = null;
let lastMatchType = null;
let lastArenaStatus = null;
let lastTeams = {}; // The team number that the field has in each station, 0 for none.

// The match that is loaded once the question about the result on the field is answered.
let matchToLoad = 0;

// Loads the specified match, and asks first if the one on the field is over and its result is not committed.
const loadMatch = function (matchId) {
  if (lastArenaStatus !== null && matchStates[lastArenaStatus.MatchState] === "POST_MATCH") {
    matchToLoad = matchId;
    $("#confirmLoadName").text($("#matchName").text());
    $("#confirmLoadMatch").modal("show");
    return;
  }
  websocket.send("loadMatch", {matchId: matchId});
}

// Loads the match that was asked about, in place of the result that is not committed.
const discardAndLoadMatch = function () {
  websocket.send("loadMatch", {matchId: matchToLoad, discardResult: true});
};

// Sends a websocket message to load the results for the specified match into the display buffer.
const showResult = function (matchId) {
  websocket.send("showResult", {matchId: matchId});
}

// Sends a websocket message to load all teams into their respective alliance stations.
const substituteTeams = function (addTeams) {
  const teams = {
    AddTeams: addTeams === true,
    Red1: getTeamNumber("R1"),
    Red2: getTeamNumber("R2"),
    Red3: getTeamNumber("R3"),
    Blue1: getTeamNumber("B1"),
    Blue2: getTeamNumber("B2"),
    Blue3: getTeamNumber("B3"),
  };

  websocket.send("substituteTeams", teams);
};

// Sends a websocket message to toggle the bypass status for an alliance station.
const toggleBypass = function (station) {
  websocket.send("toggleBypass", station);
};

// Sends a websocket message to bypass the stations that have no team.
const bypassEmptyStations = function () {
  websocket.send("bypassEmptyStations");
};

// Sends a websocket message to put the teams of the last test or practice match on the field again.
const loadSameTeams = function () {
  websocket.send("loadSameTeams");
};

// Shows a message at the bottom of the page, where it covers none of the match's controls, until it is closed or
// another takes its place. A browser's own alert would hold up the whole page, and with it Abort. action, if there is
// one, is {text, run}.
const showNotice = function (text, action) {
  const notice = $("#matchNotice").empty().removeClass("d-none");
  $("<span></span>").text(text).appendTo(notice);
  if (action) {
    $("<button type='button' class='btn btn-sm btn-light'></button>").text(action.text).on("click", function () {
      hideNotice();
      action.run();
    }).appendTo(notice);
  }
  $("<button type='button' class='btn-close' aria-label='Close'></button>").on("click", hideNotice).appendTo(notice);
};

const hideNotice = function () {
  $("#matchNotice").addClass("d-none").empty();
};

// Handles a websocket message that says that teams typed into the stations are not in the team list.
const handleTeamsNotListed = function (data) {
  $("#substituteTeams").prop("disabled", false);
  if (!data.canAdd) {
    showNotice(data.message + " It cannot be changed any more, as there is a qualification schedule.");
    return;
  }
  showNotice(data.message, {
    text: data.teams.length === 1 ? "Add it and set teams" : "Add them and set teams",
    run: () => substituteTeams(true),
  });
};

// Sends a websocket message to start the match.
const startMatch = function () {
  websocket.send("startMatch",
    {muteMatchSounds: $("#muteMatchSounds").prop("checked")});
};

// Sends a websocket message to abort the match.
const abortMatch = function () {
  abortPress.press();
};

// An Abort that has not taken effect yet, and whether the next status is the first one of a new connection.
const abortPress = AbortPress.create(() => websocket.send("abortMatch"), Date.now);
let isNewConnection = true;

// Whether something runs that Abort ends.
const isAbortable = function () {
  return lastArenaStatus !== null &&
    ["COUNTDOWN", "IN_MATCH", "TIMEOUT_ACTIVE"].includes(matchStates[lastArenaStatus.MatchState]);
};

// Returns after how many silent seconds the connection is given up. While a match runs the clock comes every second,
// and an Abort is answered at once.
const quietLimitSec = function () {
  if (abortPress.isWaiting()) {
    return 1;
  }
  return lastArenaStatus !== null && matchStates[lastArenaStatus.MatchState] === "IN_MATCH" ? 4 : Infinity;
};

// Sends a websocket message to signal to the volunteers that they may enter the field.
const signalVolunteers = function () {
  websocket.send("signalVolunteers");
};

// Sends a websocket message to signal to the teams that they may enter the field.
const signalReset = function () {
  websocket.send("signalReset");
};

// Sends a websocket message to commit and post the match score, and load the next match.
const commitAndPost = function () {
  websocket.send(commitCommand);
};

// Sends a websocket message to discard the match score and load the next match.
const discardResults = function () {
  websocket.send("discardResults");
};

// Sends a websocket message to clear the faults of the field devices that are back and safe.
const clearDeviceFaults = function () {
  websocket.send("clearDeviceFaults");
};

// Handles a websocket message listing the latched device faults, which hold their stops until cleared.
const handleDeviceFaults = function (faults) {
  $("#deviceFaults").toggleClass("d-none", faults.length === 0);
  $("#deviceFaultList").empty().append(faults.map(function (fault) {
    return $("<li></li>").text(`${fault.deviceName} (${fault.device}), binding ${fault.binding}: ${fault.reason}`);
  }));
};

// Switches the audience display to the match intro screen.
const showOverlay = function () {
  $("input[name=audienceDisplay][value=intro]").prop("checked", true);
  setAudienceDisplay();
  $("#showOverlay").prop("disabled", true);
}

// Sends a websocket message to change what the audience display is showing.
const setAudienceDisplay = function () {
  websocket.send("setAudienceDisplay", $("input[name=audienceDisplay]:checked").val());
};

// Sends a websocket message to change what the alliance station display is showing.
const setAllianceStationDisplay = function () {
  websocket.send("setAllianceStationDisplay", $("input[name=allianceStationDisplay]:checked").val());
};

// Sends a websocket message to start the timeout.
const startTimeout = function () {
  const duration = $("#timeoutDuration").val().split(":");
  let durationSec = parseFloat(duration[0]);
  if (duration.length > 1) {
    durationSec = durationSec * 60 + parseFloat(duration[1]);
  }
  websocket.send("startTimeout", {
    Description: $("#timeoutDescription").val(),
    NextMatchName: $("#timeoutNextMatchText").val(),
    DurationSec: durationSec,
  });
};

// Sends a websocket message to update timeout display text.
const setTimeoutDisplay = function () {
  websocket.send("setTimeoutDisplay", {
    Description: $("#timeoutDescription").val(),
    NextMatchName: $("#timeoutNextMatchText").val(),
  });
};

// What the match is committed with once the question about it is answered.
let commitCommand = "commitAndPost";

// Commits the match, and asks first if it overwrites a result or somebody is still busy with the score. With
// playAgain, a test or practice match is followed by another with the same teams.
const confirmCommit = function (playAgain) {
  commitCommand = playAgain ? "commitAndPlayAgain" : "commitAndPost";
  const waiting = CommitCheck.waitingForWithReferee(lastScoringStatus, lastMatchType);
  if (isReplay || waiting.length > 0 || lastScoringStatus === null) {
    // Show the appropriate message(s) in the confirmation dialog.
    $("#confirmCommitReplay").toggle(isReplay);
    $("#confirmCommitNotReady").toggle(waiting.length > 0);
    $("#confirmCommitWaiting").empty().append(waiting.map(text => $("<li></li>").text(text)));
    $("#confirmCommitResults").modal("show");
  } else {
    commitAndPost();
  }
};

// Sends a websocket message to specify a custom name for the current test match.
const setTestMatchName = function () {
  websocket.send("setTestMatchName", $("#testMatchName").val());
};

// Returns the integer team number entered into the team number input box for the given station, or 0 if it is empty.
const getTeamNumber = function (station) {
  const teamId = $(`#status${station} .team-number`).val().trim();
  return teamId ? parseInt(teamId) : 0;
}

const updateStartMatchTooltip = function (conditions) {
  const tooltipElement = document.getElementById("startMatchTooltip");
  const button = document.getElementById("startMatch");
  const tooltip = bootstrap.Tooltip.getInstance(tooltipElement);

  if (!conditions || conditions.length === 0) {
    button.style.pointerEvents = "";
    tooltipElement.removeAttribute("tabindex");
    delete tooltipElement.dataset.tooltipText;
    if (tooltip) {
      tooltip.dispose();
    }
    return;
  }

  button.style.pointerEvents = "none";
  tooltipElement.setAttribute("tabindex", "0");
  const tooltipText = `Unsatisfied conditions:\n• ${conditions.join("\n• ")}`;
  if (tooltipElement.dataset.tooltipText === tooltipText) {
    return;
  }
  tooltipElement.dataset.tooltipText = tooltipText;

  if (tooltip) {
    tooltip.setContent({".tooltip-inner": tooltipText});
  } else {
    new bootstrap.Tooltip(tooltipElement, {
      customClass: "start-match-tooltip",
      title: tooltipText,
    });
  }
}

// Says under the match controls what to do next, or why the match cannot be started yet, with the presses that help.
const renderNext = function () {
  if (lastArenaStatus === null) {
    return;
  }
  const matchState = matchStates[lastArenaStatus.MatchState];
  const conditions = lastArenaStatus.StartMatchConditions || [];
  const repeatable = lastMatchType === testMatchType || lastMatchType === matchTypePractice;
  let hint = "";
  switch (matchState) {
    case "PRE_MATCH":
      if (conditions.length === 1 && !Object.values(lastArenaStatus.AllianceStations).some(station => station.Team)) {
        hint = "No teams on the field: type their numbers below and press Enter, or load a match.";
      } else {
        hint = conditions.length === 0 ? "Ready to start." : "Not ready to start: " + conditions.join(" · ");
      }
      break;
    case "COUNTDOWN":
    case "IN_MATCH":
      hint = "The match is running.";
      break;
    case "POST_MATCH": {
      const waiting = CommitCheck.waitingForWithReferee(lastScoringStatus, lastMatchType);
      hint = waiting.length > 0 ? "The match is over. Still waiting for: " + waiting.join(" · ") :
        "The match is over. Commit the score, or discard it to play the match again.";
      break;
    }
    case "TIMEOUT_ACTIVE":
      hint = "A timeout is running. Abort ends it.";
      break;
    case "POST_TIMEOUT":
      hint = "The timeout is over. The next match can be started in a moment.";
      break;
  }
  if ($("#matchHint").text() !== hint) {
    $("#matchHint").text(hint).attr("title", hint);
  }
  $("#matchHint").attr("data-ready", matchState === "PRE_MATCH" && conditions.length === 0);

  const stations = Object.values(lastArenaStatus.AllianceStations);
  const isPreMatch = matchState === "PRE_MATCH";
  const inUse = Object.keys(lastArenaStatus.StationChecks || {}).map(id => lastArenaStatus.AllianceStations[id]);
  $("#bypassEmpty").toggleClass("d-none", !(isPreMatch && stations.some(station => station.Team) &&
    inUse.some(station => !station.Team && !station.Bypass)));
  const sameTeams = lastArenaStatus.SameTeams || [];
  $("#sameTeams").toggleClass("d-none", !(isPreMatch && lastMatchType === testMatchType && sameTeams.length > 0 &&
    !stations.some(station => station.Team))).attr("title", "Teams " + sameTeams.join(", "));
  $("#commitAgain").toggleClass("d-none", !(matchState === "POST_MATCH" && repeatable && sameTeams.length > 0));
};

// Shows a station's pre-match check: its position turns green or red before a match, and says why when hovered.
const updateStationCheck = function (station, check, isPreMatch) {
  const light = $(`#status${station} .station-check`);
  if (!isPreMatch || !check || check.Light === "off") {
    light.removeAttr("data-status-ok");
    light.attr("title", check && check.Light === "off" && isPreMatch ?
      "Pre-match check: not checked (bypassed or no team)" : "Pre-match check");
    return;
  }
  light.attr("data-status-ok", check.Light === "green");
  const lines = (check.Items || []).map(item => `${item.Ok ? "✓" : "✗"} ${item.Name}: ${item.Detail}`);
  light.attr("title", `Pre-match check: ${check.Light === "green" ? "ready" : "not ready"}\n${lines.join("\n")}`);
}

// Handles a websocket message to update the team connection status.
const handleArenaStatus = function (data) {
  lastArenaStatus = data;
  abortPress.status(isAbortable(), isNewConnection);
  isNewConnection = false;
  const isPreMatch = matchStates[data.MatchState] === "PRE_MATCH";
  $("#diskWarning").text(data.DiskWarning).toggleClass("d-none", !data.DiskWarning);
  // The field app turns driver station control on and off while this page is open.
  $("#driverStationsInControl").toggleClass("d-none", !data.DriverStationsInControl);
  $.each(data.AllianceStations, function (station) {
    updateStationCheck(station, data.StationChecks ? data.StationChecks[station] : null, isPreMatch);
  });

  // Update the team status view.
  $.each(data.AllianceStations, function (station, stationStatus) {
    const wifiStatus = stationStatus.WifiStatus;

    if (stationStatus.DsConn) {
      // Format the driver station status box.
      const dsConn = stationStatus.DsConn;
      // A team over the bandwidth limit is shown in red, with its bandwidth.
      const overLimit = stationStatus.Bandwidth.OverLimit;
      $("#status" + station + " .ds-status").attr("data-status-ok", dsConn.DsLinked && !overLimit);
      if (dsConn.DsLinked) {
        $("#status" + station + " .ds-status").text(wifiStatus.MBits.toFixed(2) + "Mb");
      } else {
        $("#status" + station + " .ds-status").text("No link");
      }

      // Format the robot status box.
      const robotOkay = dsConn.BatteryVoltage > lowBatteryThreshold && dsConn.RobotLinked;
      $("#status" + station + " .robot-status").attr("data-status-ok", robotOkay);
      if (stationStatus.DsConn.SecondsSinceLastRobotLink > 1 && stationStatus.DsConn.SecondsSinceLastRobotLink < 1000) {
        $("#status" + station + " .robot-status").text(stationStatus.DsConn.SecondsSinceLastRobotLink.toFixed() + " s");
      } else {
        // 0 V is no reading (no robot, or nothing reported a voltage), not a flat battery.
        $("#status" + station + " .robot-status").text(dsConn.BatteryVoltage > 0 ? dsConn.BatteryVoltage.toFixed(1) + "V" :
          dsConn.RobotLinked ? "-" : "No link");
      }
    } else {
      $("#status" + station + " .ds-status").attr("data-status-ok", "").text("");
      $("#status" + station + " .robot-status").attr("data-status-ok", "");
      $("#status" + station + " .robot-status").text("");
    }

    // Format the radio status box according to whether the AP is configured with the correct SSID and the connection
    // status of the robot radio. When teams are kept on the AP, one left on it in an empty station is as intended.
    const expectedTeamId = stationStatus.Team ? stationStatus.Team.Id : 0;
    let radioStatus = 0;
    if (expectedTeamId === wifiStatus.TeamId || (accessPointKeepsTeams && expectedTeamId === 0)) {
      if (wifiStatus.RadioLinked || stationStatus.DsConn?.RobotLinked) {
        radioStatus = 2;
      } else {
        radioStatus = 1;
      }
    }
    // When Galaxia does not set up the access point, that no team is on it says nothing.
    const radioKnown = accessPointManaged || wifiStatus.TeamId > 0;
    $(`#status${station} .radio-status`).attr("data-status-ternary", radioKnown ? radioStatus : 1)
      .text(wifiStatus.TeamId || (radioKnown && expectedTeamId > 0 ? "Not set" : ""));

    $("#status" + station + " .bypass-status").attr("data-bypassed", stationStatus.Bypass && !stationStatus.EStop);
    if (stationStatus.EStop) {
      $("#status" + station + " .bypass-status").attr("data-status-ok", false);
      $("#status" + station + " .bypass-status").text("E-stop");
    } else if (stationStatus.AStop) {
      $("#status" + station + " .bypass-status").attr("data-status-ok", true);
      $("#status" + station + " .bypass-status").text("A-stop");
    } else if (stationStatus.Bypass) {
      $("#status" + station + " .bypass-status").attr("data-status-ok", false);
      $("#status" + station + " .bypass-status").text("Bypassed");
    } else {
      $("#status" + station + " .bypass-status").attr("data-status-ok", true);
      $("#status" + station + " .bypass-status").text("Bypass");
    }
  });

  // Enable/disable the buttons based on the current match state.
  switch (matchStates[data.MatchState]) {
    case "PRE_MATCH":
      $("#startMatch").prop("disabled", !data.CanStartMatch);
      $("#abortMatch").prop("disabled", true);
      $("#signalVolunteers").prop("disabled", false);
      $("#signalReset").prop("disabled", false);
      $("#fieldResetRadio").prop("disabled", false);
      $("#commitResults").prop("disabled", true);
      $("#discardResults").prop("disabled", true);
      $("#editResults").prop("disabled", true);
      $("#startTimeout").prop("disabled", false);
      break;
    case "COUNTDOWN":
    case "IN_MATCH":
      $("#showOverlay").prop("disabled", true);
      $("#introRadio").prop("disabled", true);
      $("#scoreRadio").prop("disabled", true);
      $("#startMatch").prop("disabled", true);
      $("#abortMatch").prop("disabled", false);
      $("#signalVolunteers").prop("disabled", true);
      $("#signalReset").prop("disabled", true);
      $("#fieldResetRadio").prop("disabled", true);
      $("#commitResults").prop("disabled", true);
      $("#discardResults").prop("disabled", true);
      $("#editResults").prop("disabled", true);
      $("#startTimeout").prop("disabled", true);
      break;
    case "POST_MATCH":
      $("#showOverlay").prop("disabled", true);
      $("#introRadio").prop("disabled", true);
      $("#scoreRadio").prop("disabled", true);
      $("#startMatch").prop("disabled", true);
      $("#abortMatch").prop("disabled", true);
      $("#signalVolunteers").prop("disabled", false);
      $("#signalReset").prop("disabled", false);
      $("#fieldResetRadio").prop("disabled", false);
      $("#commitResults").prop("disabled", false);
      $("#discardResults").prop("disabled", false);
      $("#editResults").prop("disabled", false);
      $("#startTimeout").prop("disabled", true);
      break;
    case "TIMEOUT_ACTIVE":
      $("#showOverlay").prop("disabled", true);
      $("#introRadio").prop("disabled", true);
      $("#scoreRadio").prop("disabled", false);
      $("#startMatch").prop("disabled", true);
      $("#abortMatch").prop("disabled", false);
      $("#signalVolunteers").prop("disabled", true);
      $("#signalReset").prop("disabled", true);
      $("#fieldResetRadio").prop("disabled", false);
      $("#commitResults").prop("disabled", true);
      $("#discardResults").prop("disabled", true);
      $("#editResults").prop("disabled", true);
      $("#startTimeout").prop("disabled", true);
      break;
    case "POST_TIMEOUT":
      $("#showOverlay").prop("disabled", false);
      $("#introRadio").prop("disabled", false);
      $("#scoreRadio").prop("disabled", false);
      $("#startMatch").prop("disabled", true);
      $("#abortMatch").prop("disabled", true);
      $("#signalVolunteers").prop("disabled", true);
      $("#signalReset").prop("disabled", true);
      $("#fieldResetRadio").prop("disabled", false);
      $("#commitResults").prop("disabled", true);
      $("#discardResults").prop("disabled", true);
      $("#editResults").prop("disabled", true);
      $("#startTimeout").prop("disabled", true);
      break;
  }
  updateStartMatchTooltip(isPreMatch ? data.StartMatchConditions : []);
  renderNext();

  $("#accessPointStatus").attr("data-status", data.AccessPointStatus);
  $("#switchStatus").attr("data-status", data.SwitchStatus);
  $("#redSCCStatus").attr("data-status", data.RedSCCStatus);
  $("#blueSCCStatus").attr("data-status", data.BlueSCCStatus);

  if (data.PlcIsHealthy) {
    $("#plcStatus").text("Connected");
    $("#plcStatus").attr("data-ready", true);
  } else {
    $("#plcStatus").text("Not Connected");
    $("#plcStatus").attr("data-ready", false);
  }
  $("#fieldEStop").attr("data-ready", !data.FieldEStop);
  $.each(data.PlcArmorBlockStatuses, function (name, status) {
    $("#plc" + name + "Status").attr("data-ready", status);
  });
  $("#ftaReady").attr("data-ready", data.IsFtaReady);

  // The start button, when it is required: green once pressed for the loaded match.
  $("#startGate").toggleClass("d-none", !data.StartGateEnabled);
  $("#startGateStatus").attr("data-ready", data.StartGatePressed);
  $("#startGateStatus").text(data.StartGatePressed ? "Pressed" : "Not pressed");
};

// Returns what was typed into the stations and not set yet, as "254 in R1", where the match being loaded has another
// team. The practice queue or another computer can load a match while somebody types.
const unsentTeams = function (teams) {
  if ($("#substituteTeams").prop("disabled")) {
    return [];
  }
  return Object.keys(teams).filter(station => {
    const typed = getTeamNumber(station);
    return typed > 0 && typed !== lastTeams[station] && typed !== (teams[station] ? teams[station].Id : 0);
  }).map(station => `${getTeamNumber(station)} in ${station}`);
};

// Handles a websocket message to update the teams for the current match.
const handleMatchLoad = function (data) {
  isReplay = data.IsReplay;
  const typedTeams = unsentTeams(data.Teams);

  fetch("/match_play/match_load")
    .then(pageText)
    .then(html => $("#matchListColumn").html(html))
    .catch(error => console.error("Could not load /match_play/match_load:", error));

  $("#matchName").text(data.Match.LongName);
  $("#testMatchName").val(data.Match.LongName);
  $("#timeoutDescription").val(data.BreakDescription || "Field Break");
  $("#timeoutNextMatchText").val(data.BreakNextMatchName || "");
  $("#testMatchSettings").toggle(data.Match.Type === testMatchType);
  lastMatchType = data.Match.Type;
  renderScoreSummary();
  renderNext();
  hideNotice();
  $.each(data.Teams, function (station, team) {
    const teamId = $(`#status${station} .team-number`);
    lastTeams[station] = team ? team.Id : 0;
    teamId.val(team ? team.Id : "");
    teamId.prop("disabled", !data.AllowSubstitution);
  });
  if (typedTeams.length > 0) {
    showNotice(`${data.Match.LongName} was loaded before these typed teams were set: ${typedTeams.join(", ")}.`);
  }
  $("#playoffRedAllianceInfo").html(formatPlayoffAllianceInfo(data.Match.PlayoffRedAlliance, data.RedOffFieldTeams));
  $("#playoffBlueAllianceInfo").html(formatPlayoffAllianceInfo(data.Match.PlayoffBlueAlliance, data.BlueOffFieldTeams));

  $("#substituteTeams").prop("disabled", true);
  $("#showOverlay").prop("disabled", false);
  $("#introRadio").prop("disabled", false);
  $("#muteMatchSounds").prop("checked", false);
}

// Handles a websocket message to update the match time countdown.
const handleMatchTime = function (data) {
  lastMatchTime = data;
  translateMatchTime(data, function (matchState, matchStateText, countdownSec, phase) {
    // While a phase is running, say which one: a game may split a stretch of the match into several.
    const samePhase = phase === null || phase.name.toLowerCase() === matchStateText.toLowerCase();
    $("#matchState").text(samePhase ? matchStateText : matchStateText + " \u2013 " + phase.name);
    $("#matchTime").text(countdownSec);
  });
};

// Handles a websocket message to update the match score.
const handleRealtimeScore = function (data) {
  lastRealtimeScore = data;
  renderScoreSummary();
};

// Returns the alliance's part of the latest score if it belongs to the active game, or null.
const getAllianceScore = function (allianceId) {
  if (lastRealtimeScore === null || !GameView.isReady() || lastRealtimeScore.gameHash !== GameView.view.hash) {
    return null;
  }
  return lastRealtimeScore.alliances[allianceId] || null;
};

// Shows the score of each alliance and, below the controls, how the game breaks it down: the breakdown rows and
// ranking points come from the game, so this works for any of them.
const renderScoreSummary = function () {
  if (!GameView.isReady()) {
    return;
  }
  const view = GameView.view;
  const container = $("#scoreSummary").empty();
  // The second alliance is on the left, as it is in the list of teams above.
  GameView.alliances().slice().reverse().forEach(function (alliance) {
    const slot = GameView.slot(alliance.id);
    const score = getAllianceScore(alliance.id);
    $(`#${slot}Score`).text(score === null ? "\u00a0" : GameView.formatNumber(score.score));

    const table = $("<table class='table table-sm mb-0 score-summary-table'></table>");
    const addRow = function (name, value, cssClass) {
      const row = $("<tr></tr>").addClass(cssClass || "");
      row.append($("<th scope='row'></th>").text(name));
      row.append($("<td class='text-end font-monospace'></td>").text(value));
      table.append(row);
    };
    const breakdown = score === null ? [] : score.breakdown || [];
    view.breakdown.forEach(function (row) {
      const computed = breakdown.find(function (candidate) { return candidate.id === row.id; });
      addRow(row.name, computed ? GameView.formatNumber(computed.value) : "");
    });
    addRow("Score", score === null ? "" : GameView.formatNumber(score.score), "score-summary-total");
    // Ranking points only mean something in a qualification match.
    if (lastMatchType === matchTypeQualification) {
      view.rankingPoints.forEach(function (rankingPoint) {
        const value = score === null ? undefined : (score.rp || {})[rankingPoint.id];
        addRow(rankingPoint.name, value === undefined ? "" : GameView.formatNumber(value));
      });
      addRow("Ranking points", score === null ? "" : GameView.formatNumber(score.rpTotal), "score-summary-total");
    }
    const card = $("<div class='card card-body'></div>").attr("data-side", GameView.alliances().indexOf(alliance));
    card.append($("<h6></h6>").text(alliance.name + " score"), table);
    container.append($("<div class='col-lg-6'></div>").append(card));
  });
};

// Fills in everything on the page that the game names, and draws again what depends on it.
const renderGame = function () {
  GameView.alliances().forEach(function (alliance, index) {
    $(`[data-alliance-label=${index}]`).text(alliance.name);
  });
  if (lastMatchTime !== null) {
    handleMatchTime(lastMatchTime);
  }
  if (lastScoringStatus !== null) {
    handleScoringStatus(lastScoringStatus);
  }
  renderScoreSummary();
  renderNext();
};

// Handles a websocket message to populate the final score data.
const handleScorePosted = function (data) {
  let matchName = data.match ? data.match.LongName : "";
  if (matchName) {
    $("#scoreRadio").prop("disabled", false);
  } else {
    matchName = "None"
  }
  $("#savedMatchName").text(matchName);
  // A test match has no stored result to correct.
  const savedMatchId = data.match ? data.match.Id : 0;
  $("#editSavedMatch").toggleClass("d-none", !savedMatchId).attr("href", `/match_review/${savedMatchId}/edit`);
}

// Handles a websocket message to update the audience display screen selector.
const handleAudienceDisplayMode = function (data) {
  $("input[name=audienceDisplay]:checked").prop("checked", false);
  $("input[name=audienceDisplay][value=" + data + "]").prop("checked", true);
};

// Handles a websocket message to signal whether the referee and scorers have committed after the match.
const handleScoringStatus = function (data) {
  lastScoringStatus = data;
  renderNext();
  $("#refereeScoreStatus").attr("data-ready", data.RefereeScoreReady);

  // One badge per scoring panel position of the game, under the name the game gives the panel.
  const names = {};
  if (GameView.isReady()) {
    GameView.view.panels.forEach(function (panel) {
      names[panel.id] = panel.name;
    });
    GameView.alliances().forEach(function (alliance) {
      names[alliance.id] = names[alliance.id] || alliance.name;
    });
  }
  const container = $("#panelScoreStatuses").empty();
  Object.keys(data.PositionStatuses).sort().forEach(function (position) {
    const status = data.PositionStatuses[position];
    const badge = $("<span class='badge badge-scoring'></span>")
      .text(`${names[position] || position} ${status.NumPanelsReady}/${status.NumPanels}`)
      .attr("data-present", status.NumPanels > 0).attr("data-ready", status.Ready);
    container.append(" ", badge);
  });
  // The line referees' tablets, shown only when there are any; they do not hold up the commit.
  const lineReferees = data.LineReferees;
  if (lineReferees && lineReferees.NumPanels > 0) {
    container.append(" ", $("<span class='badge badge-scoring'></span>")
      .text(`Line referees ${lineReferees.NumPanelsReady}/${lineReferees.NumPanels}`)
      .attr("data-present", true).attr("data-ready", lineReferees.Ready));
  }
};

// Handles a websocket message to update the alliance station display screen selector.
const handleAllianceStationDisplayMode = function (data) {
  $("input[name=allianceStationDisplay]:checked").prop("checked", false);
  $("input[name=allianceStationDisplay][value=" + data + "]").prop("checked", true);
};

// Handles a websocket message to update the event status message.
const handleEventStatus = function (data) {
  if (data.CycleTime === "") {
    $("#cycleTimeMessage").text("Last cycle time: Unknown");
  } else {
    $("#cycleTimeMessage").text("Last cycle time: " + data.CycleTime);
  }
  $("#earlyLateMessage").text(data.EarlyLateMessage);
};

const formatPlayoffAllianceInfo = function (allianceNumber, offFieldTeams) {
  if (allianceNumber === 0) {
    return "";
  }
  let allianceInfo = `<b>Alliance ${allianceNumber}</b>`;
  if (offFieldTeams.length > 0) {
    allianceInfo += ` (not on field: ${offFieldTeams.map(team => team.Id).join(", ")})`;
  }
  return allianceInfo;
}

$(function () {
  // Activate tooltips above the status headers.
  const tooltipTriggerList = document.querySelectorAll("[data-bs-toggle=tooltip]");
  const tooltipList = [...tooltipTriggerList].map(element => new bootstrap.Tooltip(element));

  // Draw what the game names when it arrives, and again whenever it changes.
  GameView.onChange(renderGame);

  // Enter in a team number puts the teams on the field, as the button does.
  $(".team-number").on("input", function () {
    $("#substituteTeams").prop("disabled", false);
  }).on("keydown", function (event) {
    if (event.key === "Enter") {
      substituteTeams();
    }
  });

  // Set up the websocket back to the server.
  websocket = new CheesyWebsocket("/match_play/websocket", {
    allianceStationDisplayMode: function (event) {
      handleAllianceStationDisplayMode(event.data);
    },
    arenaStatus: function (event) {
      handleArenaStatus(event.data);
    },
    audienceDisplayMode: function (event) {
      handleAudienceDisplayMode(event.data);
    },
    error: function (event) {
      showNotice(event.data);
    },
    teamsNotListed: function (event) {
      handleTeamsNotListed(event.data);
    },
    deviceFaults: function (event) {
      handleDeviceFaults(event.data);
    },
    eventStatus: function (event) {
      handleEventStatus(event.data);
    },
    matchLoad: function (event) {
      handleMatchLoad(event.data);
    },
    matchTime: function (event) {
      handleMatchTime(event.data);
    },
    game: function (event) {
      handleGame(event.data);
    },
    realtimeScore: function (event) {
      handleRealtimeScore(event.data);
    },
    scorePosted: function (event) {
      handleScorePosted(event.data);
    },
    scoringStatus: function (event) {
      handleScoringStatus(event.data);
    },
  }, {
    open: function () { isNewConnection = true; },
    quietLimitSec: quietLimitSec,
    lostText: function () {
      return abortPress.isWaiting() ? "ABORT HAS NOT REACHED GALAXIA. It is sent as soon as the connection is back. " +
        "If a robot has to stop now, use an emergency stop." :
        "Lost the connection to Galaxia; reconnecting. Of what is pressed on this page only Abort is sent later.";
    },
  });
});

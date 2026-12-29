// Copyright 2014 Team 254. All Rights Reserved.
// Author: pat@patfairbank.com (Patrick Fairbank)
//
// Client-side methods for the alliance station display.
//
// The stations are the field's: R1 to R3 belong to the first alliance of the game and B1 to B3 to the second,
// whatever the game calls them. Phases, alliance colours and scores come from the game view and the generic messages;
// see game_view.js and display_shared.js, which must be loaded first.

var station = "";
var blinkInterval;
var currentScreen = "blank";
var websocket;

// The last message of each kind, kept so that the display can be drawn again when the game arrives or changes.
var lastMatchTime = null;
var lastRealtimeScore = null;

// Handles a websocket message to change which screen is displayed.
var handleAllianceStationDisplayMode = function (targetScreen) {
  currentScreen = targetScreen;
  if (station === "") {
    // Don't do anything if this screen hasn't been assigned a position yet.
  } else {
    var body = $("body");
    body.attr("data-mode", targetScreen);
    if (targetScreen === "timeout") {
      body.attr("data-position", "middle");
    } else {
      switch (station[1]) {
        case "1":
          body.attr("data-position", "right");
          break;
        case "2":
          body.attr("data-position", "middle");
          break;
        case "3":
          body.attr("data-position", "left");
          break;
      }
    }
  }
};

// Handles a websocket message to update the team to display.
var handleMatchLoad = function (data) {
  if (station !== "") {
    var team = data.Teams[station];
    if (team) {
      $("#teamNumber").text(team.Id);
      $("#teamNameText").attr("data-alliance-bg", station[0]).text(team.Nickname);

      var ranking = data.Rankings[team.Id];
      if (ranking && data.Match.Type === matchTypeQualification) {
        $("#teamRank").attr("data-alliance-bg", station[0]).text(ranking);
      } else {
        $("#teamRank").attr("data-alliance-bg", station[0]).text("");
      }
    } else {
      $("#teamNumber").text("");
      $("#teamNameText").attr("data-alliance-bg", station[0]).text("");
      $("#teamRank").attr("data-alliance-bg", station[0]).text("");
    }

    fitTeamName();

    // Populate extra alliance info if this is a playoff match.
    let playoffAlliance = data.Match.PlayoffRedAlliance;
    let offFieldTeams = data.RedOffFieldTeams;
    if (station[0] === "B") {
      playoffAlliance = data.Match.PlayoffBlueAlliance;
      offFieldTeams = data.BlueOffFieldTeams;
    }
    if (playoffAlliance > 0) {
      let playoffAllianceInfo = `Alliance ${playoffAlliance}`;
      if (offFieldTeams.length) {
        playoffAllianceInfo += `&emsp; Not on field: ${offFieldTeams.map(team => team.Id).join(", ")}`;
      }
      $("#playoffAllianceInfo").html(playoffAllianceInfo);
    } else {
      $("#playoffAllianceInfo").text("");
    }
  }
};

// What a drive team can do about each item of the pre-match check, by the item's name; field/pre_match_check.go names
// them. An item that is not here is shown as the check words it.
const stationNeedTexts = {
  "Field radio": function () { return "Wait: the field radio is being set up"; },
  "Driver station": function (detail) {
    return detail === "not connected" ? "Connect the driver station" : "Wrong station: " + detail;
  },
  "Robot radio": function () { return "Turn the robot on: its radio is not linked"; },
  "Robot": function () { return "The radio is linked, the robot is not: wait, or check its code"; },
  "Battery": function (detail) { return "Change the battery: " + detail; },
};

// Returns what the drive team at a station should know now, as {text, ready}, from the arena's status. An empty text
// shows nothing.
var stationMessage = function (data, stationId) {
  const status = data.AllianceStations[stationId];
  const checks = data.StationChecks || {};
  if (!status) {
    return {text: "", ready: false};
  }
  const matchState = matchStates[data.MatchState];
  if (matchState === "POST_MATCH") {
    return {text: status.Team ? "Match over: wait to be let onto the field" : "", ready: false};
  }
  if (matchState !== "PRE_MATCH") {
    return {text: "", ready: false};
  }
  if (!status.Team) {
    return {text: "No team in this station", ready: false};
  }
  if (status.Bypass) {
    return {text: "Not in this match: ask the field staff", ready: false};
  }
  if (status.EStop) {
    return {text: "Emergency stop is on: ask the field staff", ready: false};
  }
  const check = checks[stationId];
  if (check && check.Light === "red") {
    const item = check.Items.find(item => !item.Ok);
    const words = stationNeedTexts[item.Name];
    // Without a voltage there is nothing to say about the battery.
    const known = words && !(item.Name === "Battery" && item.Detail.startsWith("no reading"));
    return {text: known ? words(item.Detail) : `${item.Name}: ${item.Detail}`, ready: false};
  }
  if (!check || check.Light !== "green") {
    return {text: "", ready: false};
  }
  const others = Object.keys(checks).filter(id => id !== stationId && checks[id].Light === "red")
    .map(id => data.AllianceStations[id].Team.Id);
  if (others.length > 0) {
    const last = others.pop();
    return {text: `Ready. Waiting for ${others.length ? others.join(", ") + " and " : ""}${last}`, ready: true};
  }
  const conditions = data.StartMatchConditions || [];
  return {text: conditions.length > 0 ? "Ready. Waiting for the field" : "Ready. The match can start", ready: true};
};

// Shows what the drive team should know now.
var renderStationNeeds = function (data) {
  const message = stationMessage(data, station);
  $("#stationNeeds").text(message.text).attr("data-ready", message.ready)
    .attr("data-empty", !(data.AllianceStations[station] && data.AllianceStations[station].Team));
};

// Makes the team's name fit in one line, whatever its length.
var fitTeamName = function () {
  const bar = $("#teamName").css("font-size", "");
  const name = document.getElementById("teamNameText");
  const available = window.innerWidth * 0.94;
  if (name.offsetWidth > available) {
    bar.css("font-size", Math.floor(parseFloat(bar.css("font-size")) * available / name.offsetWidth) + "px");
  }
};

// Handles a websocket message to update the team connection status.
var handleArenaStatus = function (data) {
  stationStatus = data.AllianceStations[station];
  renderStationNeeds(data);
  var blink = false;
  if (stationStatus && stationStatus.Bypass) {
    $("#match").attr("data-status", stationStatus.Team ? "bypass" : "");
  } else if (stationStatus && !stationStatus.Team) {
    // Nobody is expected here, so it does not stand out in the alliance's colour.
    $("#match").attr("data-status", "");
  } else if (stationStatus) {
    if (!stationStatus.DsConn || !stationStatus.DsConn.DsLinked) {
      $("#match").attr("data-status", station[0]);
    } else if (!stationStatus.DsConn.RobotLinked) {
      blink = true;
      if (!blinkInterval) {
        blinkInterval = setInterval(function () {
          var status = $("#match").attr("data-status");
          $("#match").attr("data-status", (status === "") ? station[0] : "");
        }, 250);
      }
    } else {
      $("#match").attr("data-status", "");
    }
  }

  if (!blink && blinkInterval) {
    clearInterval(blinkInterval);
    blinkInterval = null;
  }
};

// Handles a websocket message to update the match time countdown.
var handleMatchTime = function (data) {
  lastMatchTime = data;
  translateMatchTime(data, function (matchState, matchStateText, countdownSec, phase) {
    if (station[0] === "N") {
      // Pin the state for a non-alliance display to an in-match state, so as to always show time or score.
      matchState = "IN_MATCH";
    }
    $("#timeRemaining").text(getCountdownString(countdownSec));
    $("#phaseName").text(phase === null ? "" : phase.name);
    $("#match").attr("data-state", matchState);
  });
};

// Handles a websocket message to update the match score.
var handleRealtimeScore = function (data) {
  lastRealtimeScore = data;
  $("#redScore").text(DisplayShared.scoreText(data, GameView.allianceIdForSlot("red")));
  $("#blueScore").text(DisplayShared.scoreText(data, GameView.allianceIdForSlot("blue")));
};

$(function () {
  // Read the configuration for this display from the URL query string.
  var urlParams = new URLSearchParams(window.location.search);
  station = urlParams.get("station");

  // The drive teams see the countdown to the start of the match; the sound is the audience display's to play.
  // The screen is dimmed behind it: this display turns white when the match starts, and the numerals are white.
  CountdownDisplay.init({
    container: document.getElementById("countdown"),
    style: urlParams.get("countdown") || "full",
    colors: function () {
      const first = GameView.allianceAt(0);
      const second = GameView.allianceAt(1);
      return first === null || second === null ? null : [first.color, second.color];
    },
    // The timer is not on screen until the match starts, which is when the countdown looks for it.
    resolveTarget: function () {
      return document.getElementById("timeRemaining");
    },
  });

  // The font may arrive after the name, and the screen may be turned.
  $(window).on("resize", fitTeamName);
  document.fonts.ready.then(fitTeamName);

  // Draw the clock and the scores again when the game arrives or changes.
  GameView.onChange(function () {
    if (lastMatchTime !== null) {
      handleMatchTime(lastMatchTime);
    }
    if (lastRealtimeScore !== null) {
      handleRealtimeScore(lastRealtimeScore);
    }
  });

  // Set up the websocket back to the server.
  websocket = new CheesyWebsocket("/displays/alliance_station/websocket", {
    allianceStationDisplayMode: function (event) {
      handleAllianceStationDisplayMode(event.data);
    },
    arenaStatus: function (event) {
      handleArenaStatus(event.data);
    },
    countdown: function (event) {
      CountdownDisplay.handle(event.data);
    },
    game: function (event) {
      handleGame(event.data);
    },
    matchLoad: function (event) {
      handleMatchLoad(event.data);
    },
    matchTime: function (event) {
      handleMatchTime(event.data);
    },
    realtimeScore: function (event) {
      handleRealtimeScore(event.data);
    }
  });
});

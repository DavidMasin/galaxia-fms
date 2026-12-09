// Copyright 2018 Team 254. All Rights Reserved.
// Author: pat@patfairbank.com (Patrick Fairbank)
//
// Client-side logic for the field monitor display.
//
// The stations are the field's: R1 to R3 belong to the first alliance of the game and B1 to B3 to the second,
// whatever the game calls them. Phases, alliance colours and scores come from the game view and the generic messages;
// see game_view.js and display_shared.js, which must be loaded first.

let websocket;
let currentMatchId;
let redSide;
let blueSide;
const lowBatteryThreshold = 8;

// The last message of each kind, kept so that the display can be drawn again when the game arrives or changes.
let lastMatchTime = null;
let lastRealtimeScore = null;

// Whether team boxes carry a QR code (?qr=true), for a monitor teams walk past in the queue or the pits.
let showTeamQr = false;

// Draws the QR code a team scans to open the connection report of its last match. The address is per team, not per
// match, so it stays valid after the match ends; it is drawn again only when the team in the box changes.
const drawTeamQr = function (element, teamId) {
  if (!showTeamQr || element.length === 0 || element.attr("data-team") === String(teamId)) {
    return;
  }
  element.attr("data-team", String(teamId));
  if (!teamId) {
    element.empty().removeAttr("href");
    return;
  }
  const url = location.origin + "/reports/connection/team/" + teamId;
  const qr = qrcode(0, "M");
  qr.addData(url);
  qr.make();
  element.attr("href", url).html(qr.createSvgTag({cellSize: 4, margin: 4, scalable: true}));
};

const handleArenaStatus = function (data) {
  // If getting data for the wrong match (e.g. after a server restart), reload the page.
  if (currentMatchId == null) {
    currentMatchId = data.MatchId;
  } else if (currentMatchId !== data.MatchId) {
    location.reload();
  }

  $.each(data.AllianceStations, function (station, stationStatus) {
    // Select the DOM elements corresponding to the team station.
    let teamElementPrefix;
    if (station[0] === "R") {
      teamElementPrefix = "#" + redSide + "Team" + station[1];
    } else {
      teamElementPrefix = "#" + blueSide + "Team" + station[1];
    }
    const teamIdElement = $(teamElementPrefix + "Id");
    const teamNotesElement = $(teamElementPrefix + "Notes");
    const teamNotesTextElement = $(teamElementPrefix + "Notes div");
    const teamEthernetElement = $(teamElementPrefix + "Ethernet");
    const teamDsElement = $(teamElementPrefix + "Ds");
    const teamRadioElement = $(teamElementPrefix + "Radio");
    const teamRadioIconElement = $(teamElementPrefix + "Radio i");
    const teamRobotElement = $(teamElementPrefix + "Robot");
    const teamBatteryElement = $(teamElementPrefix + "Battery");
    const teamBypassElement = $(teamElementPrefix + "Bypass");
    const teamStatsElement = $(teamElementPrefix + "Stats");
    const teamBandwidthElement = $(teamElementPrefix + "Bandwidth");
    const teamTripTimeElement = $(teamElementPrefix + "TripTime");
    const teamMissedPacketsElement = $(teamElementPrefix + "MissedPackets");

    teamNotesTextElement.attr("data-station", station);

    drawTeamQr($(teamElementPrefix + "Qr"), stationStatus.Team ? stationStatus.Team.Id : 0);

    if (stationStatus.Team) {
      // Set the team number and status.
      teamIdElement.text(stationStatus.Team.Id);
      let status = "no-link";
      if (stationStatus.Bypass) {
        status = "";
      } else if (stationStatus.DsConn) {
        if (stationStatus.DsConn.WrongStation) {
          status = "wrong-station";
        } else if (stationStatus.DsConn.RobotLinked) {
          status = "robot-linked";
        } else if (stationStatus.DsConn.RioLinked) {
          status = "rio-linked";
        } else if (stationStatus.DsConn.RadioLinked) {
          status = "radio-linked";
        } else if (stationStatus.DsConn.DsLinked) {
          status = "ds-linked";
        }
      }
      teamIdElement.attr("data-status", status);
      teamNotesTextElement.text(stationStatus.Team.FtaNotes);
      teamNotesElement.attr("data-status", status);
    } else {
      // No team is present in this position for this match; blank out the status.
      teamIdElement.text("");
      teamNotesTextElement.text("");
      teamNotesElement.attr("data-status", "");
    }

    // Format the Ethernet status box.
    teamEthernetElement.attr("data-status-ok", stationStatus.Ethernet ? "true" : "");
    if (stationStatus.DsConn && stationStatus.DsConn.DsRobotTripTimeMs > 0) {
      teamEthernetElement.text(stationStatus.DsConn.DsRobotTripTimeMs);
    } else {
      teamEthernetElement.text("ETH");
    }

    const wifiStatus = stationStatus.WifiStatus;
    teamRadioIconElement.attr("class", `bi-reception-${wifiStatus.ConnectionQuality}`);

    $("#accessPointStatus").attr("data-status", data.AccessPointStatus);
    $("#switchStatus").attr("data-status", data.SwitchStatus);

    if (stationStatus.DsConn) {
      // Format the driver station status box.
      const dsConn = stationStatus.DsConn;
      teamDsElement.attr("data-status-ok", dsConn.DsLinked);
      teamDsElement.text(dsConn.MissedPacketCount);

      // Format the radio status box according to the connection status of the robot radio.
      const radioOkay = stationStatus.Team && stationStatus.Team.Id === wifiStatus.TeamId &&
        (wifiStatus.RadioLinked || dsConn.RobotLinked);
      teamRadioElement.attr("data-status-ok", radioOkay);

      // Format the robot status box.
      const rioOkay = dsConn.RobotLinked;
      teamRobotElement.attr("data-status-ok", rioOkay);
      if (stationStatus.DsConn.SecondsSinceLastRobotLink > 1 && stationStatus.DsConn.SecondsSinceLastRobotLink < 1000) {
        teamRobotElement.text(stationStatus.DsConn.SecondsSinceLastRobotLink.toFixed());
      } else {
        teamRobotElement.text("RIO");
      }
      const batteryOkay = dsConn.BatteryVoltage > lowBatteryThreshold && dsConn.RobotLinked;
      teamBatteryElement.attr("data-status-ok", batteryOkay);
      // 0 V is no reading (no robot, or nothing reported a voltage), not a flat battery.
      teamBatteryElement.text(dsConn.BatteryVoltage > 0 ? dsConn.BatteryVoltage.toFixed(1) + "V" : "-");

      const btuOkay = !stationStatus.Bandwidth.OverLimit && dsConn.RobotLinked;
      teamStatsElement.attr("data-status-ok", btuOkay);
      if (wifiStatus.MBits >= 0.01) {
        teamBandwidthElement.text(wifiStatus.MBits.toFixed(2));
        teamTripTimeElement.text(dsConn.DsRobotTripTimeMs);
        teamMissedPacketsElement.text(dsConn.MissedPacketCount);
      } else {
        teamBandwidthElement.text("-");
        teamTripTimeElement.text("-");
        teamMissedPacketsElement.text("-");
      }
    } else {
      teamDsElement.attr("data-status-ok", "");
      teamDsElement.text("DS");
      teamRobotElement.attr("data-status-ok", "");
      teamRobotElement.text("RIO");
      teamBatteryElement.text("-");
      teamBandwidthElement.text("-");
      teamTripTimeElement.text("-");
      teamMissedPacketsElement.text("-");

      // Format the robot status box according to whether the AP is configured with the correct SSID.
      const expectedTeamId = stationStatus.Team ? stationStatus.Team.Id : 0;
      if (wifiStatus.TeamId === expectedTeamId) {
        if (wifiStatus.RadioLinked) {
          teamRadioElement.attr("data-status-ok", true);
        } else {
          teamRadioElement.attr("data-status-ok", "");
        }
      } else {
        teamRadioElement.attr("data-status-ok", false);
      }
    }

    if (stationStatus.EStop) {
      teamBypassElement.attr("data-status-ok", false);
      teamBypassElement.text("E-STP");
    } else if (stationStatus.AStop) {
      teamBypassElement.attr("data-status-ok", true);
      teamBypassElement.text("A-STP");
    } else if (stationStatus.Bypass) {
      teamBypassElement.attr("data-status-ok", false);
      teamBypassElement.text("BYP");
    } else {
      teamBypassElement.attr("data-status-ok", true);
      teamBypassElement.text("");
    }
  });
};

// Handles a websocket message to update the match time countdown.
const handleMatchTime = function (data) {
  lastMatchTime = data;
  const clock = DisplayShared.clock(data);
  if (clock === null) {
    return;
  }
  $("#matchState").text(clock.stateLabel);
  $("#matchTime").text(clock.countdownSec);
  if (clock.state === "PRE_MATCH" || clock.state === "POST_MATCH") {
    $(".ds-dependent").attr("data-preMatch", "true");
  } else {
    $(".ds-dependent").attr("data-preMatch", "false");
  }
};

// Handles a websocket message to update the match score.
const handleRealtimeScore = function (data) {
  lastRealtimeScore = data;
  $(`#${redSide}Score`).text(DisplayShared.scoreText(data, GameView.allianceIdForSlot("red")));
  $(`#${blueSide}Score`).text(DisplayShared.scoreText(data, GameView.allianceIdForSlot("blue")));
};

// Handles a websocket message to update current match
const handleMatchLoad = function (data) {
  $("#matchName").text(data.Match.LongName);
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

// Makes the team notes section editable and handles saving edits to the server.
const editFtaNotes = function (element) {
  const teamNotesTextElement = $(element);
  const textArea = $("<textarea />");
  textArea.val(teamNotesTextElement.text());
  teamNotesTextElement.replaceWith(textArea);
  textArea.focus();
  textArea.blur(function () {
    textArea.replaceWith(teamNotesTextElement);
    if (textArea.val() !== teamNotesTextElement.text()) {
      websocket.send("updateTeamNotes", {station: teamNotesTextElement.attr("data-station"), notes: textArea.val()});
    }
  });
};

$(function () {
  // Read the configuration for this display from the URL query string.
  const urlParams = new URLSearchParams(window.location.search);
  const reversed = urlParams.get("reversed");
  if (reversed === "true") {
    redSide = "right";
    blueSide = "left";
  } else {
    redSide = "left";
    blueSide = "right";
  }

  //Read if display to be used in a Driver Station, ignore FTA flag if so.
  const driverStation = urlParams.get("ds");
  if (driverStation === "true") {
    $(".fta-dependent").attr("data-fta", "false");
    $(".ds-dependent").attr("data-ds", driverStation);
  } else {
    $(".fta-dependent").attr("data-fta", urlParams.get("fta"));
    $(".ds-dependent").attr("data-ds", driverStation);
  }

  showTeamQr = urlParams.get("qr") === "true";
  $(".qr-dependent").attr("data-qr", showTeamQr ? "true" : "false");

  $(".reversible-left").attr("data-reversed", reversed);
  $(".reversible-right").attr("data-reversed", reversed);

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
  websocket = new CheesyWebsocket("/displays/field_monitor/websocket", {
    arenaStatus: function (event) {
      handleArenaStatus(event.data);
    },
    eventStatus: function (event) {
      handleEventStatus(event.data);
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
    },
  });
});

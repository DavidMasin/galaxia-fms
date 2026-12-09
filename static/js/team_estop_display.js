// Client-side methods for the team E-stop display: the team number, the match clock and two touch buttons that let
// the team E-stop or A-stop its own robot.
//
// The stations are the field's: R1 to R3 belong to the first alliance of the game and B1 to B3 to the second. Phases
// and alliance colours come from the game view; see game_view.js and match_timing.js, which must be loaded first.

// The server sends arenaStatus at least every 500 ms in every match state, so a longer gap means that the display is
// no longer hearing from the field and its button presses may not be getting through.
const arenaStatusTimeoutMs = 1500;
// How long A-STOP taps are ignored after a tap is sent or the A-stop changes, so that a double tap cannot undo itself.
const aStopDebounceMs = 1000;
// How long an error from the server stays on screen.
const errorMessageDurationMs = 3000;
// The match states before the match, in which an A-stop made on this display can be released again.
const beforeMatchStates = ["PRE_MATCH", "TIMEOUT_ACTIVE", "POST_TIMEOUT"];

var station = "";
var stationValid = false;
var authorized = false;
var websocket;
var websocketOpen = false;
var lastArenaStatusTime = 0;
var connected = false;
var eStopped = false;
var aStopped = false;
var preMatchAStop = false;
var aStopIgnoreUntil = 0;
var matchState = "";
var currentPhase = null;
var lastMatchTime = null;
var errorMessageTimeout;
var driverStationsInControl = false;

// Returns true if the robots are currently in an autonomous phase of the game.
var inAutoPhase = function () {
  return matchState === "IN_MATCH" && currentPhase !== null && currentPhase.robots === "auto";
};

// Returns true if the A-stop is latched and can be released from this display: only one made in software before the
// match (not a physical button being held), and only until the match starts.
var isAStopReleasable = function () {
  return aStopped && preMatchAStop && beforeMatchStates.includes(matchState);
};

// Updates the stop buttons from the match state and the latched stops. The E-stop can be used while a match is
// starting or running. The A-stop can be used before the match and during the autonomous phases; one made before the
// match can be released by tapping the button again until the match starts. Both are disabled while the display is
// disconnected or not logged in.
var updateStopButtons = function () {
  // With the driver stations in control the FMS turns them away, so its stops would reach no robot.
  var usable = connected && stationValid && authorized && !driverStationsInControl;
  var eStopAvailable = matchState === "COUNTDOWN" || matchState === "IN_MATCH";
  $("#eStopButton")
    .prop("disabled", !usable || eStopped || !eStopAvailable)
    .attr("data-latched", eStopped)
    .attr("data-unavailable", !eStopped && !eStopAvailable)
    .text(eStopped ? "E-STOPPED" : "E-STOP");

  var aStopAvailable = beforeMatchStates.includes(matchState) || matchState === "COUNTDOWN" || inAutoPhase();
  var aStopReleasable = isAStopReleasable();
  $("#aStopButton")
    .prop("disabled", !usable || (aStopped ? !aStopReleasable : !aStopAvailable))
    .attr("data-latched", aStopped)
    .attr("data-unavailable", !aStopped && !aStopAvailable)
    .html(aStopped ? "A-STOPPED" + (aStopReleasable ? "<small>Tap to release</small>" : "") : "A-STOP");
};

// Works out whether the display is connected: the websocket must be open and an arenaStatus must have arrived
// recently. The buttons are greyed out and a banner is shown whenever it is not.
var updateConnection = function () {
  var nowConnected = websocketOpen && Date.now() - lastArenaStatusTime < arenaStatusTimeoutMs;
  if (nowConnected === connected) {
    return;
  }
  connected = nowConnected;
  $("body").attr("data-connected", connected);
  $("#disconnectedBanner").toggle(!connected);
  updateLoginBanner();
  updateStopButtons();
};

// Shows a banner whenever the display is not logged in, so that it is obvious before anyone presses a button that the
// buttons will not work. The disconnected banner takes its place while disconnected, since the login cannot be checked
// then.
var updateLoginBanner = function () {
  $("#loginRequired").toggle(connected && !authorized);
};

// Handles a websocket message telling the display whether it may stop robots, sent when it connects and whenever that
// changes.
var handleAuthorization = function (data) {
  authorized = data.Authorized;
  $("body").attr("data-authorized", authorized);
  updateLoginBanner();
  updateStopButtons();
};

// Shows an error from the server briefly, without blocking the page, so that the buttons keep working.
var showErrorMessage = function (message) {
  console.log(message);
  $("#errorMessage").text(message).show();
  clearTimeout(errorMessageTimeout);
  errorMessageTimeout = setTimeout(function () {
    $("#errorMessage").hide();
  }, errorMessageDurationMs);
};

// Sends a command to the server, if connected.
var sendCommand = function (type) {
  if (!connected) {
    return;
  }
  try {
    websocket.send(type, null);
  } catch (err) {
    showErrorMessage("Could not send command: " + err);
  }
};

// Handles a websocket message to update the team to display.
var handleMatchLoad = function (data) {
  var team = data.Teams[station];
  $("#teamNumber").text(team ? team.Id : "");
};

// Handles a websocket message to update the latched stops of this station.
var handleArenaStatus = function (data) {
  var stationStatus = data.AllianceStations[station];
  lastArenaStatusTime = Date.now();
  if (!!data.DriverStationsInControl !== driverStationsInControl) {
    driverStationsInControl = !!data.DriverStationsInControl;
    $("#dsInControlBanner").toggle(driverStationsInControl);
    updateStopButtons();
  }
  if (stationStatus) {
    if (stationStatus.AStop !== aStopped) {
      aStopIgnoreUntil = Date.now() + aStopDebounceMs;
    }
    eStopped = stationStatus.EStop;
    aStopped = stationStatus.AStop;
    preMatchAStop = stationStatus.PreMatchAStop === true;
  }
  updateStopButtons();
  updateConnection();
};

// Handles a websocket message to update the match state and clock.
var handleMatchTime = function (data) {
  lastMatchTime = data;
  matchState = matchStates[data.MatchState];
  translateMatchTime(data, function (state, matchStateText, countdownSec, phase) {
    currentPhase = phase;
    $("#matchTimerValue").text(getCountdownString(Math.max(countdownSec, 0)));
    $("#matchStateText").text(matchStateText);
    $("#phaseName").text(phase === null ? "" : phase.name.toUpperCase());
  });
  updateStopButtons();
};

$(function () {
  // Read the configuration of this display from the URL query string. The server says whether it is a valid station.
  var urlParams = new URLSearchParams(window.location.search);
  station = urlParams.get("station") || "";
  stationValid = $("body").attr("data-station-valid") === "true";
  authorized = $("body").attr("data-authorized") === "true";
  $("body").attr("data-alliance", station.charAt(0)).attr("data-connected", connected);
  $("#stationName").text(station);
  $("#disconnectedBanner").show();
  updateStopButtons();

  // The E-stop is never debounced; every tap is sent straight away.
  $("#eStopButton").on("click", function () {
    sendCommand("eStop");
  });
  $("#aStopButton").on("click", function () {
    if (Date.now() < aStopIgnoreUntil) {
      return;
    }
    aStopIgnoreUntil = Date.now() + aStopDebounceMs;
    if (isAStopReleasable()) {
      sendCommand("aStopRelease");
    } else if (!aStopped) {
      sendCommand("aStop");
    }
  });

  // Draw the clock again when the game arrives or changes.
  GameView.onChange(function () {
    if (lastMatchTime !== null) {
      handleMatchTime(lastMatchTime);
    }
  });

  // Set up the websocket back to the server.
  websocket = new CheesyWebsocket(
    "/displays/team_estop/websocket",
    {
      arenaStatus: function (event) {
        handleArenaStatus(event.data);
      },
      authorization: function (event) {
        handleAuthorization(event.data);
      },
      error: function (event) {
        showErrorMessage(event.data);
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
    },
    {
      open: function () {
        // The display stays disconnected until the first arenaStatus arrives, which the server sends right away.
        websocketOpen = true;
        updateConnection();
      },
      close: function () {
        websocketOpen = false;
        updateConnection();
      },
    }
  );

  // Watch for arenaStatus messages stopping even though the websocket still looks open.
  setInterval(updateConnection, 250);
});

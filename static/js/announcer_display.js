// Copyright 2014 Team 254. All Rights Reserved.
// Author: pat@patfairbank.com (Patrick Fairbank)
//
// Client-side logic for the announcer display.
//
// The teams and the final results are rendered by the server and fetched when they change. The clock and the live
// scores are drawn here, from the game view and the generic messages; see game_view.js and display_shared.js, which
// must be loaded first.

// pageText reads the text of a part of the page fetched from the server, refusing an error or a login page (after a
// session ends) so that what is on screen is kept instead.
const pageText = function (response) {
  if (!response.ok || response.redirected) {
    return Promise.reject(new Error(response.redirected ? "a login is needed" : response.status + " " + response.statusText));
  }
  return response.text();
};

var websocket;
let isFirstScorePosted = true;

// The last message of each kind, kept so that the display can be drawn again when the game arrives or changes.
let lastMatchTime = null;
let lastRealtimeScore = null;

// Handles a websocket message to hide the score dialog once the next match is being introduced.
var handleAudienceDisplayMode = function (targetScreen) {
  // Hide the final results so that they aren't blocking the current teams when the announcer needs them most.
  if (targetScreen === "intro" || targetScreen === "match") {
    $("#matchResult").modal("hide");
  }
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

// Handles a websocket message to update the teams for the current match.
var handleMatchLoad = function (data) {
  $("#matchName").text(data.Match.LongName);

  const teams = $("#teams");
  teams.empty();

  fetch("/displays/announcer/match_load")
    .then(pageText)
    .then(html => teams.html(html))
    .catch(error => console.error("Could not load /displays/announcer/match_load:", error));
};

// Handles a websocket message to update the match time countdown.
var handleMatchTime = function (data) {
  lastMatchTime = data;
  const clock = DisplayShared.clock(data);
  if (clock === null) {
    return;
  }
  $("#matchState").text(clock.stateLabel);
  $("#matchTime").text(clock.countdownSec);
};

// Handles a websocket message to update the match score. The first alliance of the game is in the box on the left.
var handleRealtimeScore = function (data) {
  lastRealtimeScore = data;
  if (!GameView.isReady()) {
    return;
  }
  $("#redScore").text(DisplayShared.scoreText(data, GameView.allianceIdForSlot("red")));
  $("#blueScore").text(DisplayShared.scoreText(data, GameView.allianceIdForSlot("blue")));
};

// Handles a websocket message to populate the final score data.
var handleScorePosted = function (data) {
  if (isFirstScorePosted) {
    // Don't show the final score dialog when the page is first loaded.
    isFirstScorePosted = false;
    return;
  }

  const matchResult = document.getElementById("matchResult");
  fetch("/displays/announcer/score_posted")
    .then(pageText)
    .then(html => {
      matchResult.innerHTML = html;
      const modal = new bootstrap.Modal(matchResult);
      modal.show();

      // Activate tooltips above the foul listings.
      const tooltipTriggerList = document.querySelectorAll("[data-bs-toggle=tooltip]");
      const tooltipList = [...tooltipTriggerList].map(element => new bootstrap.Tooltip(element));
    })
    .catch(error => console.error("Could not load /displays/announcer/score_posted:", error));
};

$(function () {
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
  websocket = new CheesyWebsocket("/displays/announcer/websocket", {
    audienceDisplayMode: function (event) {
      handleAudienceDisplayMode(event.data);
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
    scorePosted: function (event) {
      handleScorePosted(event.data);
    }
  });

  // Make the score blink.
  setInterval(function () {
    var blinkOn = $("#savedMatchResult").attr("data-blink") === "true";
    $("#savedMatchResult").attr("data-blink", !blinkOn);
  }, 500);
});

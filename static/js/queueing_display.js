// Copyright 2018 Team 254. All Rights Reserved.
// Author: pat@patfairbank.com (Patrick Fairbank)
//
// Client-side logic for the queueing display.

// pageText reads the text of a part of the page fetched from the server, refusing an error or a login page (after a
// session ends) so that what is on screen is kept instead.
const pageText = function (response) {
  if (!response.ok || response.redirected) {
    return Promise.reject(new Error(response.redirected ? "a login is needed" : response.status + " " + response.statusText));
  }
  return response.text();
};

var websocket;

// The last matchTime message, kept so that the clock can be drawn again when the game arrives or changes and when the
// list of matches is replaced.
var lastMatchTime = null;

// How many waiting teams the practice queue panel lists before it says how many more there are.
const maxPracticeQueueShown = 10;

// Whether the practice queue panel is shown: with a practice match or only the test match on the field.
var showPracticeQueue = false;

// Fills the practice queue panel with the teams waiting, a line between the teams of each match it would make.
var handlePracticeQueue = function (data) {
  const entries = $("#practiceQueueEntries").empty();
  data.Entries.slice(0, maxPracticeQueueShown).forEach(function (entry, index) {
    const item = $("<li>").text(entry.TeamId);
    if (entry.Note) {
      item.append($("<span class='note'>").text(entry.Note));
    }
    if (index > 0 && data.MatchSize && index % data.MatchSize === 0) {
      item.addClass("match-break");
    }
    entries.append(item);
  });
  const more = data.Entries.length - maxPracticeQueueShown;
  $("#practiceQueueMore").text(
    data.Entries.length === 0 ? "Nobody yet." : more > 0 ? `and ${more} more` : ""
  );
};

// Handles a websocket message to update the teams for the current match.
var handleMatchLoad = function (data) {
  showPracticeQueue = data.Match.Type <= 1; // Test or practice.
  $("#practiceQueue").toggle(showPracticeQueue);
  refreshMatches();
};

// Fetches the list of upcoming matches again.
var refreshMatches = function () {
  fetch("/displays/queueing/match_load")
    .then(pageText)
    .then(html => {
      $("#matches").html(html);
      if (lastMatchTime !== null) {
        // The clock of the match on the field is part of the list that was just replaced.
        handleMatchTime(lastMatchTime);
      }
    })
    .catch(error => console.error("Could not load /displays/queueing/match_load:", error));
};

// Handles a websocket message to update the match time countdown.
var handleMatchTime = function (data) {
  lastMatchTime = data;
  var clock = DisplayShared.clock(data);
  if (clock === null) {
    return;
  }
  $("#matchState").text(clock.stateLabel);
  $("#matchTime").text(clock.countdown);
};

// Handles a websocket message to update the event status message.
var handleEventStatus = function (data) {
  $("#earlyLateMessage").text(data.EarlyLateMessage);
};

$(function () {
  $("#practiceQueueUrl").text(PracticeQueue.joinUrl());
  PracticeQueue.drawJoinQr("#practiceQueueQr", 4);

  // Draw the clock again when the game arrives or changes.
  GameView.onChange(function () {
    if (lastMatchTime !== null) {
      handleMatchTime(lastMatchTime);
    }
  });

  // Set up the websocket back to the server.
  websocket = new CheesyWebsocket("/displays/queueing/websocket", {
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
    practiceQueue: function (event) {
      handlePracticeQueue(event.data);
      // A match made from the queue joins the list of upcoming matches.
      refreshMatches();
    },
  });
});

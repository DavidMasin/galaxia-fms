// Copyright 2022 Team 254. All Rights Reserved.
// Author: pat@patfairbank.com (Patrick Fairbank)
//
// Client-side methods for the bracket display.

// pageText reads the text of a part of the page fetched from the server, refusing an error or a login page (after a
// session ends) so that what is on screen is kept instead.
const pageText = function (response) {
  if (!response.ok || response.redirected) {
    return Promise.reject(new Error(response.redirected ? "a login is needed" : response.status + " " + response.statusText));
  }
  return response.text();
};

var websocket;

// Handles a websocket message to load a new match.
const handleMatchLoad = function (data) {
  fetch("/api/bracket/svg?activeMatch=current")
    .then(pageText)
    .then(svg => $("#bracket").html(svg))
    .catch(error => console.error("Could not load /api/bracket/svg?activeMatch=current:", error));
};

$(function () {
  // Set up the websocket back to the server.
  websocket = new CheesyWebsocket("/displays/bracket/websocket", {
    matchLoad: function (event) {
      handleMatchLoad(event.data);
    },
  });
});

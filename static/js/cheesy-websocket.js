// Copyright 2014 Team 254. All Rights Reserved.
// Author: pat@patfairbank.com (Patrick Fairbank)
//
// Shared code for initiating websocket connections back to the server for full-duplex communication.

var CheesyWebsocket = function (path, events, connectionEvents) {
  var that = this;
  var protocol = "ws://";
  if (window.location.protocol === "https:") {
    protocol = "wss://";
  }
  var url = protocol + window.location.hostname;
  if (window.location.port !== "") {
    url += ":" + window.location.port;
  }
  url += path;

  // Append the page's query string to the websocket URL.
  url += window.location.search;

  // Insert a default error-handling event if a custom one doesn't already exist.
  if (!events.hasOwnProperty("error")) {
    events.error = function (event) {
      // Data is just an error string.
      console.log(event.data);
      alert(event.data);
    };
  }

  // Parse the display parameters that will be present in the query string if this is a display.
  var displayId = new URLSearchParams(window.location.search).get("displayId");

  // Insert an event to allow the server to force-reload the client for any display.
  events.reload = function (event) {
    if (event.data === null || event.data === displayId) {
      location.reload();
    }
  };

  // Insert an event to allow reconfiguration if this is a display.
  if (!events.hasOwnProperty("displayConfiguration")) {
    events.displayConfiguration = function (event) {
      var newUrl = event.data;

      // Reload the display if the configuration has changed.
      if (newUrl !== window.location.pathname + window.location.search) {
        window.location = newUrl;
      }
    };
  }

  // An operator's page (not a display, and not a page that shows the connection itself) says when it has lost the
  // server, since anything pressed meanwhile is not sent. The banner waits a moment, so leaving the page or a quick
  // reconnect does not flash it.
  var warnWhenLost = !displayId && !(connectionEvents && connectionEvents.close);
  var lostTimer = null;
  var showLost = function (lost) {
    if (!warnWhenLost) {
      return;
    }
    clearTimeout(lostTimer);
    var banner = document.getElementById("websocketLost");
    if (!lost) {
      if (banner) {
        banner.remove();
      }
      return;
    }
    lostTimer = setTimeout(function () {
      if (document.getElementById("websocketLost")) {
        return;
      }
      banner = document.createElement("div");
      banner.id = "websocketLost";
      banner.setAttribute("role", "alert");
      banner.style.cssText = "position:fixed;top:0;left:0;right:0;z-index:2000;padding:8px 12px;text-align:center;" +
        "font-weight:bold;background:#b02a37;color:#fff;";
      banner.textContent = "Lost the connection to Galaxia; reconnecting. Nothing pressed on this page is sent " +
        "until this goes away.";
      document.body.appendChild(banner);
      askWhetherSignedOut();
    }, 1500);
  };

  // A connection that is refused looks to the page like one that is lost. If the server answers that nobody is signed in
  // here any more, waiting does not help, so the banner says what does.
  var askWhetherSignedOut = function () {
    fetch("/api/v1/auth", {cache: "no-store"}).then(function (response) {
      return response.json();
    }).then(function (auth) {
      var banner = document.getElementById("websocketLost");
      if (!banner || !auth.required || auth.identity) {
        return;
      }
      banner.textContent = "You are signed out, so nothing pressed on this page is sent. ";
      var link = document.createElement("a");
      link.href = "/login?redirect=" + encodeURIComponent(window.location.pathname + window.location.search);
      link.style.color = "inherit";
      link.textContent = "Sign in again";
      banner.appendChild(link);
    }).catch(function () {
      // The server does not answer at all; the banner says so already, and it is asked again with the next try.
    });
  };

  this.connect = function () {
    this.websocket = $.websocket(url, {
      open: function () {
        console.log("Websocket connected to the server at " + url + ".")
        showLost(false);
        if (connectionEvents && connectionEvents.open) {
          connectionEvents.open();
        }
      },
      close: function () {
        console.log("Websocket lost connection to the server. Reconnecting in 3 seconds...");
        showLost(true);
        if (document.getElementById("websocketLost")) {
          askWhetherSignedOut();
        }
        if (connectionEvents && connectionEvents.close) {
          connectionEvents.close();
        }
        setTimeout(that.connect, 3000);
      },
      events: events
    });
  };

  this.send = function (type, data) {
    if (this.websocket.readyState !== WebSocket.OPEN) {
      // A browser drops what is sent on a closed connection without a word; say so instead.
      console.log("Not sent, the connection to the server is down: " + type);
      showLost(true);
      return;
    }
    this.websocket.send(type, data);
  };

  this.connect();
};

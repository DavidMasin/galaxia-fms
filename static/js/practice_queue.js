// Shared browser code for the practice queue: the join page teams open from a phone, the operator's page, and the
// waiting list on the queueing display. Each asks the server for the queue whenever it or the loaded match changes.

const PracticeQueue = {
  // The address a team opens to join the queue, from whichever address this page was reached at.
  joinUrl: function () {
    return window.location.origin + "/queue";
  },

  // Draws a QR code for the join page into the given element.
  drawJoinQr: function (element, cellSize) {
    const qr = qrcode(0, "M");
    qr.addData(PracticeQueue.joinUrl());
    qr.make();
    $(element).html(qr.createSvgTag({cellSize: cellSize || 4, margin: 2, scalable: true}));
  },

  // Fetches the queue and the practice matches still to play, and hands them to the callback.
  load: function (callback) {
    fetch("/queue/state", {cache: "no-store"})
      .then(response => response.json())
      .then(callback)
      .catch(error => console.log("Could not load the practice queue: " + error));
  },

  // Calls the callback now and whenever the queue, the loaded match or the game changes.
  follow: function (callback) {
    const refresh = function () {
      PracticeQueue.load(callback);
    };
    new CheesyWebsocket("/queue/websocket", {
      game: function (event) {
        handleGame(event.data);
        refresh();
      },
      matchLoad: refresh,
      practiceQueue: refresh,
    });
    refresh();
  },

  // Returns the teams of a match as HTML, each alliance in its colour, separated by "vs".
  matchTeamsHtml: function (match) {
    return match.Alliances.map(function (teams, index) {
      const names = teams.filter(team => team > 0).join(", ") || "&ndash;";
      return `<span class="queue-alliance" style="color: var(--alliance-${index}-color)">${names}</span>`;
    }).join(" <span class=\"queue-vs\">vs</span> ");
  },

  // Says which match from the queue a waiting team is likely to be in, counting from the next one made.
  matchesAhead: function (index, matchSize) {
    if (!matchSize) {
      return "";
    }
    const matchNumber = Math.floor(index / matchSize) + 1;
    return matchNumber === 1 ? "next match from the queue" : `match ${matchNumber} from the queue`;
  },

  escape: function (text) {
    return $("<div>").text(text || "").html();
  },
};

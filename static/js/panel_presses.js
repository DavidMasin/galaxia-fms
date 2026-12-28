// The score presses of a scoring or referee panel that Galaxia has not confirmed yet. A tablet's Wi-Fi can drop in the
// middle of a match: what was pressed meanwhile is sent when the connection is back, if the match is still in the same
// phase, and otherwise named to the person who pressed it, since it would count for the wrong phase.
//
// Every press has a number, and Galaxia says which was the last to arrive, so none is counted twice.

const PanelPresses = {
  // How long after a press it is still sent without asking.
  maxAgeMs: 30000,
  // This page's name, so that Galaxia knows it again on another connection.
  page: Date.now().toString(36) + Math.random().toString(36).slice(2),

  // Returns the presses of one page. send(type, data) sends a command; now() is the time in milliseconds.
  create: function (send, now) {
    let lastNumber = 0;
    let waiting = [];
    let clock = "";

    const keyOf = function (matchId, state, phaseIndex) {
      return [matchId, state, phaseIndex].join("/");
    };
    const arrived = function (number) {
      waiting = waiting.filter(function (press) { return press.number > number; });
    };

    return {
      // Stores what the page knows of the match's clock.
      setClock: function (matchId, state, phaseIndex) {
        clock = keyOf(matchId, state, phaseIndex);
      },

      // Sends a press. text says what it is, for a person.
      press: function (type, data, text) {
        const press = {number: ++lastNumber, type: type, data: data, text: text, at: now(), clock: clock};
        waiting.push(press);
        return send(type, Object.assign({press: press.number}, data));
      },

      // Handles the message that a press arrived.
      arrived: arrived,

      count: function () {
        return waiting.length;
      },

      // Handles the message that comes first on every connection. Sends what did not arrive and can still be sent.
      // Returns how many were sent, and the texts of those that were not and are gone.
      resume: function (resumed) {
        arrived(resumed.LastPress);
        const clockNow = keyOf(resumed.MatchId, resumed.MatchState, resumed.PhaseIndex);
        // A timer that is started or stopped late has the wrong time.
        const late = waiting.filter(function (press) {
          return press.clock !== clockNow || now() - press.at > PanelPresses.maxAgeMs ||
            /^timer_/.test(press.data.op || "");
        });
        waiting = waiting.filter(function (press) { return !late.includes(press); });
        waiting.forEach(function (press) {
          send(press.type, Object.assign({press: press.number}, press.data));
        });
        return {sent: waiting.length, lost: late.map(function (press) { return press.text; })};
      },
    };
  },

  // Returns the texts as one line, with equal ones counted: "Red Fuel +1 (3 times), Blue Fuel +1".
  list: function (texts) {
    const counts = new Map();
    texts.forEach(function (text) { counts.set(text, (counts.get(text) || 0) + 1); });
    return Array.from(counts, function (entry) {
      return entry[1] === 1 ? entry[0] : entry[0] + " (" + entry[1] + " times)";
    }).join(", ");
  },

  // Shows, until it is dismissed, which presses did not count.
  showLost: function (texts) {
    if (texts.length === 0) {
      return;
    }
    let note = $("#pressesLost");
    if (note.length === 0) {
      note = $("<div id='pressesLost' role='alert'></div>").prependTo("body");
      $("<span></span>").appendTo(note);
      $("<button type='button'>OK</button>").on("click", function () { note.remove(); }).appendTo(note);
    }
    const all = (note.data("texts") || []).concat(texts);
    note.data("texts", all);
    note.children("span").text("Not counted, as the connection was gone and the match went on: " +
      PanelPresses.list(all) + ". Enter it again if it should count.");
  },

  // Returns the words of the banner over a page that has lost its connection.
  bannerText: function (count) {
    return "Lost the connection to Galaxia; reconnecting. " + (count === 0 ?
      "Score presses are kept meanwhile and nothing else is sent." :
      count + (count === 1 ? " score press is" : " score presses are") + " kept until it is back.");
  },
};

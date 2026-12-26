// The home page: the match on the field, live, and the matches after it. It only shows; nothing here controls a match.

const HOME_REFRESH_MS = 2000;
const HOME_NEXT_MATCHES = 5;
const homeStateTexts = {
  PRE_MATCH: "Waiting to start",
  COUNTDOWN: "Starting",
  IN_MATCH: "Match running",
  POST_MATCH: "Match over, waiting for the score to be committed",
  TIMEOUT_ACTIVE: "Timeout",
  POST_TIMEOUT: "Timeout over",
};

let homeMatchLoad = null;
let homeMatchTime = null;
// The latest answer of /api/v1/match, or null when it cannot be read (a login is needed).
let homeLive = null;

// Returns how a robot is doing, in a word, and whether that is good, bad or neither.
const homeRobotState = function (robot) {
  if (!robot) {
    return {text: "", state: ""};
  }
  if (robot.stopped) {
    return {text: "Stopped", state: "bad"};
  }
  if (robot.bypassed) {
    return {text: "Bypassed", state: ""};
  }
  if (!robot.connected) {
    return {text: "Not connected", state: ""};
  }
  return {text: "Connected" + (robot.battery > 0 ? ", " + robot.battery.toFixed(1) + " V" : ""), state: "good"};
};

const renderHomeField = function () {
  if (homeMatchLoad === null || !GameView.isReady()) {
    return;
  }
  $("#homeMatch").text(homeMatchLoad.Match.LongName);
  $("#homeGame").text("Game: " + GameView.view.name);
  if (homeMatchTime !== null) {
    translateMatchTime(homeMatchTime, function (matchState, matchStateText, countdownSec, phase) {
      $("#homeState").text(homeStateTexts[matchState] + (phase === null ? "" : ": " + phase.name));
      $("#homeClock").text(countdownSec);
    });
  }
  const robots = {};
  (homeLive ? homeLive.robots || [] : []).forEach(function (robot) {
    robots[robot.station] = robot;
  });
  const scores = homeLive && homeLive.score ? homeLive.score.alliances || {} : {};
  const container = $("#homeAlliances").empty();
  // The second alliance is at the left, as on Match Play.
  GameView.alliances().map((alliance, index) => ({alliance, index})).reverse().forEach(function ({alliance, index}) {
    const box = $("<div class='home-alliance'></div>").attr("data-side", index);
    const list = $("<ul class='home-robots'></ul>").attr("aria-label", alliance.name).appendTo(box);
    // Stations are named R1 to R3 and B1 to B3 whatever the game calls its first and second alliance.
    ["1", "2", "3"].forEach(function (position) {
      const station = (index === 0 ? "R" : "B") + position;
      const team = homeMatchLoad.Teams[station];
      const state = homeRobotState(robots[station]);
      $("<li></li>").append($("<b></b>").text(team ? team.Id : "No team"),
        $("<span></span>").text(state.text).attr("data-state", state.state)).appendTo(list);
    });
    const score = scores[alliance.id];
    $("<div class='home-score'></div>").text(score ? GameView.formatNumber(score.score) : "–").appendTo(box);
    container.append(box);
  });
};

const loadHomeLive = function () {
  $.getJSON("/api/v1/match").done(function (match) {
    homeLive = match;
  }).fail(function () {
    homeLive = null;
  }).always(function () {
    renderHomeField();
    setTimeout(loadHomeLive, HOME_REFRESH_MS);
  });
};

// Lists the matches still to be played, of the type that is on the field, or of the first type that has any.
const loadHomeNext = function () {
  const types = ["practice", "qualification", "playoff"];
  Promise.all(types.map(type => $.getJSON("/api/v1/matches?type=" + type))).then(function (answers) {
    const current = homeMatchLoad === null ? 0 : homeMatchLoad.Match.Id;
    const waiting = answers.map(answer => answer.matches.filter(
      match => match.status === "scheduled" && match.id !== current));
    const played = homeMatchLoad === null ? 0 : homeMatchLoad.Match.Type;
    const list = played > 0 && waiting[played - 1].length > 0 ? waiting[played - 1] :
      waiting.find(matches => matches.length > 0) || [];
    const container = $("#homeNext").empty();
    if (list.length === 0) {
      container.append("No matches are waiting. Make them in ", $("<a href='/setup/schedule'></a>").text("the match schedule"),
        " or from ", $("<a href='/practice/queue'></a>").text("the practice queue"), ".");
      return;
    }
    const items = $("<ul class='home-next'></ul>").appendTo(container);
    list.slice(0, HOME_NEXT_MATCHES).forEach(function (match) {
      const teams = $("<div class='teams'></div>");
      GameView.alliances().forEach(function (alliance, index) {
        $("<div></div>").addClass(index === 0 ? "red-text" : "blue-text")
          .text((match.teams[alliance.id] || []).filter(team => team > 0).join("  ") || "No teams").appendTo(teams);
      });
      $("<li></li>").append($("<b></b>").text(match.shortName), teams,
        $("<time></time>").text(match.time ? moment(match.time).format("HH:mm") : "")).appendTo(items);
    });
  }).catch(function (response) {
    $("#homeNext").text(response && response.status === 401 ? "Log in to see the matches." :
      "The list of matches could not be loaded.");
  });
};

$(function () {
  GameView.onChange(function () {
    renderHomeField();
    loadHomeNext();
  });
  new CheesyWebsocket("/api/arena/websocket", {
    game: function (event) {
      handleGame(event.data);
    },
    matchLoad: function (event) {
      homeMatchLoad = event.data;
      renderHomeField();
      loadHomeNext();
    },
    matchTime: function (event) {
      homeMatchTime = event.data;
      renderHomeField();
    },
  });
  loadHomeLive();
});

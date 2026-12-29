// Copyright 2023 Team 254. All Rights Reserved.
// Author: pat@patfairbank.com (Patrick Fairbank)
//
// Client-side logic for the referee panel. The alliances, the foul types, the cards and the scoring elements a
// referee may change come from the active game (see game_view.js); nothing here names any of them.
//
// The panel is the head referee's unless its address says hr=false. A line referee's tablet only calls fouls,
// corrects its own, and says when it is done; the head referee's panel also sees who called each foul, reviews the
// score, gives cards and commits the match.

var websocket;
let foulsHashCode = 0;
let scoreIsReady = false;
let isPostMatch = false;
let isPlayoff = false;

const urlParams = new URLSearchParams(window.location.search);
const isHeadReferee = urlParams.get("hr") !== "false";
const nameStorageKey = "galaxia.refereeName";

// What the server has told us so far. Messages can arrive in any order, so each handler stores what it was given and
// the panel is drawn from whatever is there.
let lastMatchLoad = null;
let lastMatchTime = null;
let lastScore = null;
let lastScoreSeq = null;
let lastScoringStatus = null;
let lastArenaStatus = null;

// The controls for the scoring elements a referee may change, and the latest changes made to them.
let controls = [];
let changes = [];
const maxStoredChanges = 30;
const maxListedChanges = 4;
let changesSignature = "";
let messageTimer = null;

// Whether this line referee's tablet has said it is done with the match, and the foul ids already seen, so that a new
// one can be shown as new.
let saidDone = false;
let saidDoneBefore = false; // What the server remembers of it when the connection is back, until the match is told.
let seenFoulIds = null;

// The presses that Galaxia has not confirmed yet.
const presses = PanelPresses.create((type, data) => websocket.send(type, data), Date.now);

// Returns the team at a robot position of an alliance as the match load message describes it, or null.
const teamObjectAt = function (allianceId, robot) {
  if (lastMatchLoad === null) {
    return null;
  }
  return lastMatchLoad.Teams[ScoreControls.stationId(GameView.allianceIndex(allianceId), robot)] || null;
};

// Returns the team number at a robot position of an alliance, or 0 if the station is empty.
const teamAt = function (allianceId, robot) {
  const team = teamObjectAt(allianceId, robot);
  return team ? team.Id : 0;
};

// Returns the alliance's part of the latest score if it belongs to the game the panel was drawn from, or null.
const allianceScore = function (allianceId) {
  if (lastScore === null || !GameView.isReady() || lastScore.gameHash !== GameView.view.hash) {
    return null;
  }
  return lastScore.alliances[allianceId] || null;
};

const allianceState = function (allianceId) {
  const score = allianceScore(allianceId);
  return score ? score.state : null;
};

const getClock = function () {
  if (lastMatchTime === null) {
    return {state: "PRE_MATCH", phaseIndex: -1, phaseTimeSec: 0, matchTimeSec: 0};
  }
  return {
    state: matchStates[lastMatchTime.MatchState],
    phaseIndex: lastMatchTime.PhaseIndex,
    phaseTimeSec: lastMatchTime.PhaseTimeSec,
    matchTimeSec: lastMatchTime.MatchTimeSec,
  };
};

// Shows a message at the top of the panel for a few seconds. ok marks a confirmation rather than a refusal.
const showMessage = function (text, ok) {
  window.clearTimeout(messageTimer);
  $("#panelMessage").text(text).toggleClass("ok", ok === true).show();
  messageTimer = window.setTimeout(function () {
    $("#panelMessage").hide();
  }, ok === true ? 2000 : 5000);
};

// A short buzz, where the phone can, so that a referee watching the field knows the press counted.
const buzz = function () {
  if (navigator.vibrate) {
    navigator.vibrate(40);
  }
};

// Sends a foul of the given type against an alliance to the server to add it to the list.
const addFoul = function (allianceId, foulType) {
  const alliance = GameView.alliance(allianceId);
  const type = GameView.foulType(foulType);
  const text = `${type ? type.name : foulType}: ${alliance ? alliance.name : allianceId}`;
  buzz();
  if (presses.press("foul", {alliance: allianceId, type: foulType}, text)) {
    showMessage(text, true);
  } else {
    showMessage(text + ", kept until the connection is back");
  }
};

// Marks this moment in the cameras' film of the match, to look at it again later.
const markMoment = function () {
  if (websocket.send("mark")) {
    buzz();
    showMessage("Marked in the film", true);
  } else {
    showMessage("Not marked: there is no connection");
  }
};

// Changes the type, the robot or the rule of a foul. changed holds the properties to change.
const updateFoul = function (allianceId, foulId, changed) {
  const state = allianceState(allianceId);
  const foul = state === null ? null : (state.fouls || []).find(function (candidate) {
    return candidate.id === foulId;
  });
  if (!foul) {
    return;
  }
  const updated = {
    alliance: allianceId, update: foulId, type: foul.type, robot: foul.robot || 0, rule: foul.rule || "",
  };
  Object.assign(updated, changed);
  websocket.send("foul", updated);
};

// Removes the foul with the given id from the list.
const removeFoul = function (allianceId, foulId) {
  websocket.send("foul", {alliance: allianceId, remove: foulId});
};

// Tells the head referee that this line referee has called every foul of the match.
const sayDone = function () {
  saidDone = websocket.send("done");
  if (saidDone) {
    buzz();
  }
  renderDone();
};

// Asks the line referee for the name the head referee sees beside their fouls.
const askName = function () {
  const choices = $("#nameChoices").empty();
  if (GameView.isReady()) {
    GameView.alliances().forEach(function (alliance) {
      const side = alliance.name + " side";
      choices.append($("<button type='button'></button>").text(side).on("click", function () { setName(side); }));
    });
  }
  $("#nameInput").val(urlParams.get("name") || "");
  // Through Bootstrap itself: its jQuery plugin may not be there yet when the page has just loaded.
  bootstrap.Modal.getOrCreateInstance(document.getElementById("nameDialog")).show();
};

// Keeps the line referee's name in the address, which the server reads, and on this tablet for next time.
const setName = function (name) {
  name = (name || "").trim().replace(/\s+/g, " ").slice(0, 30);
  if (name === "") {
    $("#nameInput").focus();
    return;
  }
  try {
    window.localStorage.setItem(nameStorageKey, name);
  } catch (e) {
    // Without storage the name is asked for again next time.
  }
  if (name === urlParams.get("name")) {
    bootstrap.Modal.getOrCreateInstance(document.getElementById("nameDialog")).hide();
    return;
  }
  urlParams.set("name", name);
  // The connection names the referee when it opens, so a new name needs a new one.
  window.location.replace(window.location.pathname + "?" + urlParams.toString());
};

// Returns the card to ask for when a team's card button is pressed: the cards of the game are stepped through in
// the order the game lists them, and after the last one the card is cleared. It follows the two rules the server
// applies. A card that names a second_becomes card turns into that card for a team that carries a card from an
// earlier match or already holds the same card, so asking for it is how the second card is reached. A card that
// disqualifies cannot be a team's first card, so it is skipped for a team that has none.
const nextCard = function (current, carried) {
  const cards = GameView.view.cards;
  const start = cards.findIndex(function (card) {
    return card.id === current;
  });
  for (let i = start + 1; i < cards.length; i++) {
    const card = cards[i];
    const becomesSecond = Boolean(card.secondBecomes) && (carried || current === card.id);
    if ((becomesSecond ? card.secondBecomes : card.id) === current) {
      continue;
    }
    if (!becomesSecond && card.disqualifies && current === "" && !carried) {
      continue;
    }
    return card.id;
  }
  return "";
};

// Handles a press of a team's or a playoff alliance's button: after the match it steps through the cards, and
// before and during it the button of a station bypasses or disables the robot there.
const pressCardButton = function (cardButton) {
  const button = $(cardButton);
  if (isPostMatch) {
    const card = nextCard(button.attr("data-card") || "", button.attr("data-carried") === "true");
    websocket.send(
      "card", {alliance: button.attr("data-alliance"), robot: parseInt(button.attr("data-position")), card: card}
    );
    return;
  }
  if (!button.hasClass("station-card")) {
    return;
  }

  // Toggle bypass.
  const isDisabled = button.hasClass("bypassed-status");
  const team = button.attr("data-team");
  $("#confirmBypassTitle").text(`${isDisabled ? "Enable" : "Disable"} ${team}?`);
  $("#confirmBypassAction").text(isDisabled ? "Enable" : "Disable");
  $("#confirmBypass").attr("data-station", button.attr("data-station"));

  if (team === "0") {
    toggleBypass();
  } else {
    $("#confirmBypass").modal("show");
  }
};

const toggleBypass = function () {
  const station = $("#confirmBypass").attr("data-station");
  websocket.send("toggleBypass", station);
};

// Sends a websocket message to signal to the volunteers that they may enter the field.
var signalVolunteers = function () {
  websocket.send("signalVolunteers");
};

// Sends a websocket message to signal to the teams that they may enter the field.
var signalReset = function () {
  websocket.send("signalReset");
};

// Returns what the head referee is still waiting for before committing: scoring panels that have not committed and
// line referees who have not said they are done.
const waitingFor = function () {
  return CommitCheck.waitingFor(lastScoringStatus, lastMatchLoad === null ? null : lastMatchLoad.Match.Type);
};

// Shows a confirmation if anyone is not done yet, and otherwise commits and posts straight away.
var confirmCommit = function () {
  if (!isPostMatch) {
    return;
  }
  const waiting = waitingFor();
  if (waiting.length === 0) {
    commitAndPost();
    return;
  }
  const list = $("#confirmCommitWaiting").empty();
  waiting.forEach(function (text) {
    list.append($("<li></li>").text(text));
  });
  $("#confirmCommit").modal("show");
};

// Commits the score and posts results to the audience.
var commitAndPost = function () {
  websocket.send("commitAndPost");
};

// Returns the alliances in the order the panel lays them out: the far side of the field first, as a referee facing
// the field sees it.
const panelAlliances = function () {
  return GameView.alliances().slice().reverse();
};

// Builds everything that depends on the game: the card buttons, the foul buttons, the review and the scoring
// controls. Called when the game arrives or changes and when a match is loaded.
const rebuild = function () {
  if (!GameView.isReady()) {
    return;
  }
  const view = GameView.view;

  // One box of card buttons per alliance: a button for the alliance as a whole, which is used in the playoffs,
  // and one for each station.
  const cardsContainer = $("#allianceCards").empty();
  panelAlliances().forEach(function (alliance) {
    const index = GameView.allianceIndex(alliance.id);
    const box = $("<div class='alliance-cards'></div>").attr("data-alliance-index", index).appendTo(cardsContainer);
    const allianceButton = $("<button type='button' class='team-card playoff-alliance-card'></button>")
      .attr("data-alliance", alliance.id).attr("data-position", 0);
    allianceButton.on("click", function () { pressCardButton(this); });
    box.append(allianceButton);
    for (let position = 1; position <= view.allianceSize; position++) {
      const stationButton = $("<button type='button' class='team-card station-card'></button>")
        .attr("data-alliance", alliance.id).attr("data-position", position)
        .attr("data-station", ScoreControls.stationId(index, position));
      stationButton.on("click", function () { pressCardButton(this); });
      box.append(stationButton);
    }
  });

  // One column of foul buttons per alliance, one button per type of foul.
  const foulButtons = $("#foulButtons").empty();
  panelAlliances().forEach(function (alliance) {
    const column = $("<div class='foul-column'></div>").attr("data-alliance-index", GameView.allianceIndex(alliance.id))
      .appendTo(foulButtons);
    column.append($("<div class='foul-column-title'></div>").text(alliance.name));
    view.foulTypes.forEach(function (foulType) {
      const button = $("<button type='button' class='foul-button'></button>").text(foulType.name)
        .attr("title", `${foulType.name} by ${alliance.name}`);
      button.on("click", function () { addFoul(alliance.id, foulType.id); });
      column.append(button);
    });
  });

  // One box per alliance for the review of the score.
  const review = $("#reviewAlliances").empty();
  panelAlliances().forEach(function (alliance) {
    review.append(
      $("<div class='review-alliance'></div>").attr("data-alliance-index", GameView.allianceIndex(alliance.id))
        .attr("data-alliance", alliance.id)
        .append($("<div class='review-name'></div>").text(alliance.name))
        .append($("<div class='review-score'>-</div>"))
        .append($("<ul class='review-rows'></ul>"))
    );
  });

  // The scoring elements a referee may change, for the field and then for each alliance.
  const elementsContainer = $("#refereeElements").empty();
  controls = [];
  if (isHeadReferee) {
    const refereeElements = view.elements.filter(function (element) {
      return !element.hidden && element.edit.includes("referee");
    }).sort(function (a, b) {
      return a.order - b.order;
    });
    const sendScore = function (command) {
      presses.press("score", command, ScoreControls.describeChange(command, teamAt));
    };
    const fieldElements = refereeElements.filter(function (element) { return element.scope === "field"; });
    const allianceElements = refereeElements.filter(function (element) { return element.scope !== "field"; });
    if (fieldElements.length > 0) {
      controls = controls.concat(
        ScoreControls.buildSection(elementsContainer, {allianceId: "", elements: fieldElements}, teamAt, sendScore)
      );
    }
    if (allianceElements.length > 0) {
      panelAlliances().forEach(function (alliance) {
        controls = controls.concat(ScoreControls.buildSection(
          elementsContainer, {allianceId: alliance.id, elements: allianceElements}, teamAt, sendScore
        ));
      });
    }
  }

  foulsHashCode = 0;
  refresh();
};

// Brings the whole panel up to date with what the server has sent.
const refresh = function () {
  if (!GameView.isReady()) {
    return;
  }
  const clock = getClock();
  isPostMatch = clock.state === "POST_MATCH";
  isPlayoff = lastMatchLoad !== null && lastMatchLoad.Match.Type === matchTypePlayoff;

  // A foul can be called from the start of the match until it is committed.
  $(".foul-button").prop("disabled", clock.state === "PRE_MATCH" || clock.state === "COUNTDOWN");
  $("#markButton").prop("disabled", clock.state !== "IN_MATCH");

  let title = "Cards";
  if (!isPostMatch) {
    title = clock.state === "PRE_MATCH" ? "Bypass" : "Disable";
  }
  $("#teamTitle").text(title);
  $(".control-button").attr("data-enabled", isPostMatch);
  $(".playoff-alliance-card").toggle(isPlayoff && isPostMatch);
  $(".station-card").toggle(!isPlayoff || !isPostMatch);

  // Card buttons.
  GameView.alliances().forEach(function (alliance, index) {
    const state = allianceState(alliance.id);
    const cards = state === null ? {} : state.cards || {};
    let allianceCard = "";
    for (let position = 1; position <= GameView.view.allianceSize; position++) {
      const team = teamObjectAt(alliance.id, position);
      const station = ScoreControls.stationId(index, position);
      const card = cards[position] || "";
      allianceCard = allianceCard || card;
      const stationStatus = lastArenaStatus === null ? null : lastArenaStatus.AllianceStations[station];
      const button = $(`.station-card[data-station="${station}"]`);
      button.text(team ? team.Id : "-").attr("data-team", team ? team.Id : 0);
      button.attr("data-carried", team !== null && !isPlayoff && team.YellowCard === true);
      button.toggleClass("bypassed-status", Boolean(stationStatus && stationStatus.Bypass) && !isPostMatch);
      setCardAppearance(button, card);
    }
    const allianceButton = $(`.playoff-alliance-card[data-alliance="${alliance.id}"]`);
    if (lastMatchLoad !== null) {
      const match = lastMatchLoad.Match;
      allianceButton.text("Alliance " + [match.PlayoffRedAlliance, match.PlayoffBlueAlliance][index]);
      const carried = [lastMatchLoad.PlayoffRedAllianceYellowCard, lastMatchLoad.PlayoffBlueAllianceYellowCard][index];
      allianceButton.attr("data-carried", carried === true);
      if (isPlayoff) {
        $(`.station-card[data-alliance="${alliance.id}"]`).attr("data-carried", carried === true);
      }
    }
    setCardAppearance(allianceButton, allianceCard);
  });

  // Fetch the foul list again if any foul changed.
  const fouls = GameView.alliances().map(function (alliance) {
    const state = allianceState(alliance.id);
    return state === null ? [] : state.fouls || [];
  });
  const newFoulsHashCode = hashObject([fouls, lastMatchLoad === null ? null : lastMatchLoad.Teams]);
  if (newFoulsHashCode !== foulsHashCode) {
    foulsHashCode = newFoulsHashCode;
    const count = fouls.reduce(function (total, list) { return total + list.length; }, 0);
    $("#foulCount").text(count > 0 ? `(${count})` : "");
    fetch("/panels/referee/foul_list" + window.location.search)
      .then(response => response.text())
      .then(function (html) {
        $("#foulList").html(html);
        markNewFouls();
      });
  }

  // Scoring controls.
  controls.forEach(function (entry) {
    const score = lastScore !== null && lastScore.gameHash === GameView.view.hash ? lastScore : null;
    const raw = ScoreControls.rawValue(score, entry.element, entry.allianceId, entry.robot);
    entry.control.update(raw, score !== null && ScoreControls.editable(entry.element, "referee", clock), clock);
  });
  renderReview();
  renderChanges();
  renderScoringStatus();
  renderDone();
};

// Briefly outlines the fouls that were not in the list last time it was drawn, so that a referee sees where the
// foul they just called went.
const markNewFouls = function () {
  const ids = $("#foulList .foul").map(function () { return $(this).attr("data-foul-id"); }).get();
  if (seenFoulIds !== null) {
    ids.forEach(function (id) {
      if (!seenFoulIds.has(id)) {
        $(`#foulList .foul[data-foul-id="${id}"]`).addClass("new");
      }
    });
  }
  seenFoulIds = new Set(ids);
};

// Shows each alliance's score as it stands, with its breakdown and the points it gets from the other alliances'
// fouls, for the head referee to check before committing.
const renderReview = function () {
  if (!isHeadReferee) {
    return;
  }
  GameView.alliances().forEach(function (alliance) {
    const box = $(`.review-alliance[data-alliance="${alliance.id}"]`);
    const score = allianceScore(alliance.id);
    if (score === null) {
      box.find(".review-score").text("-");
      box.find(".review-rows").empty();
      return;
    }
    box.find(".review-score").text(formatPoints(score.score));
    const rows = box.find(".review-rows").empty();
    (score.breakdown || []).forEach(function (row) {
      rows.append($("<li></li>").append($("<span></span>").text(row.name))
        .append($("<span></span>").text(formatPoints(row.value))));
    });
    const fouls = (score.state && score.state.fouls) || [];
    const byType = {};
    fouls.forEach(function (foul) {
      byType[foul.type] = (byType[foul.type] || 0) + 1;
    });
    const called = Object.keys(byType).map(function (typeId) {
      const type = GameView.foulType(typeId);
      return `${byType[typeId]} ${type ? type.name : typeId}`;
    });
    rows.append($("<li class='review-fouls'></li>")
      .append($("<span></span>").text(called.length > 0 ? "Called: " + called.join(", ") : "No fouls called"))
      .append($("<span></span>")));
    const cards = Object.entries((score.state && score.state.cards) || {}).filter(function (entry) {
      return entry[1];
    }).map(function (entry) {
      const card = GameView.card(entry[1]);
      const team = teamAt(alliance.id, parseInt(entry[0]));
      return `${team || "#" + entry[0]} ${card ? card.name : entry[1]}`;
    });
    if (cards.length > 0) {
      rows.append($("<li></li>").append($("<span></span>").text("Cards: " + cards.join(", "))).append("<span></span>"));
    }
  });
};

const formatPoints = function (points) {
  return Number.isInteger(points) ? String(points) : points.toFixed(1);
};

// Shows a card on a team's button: the button takes the colour the game gives the card.
const setCardAppearance = function (button, cardId) {
  const card = GameView.card(cardId);
  button.attr("data-card", cardId);
  button.css("background-color", card === null ? "" : card.color);
  button.attr("title", card === null ? "" : card.name);
};

// Lists the latest changes to the scoring elements shown here, newest first, each with a button to undo it.
const renderChanges = function () {
  if (!GameView.isReady() || !isHeadReferee) {
    return;
  }
  const clock = getClock();
  const canUndo = clock.state === "IN_MATCH" || clock.state === "POST_MATCH";
  const listed = changes.filter(function (entry) {
    return controls.some(function (control) {
      return control.element.id === entry.change.element;
    });
  }).slice(-maxListedChanges).reverse();

  // The list is only drawn again when it would look different, so that a button is never replaced under a finger.
  const signature = JSON.stringify([canUndo, GameView.view.hash, listed.map(function (entry) {
    return [entry.change.seq, entry.undone];
  })]);
  if (signature === changesSignature) {
    return;
  }
  changesSignature = signature;
  const list = $("#changes").empty();
  listed.forEach(function (entry) {
    const item = $("<li class='change'></li>").attr("data-undone", entry.undone);
    item.append($("<span class='change-text'></span>").text(ScoreControls.describeChange(entry.change, teamAt)));
    if (entry.undone) {
      item.append($("<span class='change-undone'>undone</span>"));
    } else {
      const button = $("<button type='button' class='change-undo'>Undo</button>").prop("disabled", !canUndo);
      button.on("click", function () {
        websocket.send("undo", {seq: entry.change.seq});
      });
      item.append(button);
    }
    list.append(item);
  });
};

// Shows which scoring panels have committed and how many line referees are done, one badge each.
const renderScoringStatus = function () {
  const data = lastScoringStatus;
  if (data === null || !GameView.isReady() || !isHeadReferee) {
    return;
  }
  const container = $("#readiness").empty();
  ScoreControls.panels(GameView.view).forEach(function (panel) {
    const status = data.PositionStatuses[panel.id];
    if (!status) {
      return;
    }
    container.append(
      $("<div class='scoring-status'></div>").text(`${panel.name} ${status.NumPanelsReady}/${status.NumPanels}`)
        .attr("data-present", status.NumPanels > 0).attr("data-ready", status.Ready)
    );
  });
  const lineReferees = data.LineReferees;
  if (lineReferees) {
    container.append(
      $("<div class='scoring-status'></div>")
        .text(`Line referees ${lineReferees.NumPanelsReady}/${lineReferees.NumPanels} done`)
        .attr("data-present", lineReferees.NumPanels > 0).attr("data-ready", lineReferees.Ready)
    );
  }

  scoreIsReady = waitingFor().length === 0;
  if (data.RefereeScoreReady) {
    $("#commitButton").attr("data-enabled", false);
  }

  // Make the button visually distinct if not everyone is done. The head referee can still press it, and is asked
  // to confirm.
  $("#commitButton").toggleClass("waiting", !scoreIsReady);
};

// Shows a line referee whether they can say they are done, and whether they have.
const renderDone = function () {
  if (isHeadReferee) {
    return;
  }
  const button = $("#doneButton");
  button.prop("disabled", !isPostMatch);
  button.attr("data-done", isPostMatch && saidDone);
  if (!isPostMatch) {
    button.text("Done calling fouls");
    $("#doneStatus").text("Say you are done once the match is over, so the head referee knows every foul is in.");
  } else if (saidDone) {
    button.text("Done ✓");
    $("#doneStatus").text("The head referee can see you are done. Calling or changing a foul takes that back.");
  } else {
    button.text("Done calling fouls");
    $("#doneStatus").text("The match is over. Press this once every foul you saw is in.");
  }
};

// Handles a websocket message to update the teams for the current match.
var handleMatchLoad = function (data) {
  lastMatchLoad = data;
  saidDone = saidDoneBefore;
  saidDoneBefore = false;
  seenFoulIds = null;
  $("#matchName").text(data.Match.LongName);
  rebuild();
};

// Handles a websocket message to update the match status.
const handleMatchTime = function (data) {
  lastMatchTime = data;
  presses.setClock(lastMatchLoad === null ? 0 : lastMatchLoad.Match.Id, data.MatchState, data.PhaseIndex);
  translateMatchTime(data, function (matchState, matchStateText, countdownSec, phase) {
    $("#matchState").text(matchStateText);
    $("#phaseName").text(phase === null ? "" : phase.name);
    $("#matchTime").text(matchState === "IN_MATCH" || matchState === "TIMEOUT_ACTIVE" ?
      getCountdownString(countdownSec) : "");
  });
  refresh();
};

// Handles a websocket message to update the realtime scoring fields.
const handleRealtimeScore = function (data) {
  if (lastScoreSeq !== null && data.seq < lastScoreSeq) {
    // The sequence only starts over when a match is loaded, and its changes are then no longer there to undo.
    changes = changes.filter(function (entry) {
      return entry.change.seq <= data.seq;
    });
  }
  lastScoreSeq = data.seq;
  lastScore = data;
  refresh();
};

// Handles a websocket message about one score change: a new one, or one that was undone or brought back.
const handleScoreChange = function (data) {
  const existing = changes.find(function (entry) {
    return entry.change.seq === data.change.seq;
  });
  if (existing) {
    existing.undone = data.undone;
  } else {
    changes.push({change: data.change, undone: data.undone});
    changes.sort(function (a, b) {
      return a.change.seq - b.change.seq;
    });
    changes = changes.slice(-maxStoredChanges);
  }
  // A line referee who changes a foul after saying they were done is not done any more; the server says the same.
  if (!isHeadReferee && saidDone && data.change.element === "foul" && data.change.source &&
    data.change.source.name === urlParams.get("name")) {
    saidDone = false;
    renderDone();
  }
  renderChanges();
};

// Handles a websocket message to update the scoring commit status.
const handleScoringStatus = function (data) {
  lastScoringStatus = data;
  renderScoringStatus();
};

const handleArenaStatus = function (data) {
  lastArenaStatus = data;
  refresh();
};

// Produces a hash code of the given object for use in equality comparisons.
const hashObject = function (object) {
  const s = JSON.stringify(object);
  let h = 0;
  for (let i = 0; i < s.length; i++) {
    h = Math.imul(31, h) + s.charCodeAt(i) | 0;
  }
  return h;
};

// Handles the message that says, on every new connection, what of this page arrived before.
const handleResumed = function (data) {
  saidDoneBefore = data.Committed;
  const result = presses.resume(data);
  PanelPresses.showLost(result.lost);
  if (result.sent > 0) {
    showMessage("The connection is back. What was pressed meanwhile is sent now.");
  }
};

// Opens the connection to the server, which reads from the address whose panel this is.
const connect = function () {
  websocket = new CheesyWebsocket(`/panels/referee/websocket?page=${PanelPresses.page}`, {
    panelResumed: function (event) {
      handleResumed(event.data);
    },
    pressArrived: function (event) {
      presses.arrived(event.data);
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
    scoreChange: function (event) {
      handleScoreChange(event.data);
    },
    scoringStatus: function (event) {
      handleScoringStatus(event.data);
    },
    arenaStatus: function (event) {
      handleArenaStatus(event.data);
    },
    error: function (event) {
      // A refused call is something to read and carry on from, not something to stop for.
      showMessage(event.data);
    },
  }, {
    // While a match runs the clock comes every second.
    quietLimitSec: function () { return getClock().state === "IN_MATCH" ? 4 : Infinity; },
    lostText: function () { return PanelPresses.bannerText(presses.count()); },
  });
};

$(function () {
  $("body").addClass(isHeadReferee ? "head-referee" : "line-referee");
  $("#panelMessage").hide();

  // Draw the panel when the game arrives, and again whenever it changes.
  GameView.onChange(rebuild);

  if (isHeadReferee) {
    connect();
    return;
  }

  // A line referee's tablet is named so the head referee knows who called what. A name given before on this tablet is
  // used again.
  $("#nameInput").on("keydown", function (event) {
    if (event.key === "Enter") {
      setName($(this).val());
    }
  });
  let name = urlParams.get("name");
  if (!name) {
    try {
      name = window.localStorage.getItem(nameStorageKey);
    } catch (e) {
      name = null;
    }
    if (name) {
      urlParams.set("name", name);
      window.history.replaceState(null, "", window.location.pathname + "?" + urlParams.toString());
    }
  }
  $("#refereeName").text(name || "Line referee");
  connect();
  if (!name) {
    // The alliances are offered as names once the game has arrived.
    askName();
    GameView.onChange(function () {
      if ($("#nameDialog").hasClass("show")) {
        const typed = $("#nameInput").val();
        askName();
        $("#nameInput").val(typed);
      }
    });
  }
});

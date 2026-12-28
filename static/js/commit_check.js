// Who has not finished with the score of a match yet, for the pages that commit it: Match Play and the head referee's.

const CommitCheck = {
  // Returns the name the game gives a scoring panel; a game that lists none has one per alliance and one for the field.
  panelName: function (id) {
    const named = GameView.view.panels.find(function (panel) { return panel.id === id; }) || GameView.alliance(id);
    return named ? named.name : id === "field" ? "Field" : id;
  },

  // Returns a line for each scoring panel, and for the referees, that a commit would not wait for. In a test or practice
  // match only the tablets that are open count: often nobody scores one, and asking every time teaches people to press
  // on without reading. A qualification or playoff match also names the panels nobody has opened.
  // status is the scoringStatus message and matchType the type of the loaded match.
  waitingFor: function (status, matchType) {
    const waiting = [];
    if (status === null || !GameView.isReady()) {
      return waiting;
    }
    const official = matchType === matchTypeQualification || matchType === matchTypePlayoff;
    Object.keys(status.PositionStatuses).sort().forEach(function (id) {
      const position = status.PositionStatuses[id];
      if (position.Ready) {
        return;
      }
      if (position.NumPanels > 0) {
        waiting.push(position.NumPanels === 1 ? `${CommitCheck.panelName(id)}: not committed` :
          `${CommitCheck.panelName(id)}: ${position.NumPanelsReady} of ${position.NumPanels} committed`);
      } else if (official) {
        waiting.push(`${CommitCheck.panelName(id)}: no tablet open`);
      }
    });
    const lineReferees = status.LineReferees;
    if (lineReferees && !lineReferees.Ready) {
      waiting.push(`Line referees: ${lineReferees.NumPanelsReady} of ${lineReferees.NumPanels} done`);
    }
    return waiting;
  },

  // The same for Match Play, which also waits for the head referee: their commit is what ends the match.
  waitingForWithReferee: function (status, matchType) {
    const waiting = CommitCheck.waitingFor(status, matchType);
    const official = matchType === matchTypeQualification || matchType === matchTypePlayoff;
    if (status !== null && !status.RefereeScoreReady && (status.NumHeadReferees > 0 || official)) {
      waiting.push(status.NumHeadReferees > 0 ? "Head referee: has not committed" : "Head referee: no panel open");
    }
    return waiting;
  },
};

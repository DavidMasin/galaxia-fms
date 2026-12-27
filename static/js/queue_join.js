// The join page of the practice queue, opened on a team's phone.

// The team this phone put in line, so that its place can be picked out in the list.
let myTeam = null;
try {
  myTeam = parseInt(localStorage.getItem("practiceQueueTeam")) || null;
} catch (e) {
}

// What this phone leaves the line again with, as the server gave it: {id, key}.
let myEntry = null;
try {
  myEntry = JSON.parse(localStorage.getItem("practiceQueueEntry"));
} catch (e) {
}

const store = function (name, value) {
  try {
    localStorage.setItem(name, value);
  } catch (e) {
    // Without storage the page forgets the team when it is closed.
  }
};

// Says at the top where this phone's team plays, or how long it waits.
const renderMyPlace = function (state) {
  const matchIndex = state.Matches.findIndex(match => match.Alliances.some(teams => teams.includes(myTeam)));
  const entryIndex = state.Entries.findIndex(entry => entry.TeamId === myTeam);
  let text = "";
  let detail = "";
  if (myTeam && matchIndex >= 0) {
    const match = state.Matches[matchIndex];
    const side = match.Alliances.findIndex(teams => teams.includes(myTeam));
    const alliance = GameView.allianceAt(side);
    const station = `${alliance ? alliance.name : "Alliance " + (side + 1)} ${match.Alliances[side].indexOf(myTeam) + 1}`;
    const ahead = matchIndex - Math.max(state.Matches.findIndex(match => match.OnField), 0);
    text = match.OnField ? `Team ${myTeam}: you are on now` : `Team ${myTeam}: get ready`;
    detail = `${match.ShortName}, station ${station}` +
      (match.OnField ? "" : ahead <= 1 ? ", next on the field" : `, ${ahead} matches from now`);
  } else if (myTeam && entryIndex >= 0) {
    text = `Team ${myTeam}: number ${entryIndex + 1} in line`;
    detail = PracticeQueue.matchesAhead(entryIndex, state.MatchSize);
  }
  $("#myPlace").toggleClass("d-none", text === "");
  $("#myPlaceText").text(text);
  $("#myPlaceDetail").text(detail);
  $("#leave").toggleClass("d-none", !(myEntry && state.Entries.some(entry => entry.Id === myEntry.id)));
};

const render = function (state) {
  renderMyPlace(state);
  const matches = $("#matches").empty();
  if (state.Matches.length === 0) {
    matches.append(`<li class="list-group-item text-body-secondary">No practice matches made yet.</li>`);
  }
  state.Matches.forEach(function (match) {
    const mine = myTeam && match.Alliances.some(teams => teams.includes(myTeam));
    matches.append(
      `<li class="list-group-item${mine ? " queue-mine" : ""}">` +
      `<strong>${PracticeQueue.escape(match.ShortName)}</strong>` +
      `${match.OnField ? ` <span class="badge text-bg-success">On field</span>` : ""}` +
      `<div class="queue-teams">${PracticeQueue.matchTeamsHtml(match)}</div></li>`
    );
  });

  const entries = $("#entries").empty();
  if (state.Entries.length === 0) {
    entries.append(`<li class="list-group-item text-body-secondary">Nobody is waiting.</li>`);
  }
  state.Entries.forEach(function (entry, index) {
    const mine = entry.TeamId === myTeam;
    entries.append(
      `<li class="list-group-item${mine ? " queue-mine" : ""}">` +
      `<strong>${entry.TeamId}</strong>` +
      `${entry.Note ? ` <span class="text-body-secondary">${PracticeQueue.escape(entry.Note)}</span>` : ""}` +
      `<div class="small text-body-secondary">${PracticeQueue.matchesAhead(index, state.MatchSize)}</div></li>`
    );
  });
};

$(function () {
  if (myTeam) {
    $("#team").val(myTeam);
  }
  $("#joinForm").on("submit", function (event) {
    event.preventDefault();
    const message = $("#joinMessage").removeClass("text-success text-danger").text("");
    fetch("/queue/join", {method: "POST", body: new URLSearchParams(new FormData(this))})
      .then(response => response.json().then(body => ({ok: response.ok, body: body})))
      .then(function (result) {
        if (!result.ok) {
          message.addClass("text-danger").text(result.body.error || "Could not join the queue.");
          return;
        }
        myTeam = result.body.TeamId;
        myEntry = {id: result.body.Id, key: result.body.LeaveKey};
        store("practiceQueueTeam", String(myTeam));
        store("practiceQueueEntry", JSON.stringify(myEntry));
        $("#note").val("");
        message.addClass("text-success").text(`Team ${myTeam} is in line. Watch this page for your match.`);
        PracticeQueue.load(render);
      })
      .catch(() => message.addClass("text-danger").text("Could not reach the field computer."));
  });
  $("#leave").on("click", function () {
    const message = $("#joinMessage").removeClass("text-success text-danger").text("");
    fetch("/queue/leave", {method: "POST", body: new URLSearchParams(myEntry)})
      .then(response => response.json().then(body => ({ok: response.ok, body: body})))
      .then(function (result) {
        if (!result.ok) {
          message.addClass("text-danger").text(result.body.error || "Could not leave the line.");
          return;
        }
        message.addClass("text-success").text(`Team ${myTeam} is out of the line.`);
      })
      .catch(() => message.addClass("text-danger").text("Could not reach the field computer."));
  });
  PracticeQueue.follow(render);
});

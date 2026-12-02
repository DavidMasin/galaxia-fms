// The join page of the practice queue, opened on a team's phone.

// The team this phone put in line, so that its place can be picked out in the list.
let myTeam = null;
try {
  myTeam = parseInt(localStorage.getItem("practiceQueueTeam")) || null;
} catch (e) {
}

const render = function (state) {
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
        try {
          localStorage.setItem("practiceQueueTeam", String(myTeam));
        } catch (e) {
        }
        $("#note").val("");
        message.addClass("text-success").text(`Team ${myTeam} is in line. Watch this page for your match.`);
        PracticeQueue.load(render);
      })
      .catch(() => message.addClass("text-danger").text("Could not reach the field computer."));
  });
  PracticeQueue.follow(render);
});

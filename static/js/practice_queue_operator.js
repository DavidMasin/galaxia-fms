// The operator's page of the practice queue.

const post = function (url, data) {
  return fetch(url, {method: "POST", body: new URLSearchParams(data || {})})
    .then(response => response.json().then(body => ({ok: response.ok, body: body})));
};

const showMessage = function (element, result, success) {
  $(element)
    .removeClass("text-success text-danger")
    .addClass(result.ok ? "text-success" : "text-danger")
    .text(result.ok ? success || "" : result.body.error || "That did not work.");
};

const render = function (state) {
  $("#autoLoad").prop("checked", state.AutoLoad);
  $("#rejoin").prop("checked", state.Rejoin);
  $("#teamCount").val(state.MatchSize);
  const matches = $("#matches").empty();
  if (state.Matches.length === 0) {
    matches.append(`<li class="list-group-item text-body-secondary">None.</li>`);
  }
  state.Matches.forEach(function (match) {
    matches.append(
      `<li class="list-group-item"><strong>${PracticeQueue.escape(match.ShortName)}</strong>` +
      `${match.OnField ? ` <span class="badge text-bg-success">On field</span>` : ""}` +
      `<div class="queue-teams">${PracticeQueue.matchTeamsHtml(match)}</div></li>`
    );
  });

  const entries = $("#entries").empty();
  if (state.Entries.length === 0) {
    entries.append(`<tr><td colspan="5" class="text-body-secondary">Nobody is waiting.</td></tr>`);
  }
  state.Entries.forEach(function (entry, index) {
    const joined = new Date(entry.JoinedAt).toLocaleTimeString([], {hour: "numeric", minute: "2-digit"});
    // A line under the last team of each match the queue would make, so the next match's teams stand out.
    const lastOfMatch = state.MatchSize && (index + 1) % state.MatchSize === 0 && index + 1 < state.Entries.length;
    entries.append(
      `<tr${lastOfMatch ? ` class="border-bottom border-2 border-secondary"` : ""}>` +
      `<td>${index + 1}</td><td><strong>${entry.TeamId}</strong></td>` +
      `<td>${PracticeQueue.escape(entry.Note)}</td><td>${joined}</td>` +
      `<td class="text-end text-nowrap">` +
      `<button class="btn btn-sm btn-outline-secondary" data-id="${entry.Id}" data-action="up"` +
      `${index === 0 ? " disabled" : ""} title="Move up"><i class="bi-arrow-up"></i></button> ` +
      `<button class="btn btn-sm btn-outline-secondary" data-id="${entry.Id}" data-action="down"` +
      `${index === state.Entries.length - 1 ? " disabled" : ""} title="Move down"><i class="bi-arrow-down"></i>` +
      `</button> ` +
      `<button class="btn btn-sm btn-outline-danger" data-id="${entry.Id}" data-action="remove" title="Remove">` +
      `<i class="bi-x-lg"></i></button></td></tr>`
    );
  });
  $("#makeMatch").prop("disabled", state.Entries.length === 0);
};

$(function () {
  $("#joinUrl").attr("href", PracticeQueue.joinUrl()).text(PracticeQueue.joinUrl());
  PracticeQueue.drawJoinQr("#joinQr", 4);

  // The choices are the field's, not this browser's: a match that loads by itself is made with them too.
  $("#autoLoad, #rejoin, #teamCount").on("change", function () {
    post("/practice/queue/options", {
      auto: $("#autoLoad").prop("checked"), rejoin: $("#rejoin").prop("checked"), teams: $("#teamCount").val(),
    }).then(result => showMessage("#makeMessage", result));
  });

  $("#makeMatch").on("click", function () {
    post("/practice/queue/make_match", {teams: $("#teamCount").val(), rejoin: $("#rejoin").prop("checked")})
      .then(result => showMessage("#makeMessage", result, result.ok ? `Made ${result.body.ShortName}.` : ""));
  });

  $("#addForm").on("submit", function (event) {
    event.preventDefault();
    const form = this;
    post("/practice/queue/add", new FormData(form)).then(function (result) {
      showMessage("#queueMessage", result);
      if (result.ok) {
        form.reset();
      }
    });
  });

  $("#entries").on("click", "button[data-action]", function () {
    post(`/practice/queue/${$(this).data("id")}/${$(this).data("action")}`)
      .then(result => showMessage("#queueMessage", result));
  });

  PracticeQueue.follow(render);
});

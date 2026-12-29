// The home page's question what the field is used for, and how practice stands on the home page of the programmers.

$(function () {
  $("#homeUse input").on("change", function () {
    fetch("/api/v1/field-use", {
      method: "PUT", headers: {"Content-Type": "application/json"}, body: JSON.stringify({use: this.value}),
    }).then(async function (response) {
      if (!response.ok) {
        const answer = await response.json().catch(() => null);
        throw new Error(answer && answer.error ? answer.error : "status " + response.status);
      }
      location.reload();
    }).catch(function (error) {
      $("#homeUseMessage").addClass("text-danger").text("This was not saved: " + error.message);
    });
  });

  if ($("#homePractice").length > 0) {
    const states = {
      waiting: "Practice is being set up", ready: "Practice is ready", countdown: "A run is starting",
      running: "A run is on", over: "A run has just ended", busy: "A match is on the field",
    };
    new CheesyWebsocket("/practice/websocket", {
      practice: function (event) {
        const practice = event.data;
        const last = practice.lastRun;
        const teams = Object.values(practice.teams).join(", ");
        $("#homePractice").text(states[practice.state] || "Practice");
        $("#homePracticeDetail").text(practice.state === "busy" ? practice.onField :
          practice.active && teams ? "Team " + teams + (practice.driver ? ", " + practice.driver : "") :
            last === null ? "Drive a whole match, one part of it, or freely." :
              "Last run: " + (last.driver ? last.driver + ", " : "") + last.partName + ", " +
              moment(last.startedAt).fromNow());
      },
    });
  }
});

// A line on top of every page while something of this person ends soon, or something they may give longer: with one press for
// one more hour. It is quiet for everybody else, and on a Galaxia whose field app does not answer.

$(function () {
  const path = "/api/v1/access/ending";
  const bar = $("<div class='alert alert-warning py-2' id='endingBar' role='status'>");
  let shown = "";
  let failed = "";

  const draw = function (list) {
    const now = JSON.stringify([list, failed]);
    if (now === shown) {
      return; // The same words again would be read out again.
    }
    shown = now;
    bar.empty().append(list.map(function (ending) {
      const words = $("<span class='me-auto'>").append($("<strong>").text(ending.name + ": "),
        document.createTextNode((ending.asked ? "Somebody there asks for more time. " : "") + ending.text));
      const line = $("<div class='d-flex flex-wrap align-items-center gap-2 py-1'>").append(words);
      if (ending.mayExtend) {
        line.append($("<button type='button' class='btn btn-sm btn-secondary'>").text("One more hour")
          .attr("aria-label", "One more hour for " + ending.name).on("click", function () { extend(this, ending); }));
      }
      return line;
    }));
    if (failed) {
      bar.append($("<div class='small'>").text(failed));
    }
    if (!list.length) {
      bar.detach();
    } else if (!bar[0].isConnected) {
      $(".container.page").first().prepend(bar);
    }
  };

  const extend = async function (button, ending) {
    $(button).prop("disabled", true);
    const kind = ending.kind === "computer" ? "computers" : "accounts";
    failed = "";
    try {
      const response = await fetch("/api/v1/" + kind + "/" + encodeURIComponent(ending.id) + "/extend", {
        method: "POST", headers: {"Content-Type": "application/json"}, body: JSON.stringify({hours: 1}),
      });
      if (!response.ok) {
        failed = "That did not work: " + ((await response.json().catch(() => ({}))).error || response.status) + ".";
      }
    } catch (error) {
      failed = "Galaxia does not answer.";
    }
    shown = "";
    look();
  };

  const look = function () {
    if (!document.hidden) {
      $.getJSON(path).done((answer) => draw(answer.ending)).fail(function (request) {
        if ([401, 403, 404].includes(request.status)) {
          clearInterval(timer); // Nobody is signed in here, so nothing here ends.
          draw([]);
        }
      });
    }
  };
  const timer = setInterval(look, 15000);
  $(document).on("visibilitychange", look);
  look();
});

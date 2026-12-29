// The page of a driver's progress. Which driver is chosen stands in the address, so that a link to it can be sent.

$(function () {
  let progress = null;

  const load = function (driver) {
    practiceSend("GET", "/progress?driver=" + encodeURIComponent(driver)).then(function (answer) {
      if (!driver && answer.drivers.length > 0) {
        return load(answer.drivers[0].name);
      }
      progress = answer;
      draw();
    }).catch(error => $("#progressMessage").text(practiceSentence(error.message)));
  };

  const trends = {
    better: ["bi-arrow-up-right", "Getting better"], worse: ["bi-arrow-down-right", "Weaker of late"], same: ["bi-arrow-right", "Steady"],
  };
  const fact = (label, value) => $("<div></div>").append($("<dt></dt>").text(label), $("<dd></dd>").text(value));

  const drawExercise = function (exercise) {
    const facts = $("<dl class='progress-facts'></dl>").append(
      fact("Best", exercise.best.text), fact("Usual", exercise.typical.text),
      exercise.count > 5 ? fact("Last five", exercise.recent.text) : null);
    const trend = trends[exercise.trend];
    if (trend) {
      facts.append($("<div class='progress-trend'></div>").attr("data-trend", exercise.trend)
        .append($("<i class='bi' aria-hidden='true'></i>").addClass(trend[0]), " ", document.createTextNode(trend[1])));
    }
    const table = $("<table class='table table-sm'><thead><tr><th>When</th><th>Result</th></tr></thead></table>").append(
      $("<tbody></tbody>").append(exercise.points.slice().reverse().map(point => $("<tr></tr>").append(
        $("<td></td>").text(moment(point.at).format("D MMM YYYY, HH:mm")),
        $("<td></td>").text(point.text + (point.runId === exercise.best.runId ? ", the best" : ""))))));
    const words = [exercise.count === 1 ? "1 result" : exercise.count + " results",
      exercise.better === "more" ? "more is better" : "less is better"];
    if (exercise.earlier > 0) {
      words.push(exercise.earlier + " from before the drill was changed not shown");
    }
    return $("<section class='card card-body'></section>").append(
      $("<h2 class='h5 mb-0'></h2>").text(exercise.name), $("<div class='text-secondary'></div>").text(words.join(", ")), facts,
      $("<div class='progress-chart'></div>"), $("<details></details>").append($("<summary>All results</summary>"), table));
  };

  const drawCharts = () => progress && $(".progress-chart").each(function (index) {
    // One result is no line; it already stands above.
    if (progress.exercises[index].points.length > 1) {
      PracticeChart.draw(this, progress.exercises[index]);
    }
  });

  const draw = function () {
    const some = progress.drivers.length > 0;
    $("#progressDriver, #progressCsv").toggleClass("d-none", !some);
    $("#progressDriver").empty().append(progress.drivers.map(driver => $("<option></option>").val(driver.name).text(driver.name)))
      .val(progress.driver);
    $("#progressCsv").attr("href", PRACTICE_API + "/runs.csv?driver=" + encodeURIComponent(progress.driver));
    $("#progressMessage").text(!some ? "Nothing here yet. Type a driver's name on Practice before a run, and it is kept here." :
      progress.runs === 0 ? "There are no runs of " + progress.driver + "." :
        progress.exercises.length === 0 ? "No results yet. Drive a drill to its end, or mark the cycles of a run." : "");
    const hours = Math.floor(progress.seconds / 3600), minutes = Math.round(progress.seconds % 3600 / 60);
    $("#progressTotals").empty().append(progress.runs === 0 ? [] : [
      fact("Runs", progress.runs), fact("Time on the clock", (hours > 0 ? hours + " h " : "") + minutes + " min"),
      fact("Days", progress.days)]);
    $("#progressExercises").empty().append(progress.exercises.map(drawExercise));
    drawCharts();
  };

  $("#progressDriver").on("change", function () {
    history.replaceState(null, "", "?driver=" + encodeURIComponent(this.value));
    load(this.value);
  });
  let width = window.innerWidth;
  window.addEventListener("resize", function () {
    if (window.innerWidth !== width) {
      width = window.innerWidth;
      drawCharts();
    }
  });
  load(new URLSearchParams(location.search).get("driver") || "");
});

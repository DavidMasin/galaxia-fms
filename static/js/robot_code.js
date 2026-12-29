// The page of the code on the robot: what runs now, and the journal of what ran.

$(function () {
  const {ask, make, when} = RobotShared;
  let limit = 50;
  let drawn = "";

  const drawNow = function (code) {
    const entry = code.running || code.last;
    const robot = entry && entry.team ? " on robot " + entry.team : "";
    $("#codeNowTitle").text(code.running ? "Runs now" + robot : code.connected ? "The robot has just answered" :
      "The robot does not answer. The last that ran" + robot);
    $("#codeNow").text(entry ? CodeEntry.nameOfCode(entry) : "Nothing seen yet");
    $("#codeNowMore").text(!entry ? "" : (code.running ? "Since " : "Started ") +
      when(entry.starts.at(-1)) + (entry.message ? ". " + entry.message : ""));
  };

  const drawEntries = function (journal) {
    let day = "";
    const nodes = journal.entries.flatMap(function (entry) {
      const next = moment(entry.at).format("dddd D MMMM");
      const heading = next === day ? [] : [make("h3", "code-day", next)];
      day = next;
      return heading.concat(CodeEntry.draw(entry));
    });
    $("#codeEntries").empty().append(nodes);
    $("#codeNone").toggleClass("d-none", nodes.length > 0);
    $("#codeMore").toggleClass("d-none", !journal.more);
  };

  const read = async function () {
    try {
      const [code, journal] = await Promise.all([ask("GET", "/code"), ask("GET", "/code/journal?limit=" + limit)]);
      $("#codeFailed").addClass("d-none");
      drawNow(code);
      const key = JSON.stringify(journal);
      if (key !== drawn && !CodeEntry.isWriting()) {
        drawn = key;
        drawEntries(journal);
      }
    } catch (error) {
      $("#codeFailed").removeClass("d-none").text(error.message);
    }
  };

  $("#codeMore").on("click", function () {
    limit = Math.min(limit + 50, 500);
    read();
  });
  const loop = () => read().then(() => setTimeout(loop, 5000));
  loop();
});

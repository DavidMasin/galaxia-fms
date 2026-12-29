// One entry of the journal of the robot's code, for the page of the code and the page of the evening. Whatever comes from
// the robot or from people goes in as text and never as HTML.

const CodeEntry = (function () {
  const {ask, codeOf, length, make, nameOf} = RobotShared;
  const mostRecordings = 6;

  const nameOfCode = (entry) => codeOf(entry) || "Code that does not say which it is";
  const clock = (time) => moment(time).format("HH:mm");
  const counted = (count, one, many) => count + " " + (count === 1 ? one : many);

  // What is known about an entry, in sentences.
  const factsOf = function (entry) {
    const facts = [entry.words + "."];
    if (entry.message) {
      facts.push("Commit: " + entry.message.replace(/([^.!?])$/, "$1."));
    }
    if (entry.sameAs) {
      facts.push("This code ran here before.");
    }
    if (entry.starts.length > 1) {
      facts.push("Started " + entry.starts.length + " times, last at " + clock(entry.starts.at(-1)) + ".");
    }
    const builder = [entry.builtBy && "by " + entry.builtBy, entry.builtOn && "on " + entry.builtOn].filter(Boolean);
    if (builder.length || entry.built) {
      facts.push("The code says it was built " + builder.concat(entry.built ? "at " + entry.built : []).join(" ") + ".");
    }
    if (entry.computers && entry.computers.length) {
      facts.push("Let in and there at that moment: " + entry.computers.join(", ") + ".");
    }
    if (entry.holder) {
      facts.push(entry.holder + " had the robot.");
    }
    if (entry.recordings.length) {
      facts.push("Enabled for " + length(entry.secondsDriven) + " in " +
        counted(entry.recordings.length, "recording", "recordings") +
        (entry.batteryLow === null ? "." : ", battery down to " + entry.batteryLow.toFixed(1) + " V."));
    }
    const drivers = [...new Set(entry.runs.map((run) => run.driver).filter(Boolean))];
    if (entry.runs.length) {
      facts.push(counted(entry.runs.length, "practice run", "practice runs") +
        (drivers.length ? " with " + drivers.join(", ") : "") + ".");
    }
    return facts;
  };

  const noteBox = function (entry) {
    const box = make("input", "form-control").attr({type: "text", maxlength: 500, placeholder: "What changed? " +
      "Such as: tuned the arm", "aria-label": "Note to the code of " + clock(entry.at)}).val(entry.note);
    const said = make("div", "small text-secondary").attr("role", "status");
    box.on("change", async function () {
      try {
        const saved = await ask("PATCH", "/code/journal/" + encodeURIComponent(entry.id), {note: box.val()});
        entry.note = saved.note;
        entry.by = saved.by;
        said.removeClass("code-refused").text("Saved");
      } catch (error) {
        said.addClass("code-refused").text("Not saved. " + error.message);
      }
    });
    if (entry.by) {
      said.text("By " + entry.by);
    }
    return [box, said];
  };

  // draw makes the entry. before is a moment: an entry from earlier ran already then.
  const draw = function (entry, before) {
    const links = make("div", "code-links");
    if (entry.compare) {
      links.append(make("a", "", "Compare with the code before").attr("href", entry.compare));
    }
    entry.recordings.slice(0, mostRecordings).forEach((recording) => links.append(make("span").append(
      make("a", "", clock(recording.started) + (recording.title ? " " + recording.title : " recording") +
        ({good: ", worked", bad: ", did not work"}[recording.result] || ""))
        .attr("href", "/robot/recordings/" + encodeURIComponent(recording.id)),
      FilmLinks.place("robot", recording.id, "recording of " + clock(recording.started),
        {started: recording.started}))));
    if (entry.recordings.length > mostRecordings) {
      links.append(make("span", "text-secondary", "and " + (entry.recordings.length - mostRecordings) + " older ones"));
    }
    return make("article", "code-entry").append(
      make("div", "num", before && moment(entry.at).isBefore(before) ? "before" : clock(entry.at)),
      make("div").append(
        make("div", "code-name", nameOfCode(entry) + (entry.running ? " (runs now)" : "")),
        make("div", "code-facts", factsOf(entry).join(" ")),
        noteBox(entry), links.children().length ? links : null));
  };

  // While somebody writes a note, the list stays as it is.
  const isWriting = () => $(document.activeElement).is(".code-entry input");

  return {clock, counted, draw, isWriting, nameOfCode};
})();

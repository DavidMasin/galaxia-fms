// The recordings of the robot (/robot) that were made during a run of practice. In normal mode the field hears nothing from
// the robot, so there they say what the run itself cannot: the battery, and whether the connection was lost.

const PracticeRecordings = {
  // Those that cover a part of the run, the earliest first. One that is still going on has no end yet.
  during: function (run, recordings) {
    const from = Date.parse(run.startedAt), to = from + run.seconds * 1000;
    const teams = Object.values(run.teams);
    return recordings.filter(function (recording) {
      const start = Date.parse(recording.started);
      return teams.includes(recording.team) && start < to && (recording.goingOn || start + recording.seconds * 1000 > from);
    }).sort((a, b) => Date.parse(a.started) - Date.parse(b.started));
  },

  // What to call the link to a recording. A recording can be longer than the run, so its figures are named as its own.
  text: function (run, recording) {
    const words = ["Recording"];
    if (!run.robotsHeld && recording.batteryLow > 0) {
      words.push("lowest " + recording.batteryLow.toFixed(1) + " V");
    }
    const end = Date.parse(recording.started) + recording.seconds * 1000;
    if (!run.robotsHeld && recording.end === "lost" && end <= Date.parse(run.startedAt) + run.seconds * 1000) {
      words.push("connection lost");
    }
    return words.join(", ");
  },
};

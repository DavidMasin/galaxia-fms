// Driver practice; see practice_panel.html. Galaxia keeps what is practised and the clock, this page shows them and
// sends what is pressed, so any number of pages and phones can be open at the same time.

const PRACTICE_RUNS = 50;
// How often a Stop is sent again until Galaxia has it, and how long it is tried.
const PRACTICE_STOP_AGAIN_MS = 500;
const PRACTICE_STOP_TRY_MS = 30000;
// How often a recording that was not finished is looked for again. It ends a few seconds after the robot is disabled.
const PRACTICE_RECORDING_AGAIN_MS = 5000;

const practicePanel = document.getElementById("practice");
const practiceMay = {
  run: practicePanel.dataset.mayRun === "true",
  stop: practicePanel.dataset.mayStop === "true",
  mark: practicePanel.dataset.mayMark === "true",
};
// Drawn large for a screen in the hall, where no driver's name belongs.
const practiceFar = practicePanel.dataset.far === "true";

let practice = null;
let practiceReceivedAt = 0;
let practiceNews = 0; // Counts what has come by itself.
let practiceLimit = PRACTICE_RUNS;
let practiceRuns = [];
// The run that is being corrected in the list, which then is not drawn again under the person's hands.
let practiceEditing = null;
// The run that Stop was pressed for and that has not ended yet: {run, since}.
let practiceStopping = null;
// The robot's recordings, or null where there are none to ask for, and the timer that asks again.
let practiceRecordings = [];
let practiceRecordingsTimer = null;

const practiceRunning = () => practice !== null && ["countdown", "running"].includes(practice.state);

const practiceSay = function (text) {
  $("#practiceMessage").text(practiceSentence(text));
};

// Sends a press, and shows how practice stands after it, or why it did not work.
const practicePress = function (method, path) {
  practiceSay("");
  const news = practiceNews;
  // Whatever came by itself since the press is newer than the answer to it.
  return practiceSend(method, path).then(answer => news === practiceNews && practiceShow(answer))
    .catch(error => practiceSay(error.message));
};

// Keeps sending Stop until the run has ended, since the connection may be gone at the moment of the press. It is for
// that run only: a later one is never ended by it.
const practiceStop = function () {
  if (practiceStopping !== null) {
    return;
  }
  const stopping = {run: practice.runId, since: Date.now()};
  practiceStopping = stopping;
  practiceSay("");
  const tryAgain = function () {
    if (practiceStopping !== stopping) {
      return;
    }
    if (Date.now() - stopping.since > PRACTICE_STOP_TRY_MS) {
      practiceStopping = null;
      practiceSay("Stop did not reach Galaxia. Use the E-stop, or the robot's Driver Station.");
      practiceDraw();
      return;
    }
    practiceSend("POST", "/stop").then(function (answer) {
      practiceStopping = null;
      practiceShow(answer);
    }).catch(function (error) {
      if (error.refused) {
        practiceStopping = null;
        practiceSay(error.message);
        practiceDraw();
        return;
      }
      setTimeout(tryAgain, PRACTICE_STOP_AGAIN_MS);
    });
  };
  tryAgain();
  practiceDraw();
};

const practiceStates = {
  idle: "Not on the field",
  busy: "Another match is on the field",
  waiting: "Not ready yet",
  ready: "Ready",
  countdown: "Starting",
  running: "Running",
  over: "Run over",
};

const practicePartName = function (id) {
  const part = practice.parts.find(part => part.id === id);
  return part ? part.name : id;
};

// What the big button does now: its words, its look and its action, or no action.
const practiceButton = function () {
  const clock = !practice.robotsHeld;
  const teams = Object.keys(practice.teams).length > 0;
  switch (practice.state) {
    case "countdown":
    case "running":
      return {
        text: practiceStopping !== null ? "Stop is on its way…" : clock ? "Stop the clock" : "Stop",
        look: clock ? "btn-secondary" : "btn-stop", action: practiceMay.stop ? practiceStop : null,
      };
    case "idle":
      return {
        text: teams ? "Get ready" : "Start", look: "btn-primary",
        action: teams && practiceMay.run ? () => practicePress("POST", "/next") : null,
      };
    case "ready":
    case "over":
      return {
        text: (clock ? "Start the clock" : "Start") + (practice.state === "over" ? " again" : ""), look: "btn-primary",
        action: practiceMay.run ? () => practicePress("POST", "/start") : null,
      };
    default:
      return {text: clock ? "Start the clock" : "Start", look: "btn-primary", action: null};
  }
};

const practiceDrawClock = function () {
  if (practice === null) {
    return;
  }
  $("#practiceClock").text(practiceClockText(practice, (performance.now() - practiceReceivedAt) / 1000));
};

const practiceDetail = function () {
  switch (practice.state) {
    case "idle":
      return Object.keys(practice.teams).length === 0 ? "Type your team's number to begin." :
        practice.onField + " is loaded. Get ready puts practice there instead.";
    case "busy":
      return practice.onField + " comes first. Its result has to be committed or discarded on Match play.";
    case "over": {
      const run = practice.lastRun;
      return run === null ? "" : (run.driver && !practiceFar ? run.driver + ", " : "") + run.partName + ", " +
        practiceTime(run.seconds) + (run.stopped ? ", ended early" : "");
    }
    default:
      return [practiceFar ? "" : practice.driver, practice.state === "running" && practice.phase && !practice.drill ?
        practice.phase : practicePartName(practice.part)].filter(text => text).join(", ");
  }
};

const practiceDraw = function () {
  if (practice === null) {
    return;
  }
  const clock = !practice.robotsHeld;
  $("#practiceClockOnly").toggleClass("d-none", !clock);
  $("#practiceState").text(practice.state === "running" && clock ? "The clock is running" : practiceStates[practice.state]);
  $("#practiceDetail").text(practiceDetail());
  practiceDrawClock();
  practiceDrawDrill();

  const robots = $("#practiceRobots").empty();
  practice.robots.forEach(function (robot) {
    // What Galaxia does not hear about is not said.
    const state = clock ? ["", ""] : robot.stopped ? ["Stopped", "bad"] :
      robot.connected ? ["Connected", "good"] : ["Not connected", ""];
    $("<li></li>").append($("<b></b>").text(robot.team + " in " + robot.station), " ",
      $("<span></span>").text(state[0]).attr("data-state", state[1])).appendTo(robots);
  });

  const reasons = practice.state === "waiting" ? practice.waitingFor : [];
  const waiting = $("#practiceWaiting").toggleClass("d-none", reasons.length === 0).empty();
  if (reasons.length > 0) {
    const list = $("<ul></ul>");
    reasons.forEach(reason => $("<li></li>").text(reason).appendTo(list));
    waiting.append("Waiting for:", list);
  }

  const button = practiceButton();
  $("#practiceGo").text(button.text).attr("class", "btn practice-go " + button.look)
    .prop("disabled", button.action === null || practiceStopping !== null);
  $("#practiceMark").prop("disabled", practice.state !== "running");
  $("#practiceUnmark").toggleClass("d-none", practice.state !== "running" || practice.marks.length === 0);
  practiceDrawSetup();
};

// How the drill goes, and after it what it came to.
const practiceDrawDrill = function () {
  const drill = practice.drill, running = practice.state === "running";
  $("#practiceDrill").toggleClass("d-none", !drill || !(running || drill.problem));
  $("#practiceMarkText").text(!drill ? "Mark this moment" : drill.kind === "targets" ? "The robot is there" : "Count a cycle");
  $("#practiceMark").toggleClass("practice-count", drill !== null).find("i")
    .attr("class", "bi " + (drill ? "bi-plus-lg" : "bi-bookmark-plus"));
  const run = practice.lastRun;
  const over = practice.state === "over" && run !== null && Boolean(run.standing);
  $("#practiceResult").toggleClass("d-none", !over).toggleClass("practice-best", over && run.standing.best)
    .text(over ? run.standing.words : "");
  if (!drill) {
    return;
  }
  $("#practiceDrillProblem").text(drill.problem);
  $("#practiceCounts").toggleClass("d-none", !running).empty().append(
    $("<b class='num'></b>").text(drill.count), drill.goal > 0 ? " of " + drill.goal : drill.count === 1 ? " cycle" : " cycles",
    drill.last > 0 ? $("<span class='text-secondary'></span>").text("last one " + drill.last.toFixed(1) + " s") : "");
  // Between two targets nothing is lit, and the words say so: an empty place looks like a fault.
  $("#practiceTarget").toggleClass("d-none", !running || drill.kind !== "targets")
    .toggleClass("practice-lit", drill.target !== null).text(drill.target ? drill.target.name : "Wait for it");
};

// The setup as Galaxia has it, except in the field that somebody types in at this moment.
const practiceDrawSetup = function () {
  const set = (id, value) => document.activeElement === document.getElementById(id) || $("#" + id).val(value);
  const options = function (id, list) {
    const select = document.getElementById(id);
    const key = JSON.stringify(list);
    if (select.dataset.key !== key) {
      select.dataset.key = key;
      $(select).empty().append(list.map(([value, text]) => $("<option></option>").val(value).text(text)));
    }
  };
  $("#practiceSetup fieldset").prop("disabled", !practiceMay.run || practiceRunning() || practice.state === "busy");
  const used = practice.stations.filter(station => practice.teams[station]);
  const main = used[0] || $("#practiceStation").val() || practice.stations[0];
  options("practiceStation", practice.stations.map(station => [station, practiceStationName(station)]));
  set("practiceStation", main);
  set("practiceTeam", practice.teams[main] || "");
  practiceDrawParts();
  set("practicePart", practice.part);
  const chosen = practice.parts.find(part => part.id === practice.part);
  $("#practiceWords").text(chosen && chosen.drill ? chosen.drill.words : "");
  $("#practiceFree").toggleClass("d-none", practice.part !== "free");
  options("practiceMinutes", Array.from({length: practice.maxFreeMinutes}, (_, index) =>
    [String(index + 1), index === 0 ? "1 minute" : index + 1 + " minutes"]));
  set("practiceMinutes", String(practice.freeMinutes));
  set("practiceDriver", practice.driver);
  $("#practiceDrivers").empty().append(practice.drivers.map(name => $("<option></option>").val(name)));

  const others = practice.stations.filter(station => station !== main);
  const container = document.getElementById("practiceStations");
  if (container.dataset.stations !== others.join()) {
    container.dataset.stations = others.join();
    $(container).empty().append(others.map(station => $("<div></div>").append(
      $("<label class='form-label'></label>").attr("for", "practiceTeam" + station).text(practiceStationName(station)),
      $("<input type='text' inputmode='numeric' pattern='[0-9]*' maxlength='5' class='form-control'>")
        .attr({id: "practiceTeam" + station, "data-station": station, placeholder: "Nobody"}))));
  }
  others.forEach(station => set("practiceTeam" + station, practice.teams[station] || ""));
  if (used.length > 1) {
    $("#practiceMore").prop("open", true);
  }
};

const practiceDrawParts = function () {
  const select = document.getElementById("practicePart");
  const key = JSON.stringify(practice.parts.map(part => [part.id, part.name, part.seconds]));
  if (select.dataset.key === key) {
    return;
  }
  select.dataset.key = key;
  const group = (label, parts) => $("<optgroup></optgroup>").attr("label", label).append(parts.map(part =>
    $("<option></option>").val(part.id).text(part.name + (part.id === "free" || part.drill && part.drill.goal === "time" ? "" :
      " (" + practiceTime(part.seconds) + ")"))));
  const drills = practice.parts.filter(part => part.drill);
  $(select).empty().append(group("Match", practice.parts.filter(part => !part.drill)));
  if (drills.length > 0) {
    $(select).append(group("Drills", drills));
  }
};

const practiceStationName = function (station) {
  const alliance = GameView.allianceAt(station.charAt(0) === "R" ? 0 : 1);
  return alliance ? alliance.name + " " + station.slice(1) : station;
};

const practiceSaveSetup = function (setup) {
  $("#practiceSetupMessage").removeClass("text-danger").text("");
  practiceSend("POST", "/setup", setup).then(practiceShow).catch(function (error) {
    $("#practiceSetupMessage").addClass("text-danger").text(practiceSentence(error.message));
  });
};

// Reads the teams that are typed in. A number that is taken away empties its station.
const practiceTypedTeams = function () {
  const teams = {};
  const add = function (station, text) {
    const team = parseInt(text, 10);
    if (team > 0) {
      teams[station] = team;
    }
  };
  $("#practiceStations input").each(function () {
    add(this.dataset.station, this.value);
  });
  add($("#practiceStation").val(), $("#practiceTeam").val());
  return teams;
};

const practiceShow = function (message) {
  const last = practice === null || practice.lastRun === null ? "" : JSON.stringify(practice.lastRun);
  const first = practice === null;
  const before = practice;
  practice = message;
  PracticeSounds.follow(before, practice);
  practiceReceivedAt = performance.now();
  if (practiceStopping !== null && practice.runId !== practiceStopping.run) {
    practiceStopping = null;
  }
  practiceDraw();
  if (first || last !== (practice.lastRun === null ? "" : JSON.stringify(practice.lastRun))) {
    practiceLoadRuns();
  }
};

const practiceLoadRuns = function () {
  practiceSend("GET", "/runs?limit=" + practiceLimit).then(function (answer) {
    practiceRuns = answer.runs.filter(run => !run.running);
    $("#practiceOlder").toggleClass("d-none", answer.runs.length < practiceLimit);
    practiceDrawRuns();
    practiceLoadRecordings();
  }).catch(error => $("#practiceSummary").text(error.message));
};

// Looks for the robot's recordings of the runs. They are something extra: without them the list stays as it is.
const practiceLoadRecordings = async function () {
  clearTimeout(practiceRecordingsTimer);
  if (practiceRecordings === null || practiceRuns.length === 0) {
    return;
  }
  try {
    const response = await fetch("/api/v1/robot/recordings?limit=" + Math.min(500, practiceLimit * 4),
      {signal: AbortSignal.timeout(5000)});
    if ([401, 403, 404].includes(response.status)) {
      practiceRecordings = null;
      return;
    }
    if (response.ok) {
      const recordings = (await response.json()).recordings;
      if (JSON.stringify(recordings) !== JSON.stringify(practiceRecordings)) {
        practiceRecordings = recordings;
        practiceDrawRuns();
      }
    }
  } catch (error) {
    // Asked again below, or with the next run.
  }
  clearTimeout(practiceRecordingsTimer);
  if (PracticeRecordings.during(practiceRuns[0], practiceRecordings).some(recording => recording.goingOn)) {
    practiceRecordingsTimer = setTimeout(practiceLoadRecordings, PRACTICE_RECORDING_AGAIN_MS);
  }
};

const practiceScore = function (run) {
  const stations = Object.keys(run.teams);
  // Only the sides that had a robot: the other one has nothing to say.
  return GameView.alliances().filter((alliance, index) =>
    stations.some(station => station.charAt(0) === (index === 0 ? "R" : "B")) && run.score[alliance.id] !== undefined)
    .map((alliance, index, all) => (all.length > 1 ? alliance.name + " " : "") + GameView.formatNumber(run.score[alliance.id]))
    .join(", ");
};

const practiceRobotText = function (run) {
  return [run.minBattery > 0 ? "lowest " + run.minBattery.toFixed(1) + " V" : "",
    run.linkLostSec > 0 ? "link lost " + run.linkLostSec.toFixed(1) + " s" : ""].filter(text => text).join(", ");
};

const practiceDrawRuns = function () {
  if (practiceEditing !== null) {
    return;
  }
  const filter = $("#practiceFilter");
  const chosen = filter.val() || "";
  const drivers = [...new Set(practiceRuns.map(run => run.driver).filter(name => name))].sort();
  filter.empty().append($("<option></option>").val("").text("Every driver"),
    drivers.map(name => $("<option></option>").val(name).text(name))).val(drivers.includes(chosen) ? chosen : "")
    .toggleClass("d-none", drivers.length === 0);
  const runs = practiceRuns.filter(run => !filter.val() || run.driver === filter.val());

  const seconds = runs.reduce((sum, run) => sum + run.seconds, 0);
  $("#practiceSummary").text(runs.length === 0 ? "No runs yet. Each one is kept here with its driver and its time." :
    runs.length + (runs.length === 1 ? " run, " : " runs, ") + practiceTime(seconds) + " of driving");
  $(".practice-table").toggleClass("d-none", runs.length === 0);
  $("#practiceRuns").empty().append(runs.map(practiceRow));
};

// Adds a link for each finished recording of the robot to what the field itself knows of it.
const practiceRobotCell = function (cell, run) {
  const recordings = PracticeRecordings.during(run, practiceRecordings || []).filter(recording => !recording.goingOn);
  if (recordings.length === 0) {
    return cell;
  }
  if (cell.hasClass("practice-empty")) {
    cell.removeClass("practice-empty").attr("data-label", "Robot").empty();
  }
  recordings.forEach(recording => cell.append($("<a class='practice-recording'></a>")
    .attr("href", "/robot/recordings/" + encodeURIComponent(recording.id)).text(PracticeRecordings.text(run, recording))));
  return cell;
};

// What a drill came to, or the marks of any other run.
const practiceResultCell = function (cell, run) {
  if (!run.drill) {
    return cell("Marks", run.marks.map(practiceTime).join(", "));
  }
  const element = cell("Result", run.result ? run.result.text : run.standing ? run.standing.words : "");
  if (run.standing && run.standing.best) {
    element.append(" ", $("<span class='badge practice-badge'></span>").text("Personal best"));
  }
  return element;
};

const practiceRow = function (run) {
  const cell = function (label, text) {
    const element = $("<td></td>").text(text || "–");
    return text ? element.attr("data-label", label) : element.addClass("practice-empty");
  };
  const started = moment(run.startedAt);
  const row = $("<tr></tr>").append(
    cell("When", started.isSame(moment(), "day") ? started.format("HH:mm") : started.format("D MMM HH:mm")),
    cell("Driver", run.driver),
    cell("Part", run.partName),
    cell("Ran", practiceTime(run.seconds) + (run.stopped ? " (ended early)" : ""))
      .append(FilmLinks.place("run", run.id, "run of " + started.format("HH:mm"))),
    practiceResultCell(cell, run),
    cell("Score", practiceScore(run)),
    practiceRobotCell(cell("Robot", practiceRobotText(run)), run),
    cell("Note", run.note));
  const tools = $("<td class='practice-row-tools'></td>").appendTo(row);
  if (practiceMay.run) {
    $("<button type='button' class='btn btn-secondary btn-sm'>Edit</button>").on("click", () => practiceEdit(row, run))
      .appendTo(tools);
  }
  return row;
};

// Turns a line of the list into fields for the driver and the note.
const practiceEdit = function (row, run) {
  if (practiceEditing !== null) {
    return;
  }
  practiceEditing = run.id;
  const field = (label, value, most) => $("<input type='text' class='form-control'>").val(value)
    .attr({"aria-label": label, placeholder: label, maxlength: most});
  const driver = field("Driver", run.driver, 40).attr("list", "practiceDrivers");
  const note = field("Note", run.note, 200);
  const done = function () {
    practiceEditing = null;
    practiceLoadRuns();
  };
  const send = (method, body) => practiceSend(method, "/runs/" + run.id, body).then(done).catch(function (error) {
    problem.text(error.message);
  });
  const problem = $("<small class='text-danger'></small>");
  row.children().eq(1).removeClass("practice-empty").empty().append(driver);
  row.children().eq(7).removeClass("practice-empty").empty().append(note, problem);
  const remove = $("<button type='button' class='btn btn-danger btn-sm'>Delete</button>").on("click", function () {
    if (remove.text() === "Delete") {
      remove.text("Delete this run for good");
      return;
    }
    send("DELETE");
  });
  row.children().last().empty().append(
    $("<button type='button' class='btn btn-secondary btn-sm'>Save</button>")
      .on("click", () => send("PATCH", {driver: driver.val(), note: note.val()})), " ",
    $("<button type='button' class='btn btn-secondary btn-sm'>Cancel</button>").on("click", done), " ", remove);
  driver.trigger("focus");
};

$(function () {
  $("#practiceGo").on("click", () => practice !== null && practiceButton().action && practiceButton().action());
  $("#practiceMark").on("click", () => practicePress("POST", "/mark"));
  $("#practiceUnmark").on("click", () => practicePress("DELETE", "/mark"));
  $("#practiceFull").on("click", () => document.fullscreenElement ? document.exitFullscreen() :
    document.documentElement.requestFullscreen().catch(() => practiceSay("This browser has no full screen.")));
  $("#practiceSetup").on("submit", function (event) {
    event.preventDefault();
    document.activeElement.blur();
  });
  $("#practiceTeam, #practiceStations").on("change", () => practiceSaveSetup({teams: practiceTypedTeams()}));
  $("#practiceStation").on("change", function () {
    const teams = practiceTypedTeams();
    if (Object.keys(teams).length > 0) {
      practiceSaveSetup({teams: teams});
    }
  });
  $("#practicePart").on("change", event => practiceSaveSetup({part: event.target.value}));
  $("#practiceMinutes").on("change", event => practiceSaveSetup({freeMinutes: Number(event.target.value)}));
  $("#practiceDriver").on("change", event => practiceSaveSetup({driver: event.target.value}));
  $("#practiceFilter").on("change", practiceDrawRuns);
  $("#practiceOlder").on("click", function () {
    practiceLimit = Math.min(1000, practiceLimit * 4);
    practiceLoadRuns();
  });
  try {
    $("#practiceSounds").prop("checked", localStorage.getItem("practiceSounds") === "true").on("change", function () {
      if (this.checked) {
        PracticeSounds.count(); // Heard at once: whether it works, and how loud.
      }
      localStorage.setItem("practiceSounds", this.checked);
    });
  } catch (error) {
    // Without storage the switch is only for as long as the page is open.
  }
  GameView.onChange(function () {
    practiceDraw();
    practiceDrawRuns();
  });
  new CheesyWebsocket("/practice/websocket", {
    game: event => handleGame(event.data),
    playSound: event => PracticeSounds.match(event.data),
    practice: function (event) {
      practiceNews++;
      practiceShow(event.data);
    },
  });
  setInterval(practiceDrawClock, 200);
});

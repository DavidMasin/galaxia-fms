// Driver practice; see practice_panel.html. Galaxia keeps what is practised and the clock, this page shows them and
// sends what is pressed, so any number of pages and phones can be open at the same time.

const PRACTICE_API = "/api/v1/practice";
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

let practice = null;
let practiceReceivedAt = 0;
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

const practiceTime = function (seconds) {
  const whole = Math.max(0, Math.round(seconds));
  return Math.floor(whole / 60) + ":" + String(whole % 60).padStart(2, "0");
};

// Sends a request, and gives the answer or throws an Error with the reason in words.
const practiceSend = async function (method, path, body) {
  const headers = body === undefined ? {} : {"Content-Type": "application/json"};
  let response;
  try {
    response = await fetch(PRACTICE_API + path, {
      method: method, headers: headers, body: body === undefined ? undefined : JSON.stringify(body),
      signal: AbortSignal.timeout(5000),
    });
  } catch (error) {
    throw new Error("Galaxia did not answer. Nothing was changed as far as this page knows.");
  }
  const answer = response.status === 204 ? null : await response.json().catch(() => null);
  if (!response.ok) {
    const error = new Error(answer && answer.error ? answer.error : "Galaxia refused this (" + response.status + ").");
    error.refused = true;
    throw error;
  }
  return answer;
};

const practiceSay = function (text) {
  $("#practiceMessage").text(text ? text.charAt(0).toUpperCase() + text.slice(1) : "");
};

// Sends a press, and shows how practice stands after it, or why it did not work.
const practicePress = function (method, path) {
  practiceSay("");
  return practiceSend(method, path).then(practiceShow).catch(error => practiceSay(error.message));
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
  const passed = practice.state === "running" ? (performance.now() - practiceReceivedAt) / 1000 : 0;
  const left = practice.state === "over" ? 0 : Math.ceil(Math.max(0, practice.remainingSec - passed) - 0.05);
  $("#practiceClock").text(practiceTime(left));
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
      return run === null ? "" : (run.driver ? run.driver + ", " : "") + run.partName + ", " +
        practiceTime(run.seconds) + (run.stopped ? ", ended early" : "");
    }
    default:
      return [practice.driver, practice.state === "running" && practice.phase ? practice.phase :
        practicePartName(practice.part)].filter(text => text).join(", ");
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
  options("practicePart", practice.parts.map(part => [part.id, part.name +
    (part.id === "free" ? "" : " (" + practiceTime(part.seconds) + ")")]));
  set("practicePart", practice.part);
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

const practiceStationName = function (station) {
  const alliance = GameView.allianceAt(station.charAt(0) === "R" ? 0 : 1);
  return alliance ? alliance.name + " " + station.slice(1) : station;
};

const practiceSaveSetup = function (setup) {
  $("#practiceSetupMessage").removeClass("text-danger").text("");
  practiceSend("POST", "/setup", setup).then(practiceShow).catch(function (error) {
    $("#practiceSetupMessage").addClass("text-danger").text(error.message.charAt(0).toUpperCase() + error.message.slice(1));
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
  practice = message;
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
    cell("Ran", practiceTime(run.seconds) + (run.stopped ? " (ended early)" : "")),
    cell("Marks", run.marks.map(practiceTime).join(", ")),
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

let practiceSoundPlaying = null;
const practicePlaySound = function (sound) {
  if (!$("#practiceSounds").prop("checked")) {
    return;
  }
  if (practiceSoundPlaying !== null) {
    practiceSoundPlaying.pause();
  }
  practiceSoundPlaying = new Audio("/static/audio/" + encodeURIComponent(sound) + ".wav");
  practiceSoundPlaying.play().catch(() => $("#practiceSounds").prop("checked", false));
};

$(function () {
  $("#practiceGo").on("click", () => practice !== null && practiceButton().action && practiceButton().action());
  $("#practiceMark").on("click", () => practicePress("POST", "/mark"));
  $("#practiceUnmark").on("click", () => practicePress("DELETE", "/mark"));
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
    playSound: event => practicePlaySound(event.data),
    practice: event => practiceShow(event.data),
  });
  setInterval(practiceDrawClock, 200);
});

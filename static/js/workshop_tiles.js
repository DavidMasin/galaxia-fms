// What the workshop screen says: the tiles for a message of web/workshop_display.go, in words. It touches neither the
// page nor the network, so that it can be tested outside a browser.
//
// A tile is {id, title, tone, big, short, lines: [{text, look}], qr}. Tones: care, look, bad, unknown or none.

const WorkshopTiles = (function () {
  const modes = {auto: "Autonomous", teleop: "Driving", test: "Test"};
  const states = {
    idle: "Not on the field", busy: "Another match is on the field", waiting: "Not ready yet", ready: "Ready",
    countdown: "Starting", over: "Run over",
  };

  const time = function (seconds) {
    const whole = Math.max(0, Math.round(seconds));
    return Math.floor(whole / 60) + ":" + String(whole % 60).padStart(2, "0");
  };
  const count = (number, one, many) => number + " " + (number === 1 ? one : many);
  const lasting = function (ms) {
    const minutes = Math.floor(Math.max(0, ms) / 60000);
    if (minutes < 1) {
      return "less than a minute";
    }
    return minutes < 60 ? count(minutes, "minute", "minutes") :
      minutes < 48 * 60 ? count(Math.floor(minutes / 60), "hour", "hours") : Math.floor(minutes / 1440) + " days";
  };
  const plain = (text) => ({text: text, look: ""});
  const quiet = (text) => ({text: text, look: "quiet"});
  const marked = (text) => ({text: text, look: "mark"});

  // How old what the robot said may be before it is not how the robot is now.
  const oldRobotSec = 2;

  const robot = function (message, passed, lost) {
    const robot = message.robot;
    const age = robot.age + passed / 1000;
    const tile = {id: "robot", title: robot.team ? "Robot " + robot.team : "Robot", tone: "unknown", lines: []};
    if (lost) {
      tile.big = "Not known";
      return tile;
    }
    if (robot.resting) {
      tile.big = "Not known";
      tile.lines.push(quiet("Robots are left alone during a match."));
      return tile;
    }
    if (!robot.connected) {
      tile.big = "Not connected";
      if (robot.problem) {
        tile.lines.push(quiet(robot.problem));
      }
      return tile;
    }
    if (age > oldRobotSec || robot.enabled === null) {
      tile.big = "Not known";
      tile.lines.push(quiet(age > oldRobotSec ? "The robot has said nothing for " + Math.floor(age) + " seconds." :
        "The robot does not say whether it is enabled."));
      return tile;
    }
    if (robot.eStop) {
      tile.tone = "bad";
      tile.big = "Emergency stop";
    } else if (robot.enabled) {
      tile.tone = "care";
      tile.big = "Enabled";
      tile.lines.push(plain(modes[robot.mode] || "Keep away from it"));
    } else {
      tile.tone = robot.alerts > 0 ? "look" : "";
      tile.big = "Disabled";
    }
    tile.lines.push(quiet("Said " + (age < 1 ? "less than a second" : "over a second") + " ago"));
    if (robot.alerts > 0) {
      tile.lines.push(marked(count(robot.alerts, "warning", "warnings") + " from its program"));
    }
    return tile;
  };

  const battery = function (message, passed, lost) {
    const robot = message.robot;
    const which = message.battery || {name: "", advice: "", urgent: false};
    const volts = !lost && robot && robot.connected && robot.battery !== null &&
      robot.age + passed / 1000 <= oldRobotSec ? robot.battery : null;
    if (volts === null && !which.name && !which.advice && !(robot && robot.connected)) {
      return null;
    }
    const tile = {id: "battery", title: which.name ? "Battery " + which.name : "Battery", tone: "", lines: []};
    if (volts === null) {
      tile.big = "Not known";
      tile.tone = "unknown";
    } else {
      tile.big = volts.toFixed(1) + " V";
      tile.short = true;
    }
    if (which.advice) {
      tile.tone = which.urgent ? "bad" : "look";
      tile.lines.push(marked(which.advice));
    } else if (volts !== null && robot.low) {
      tile.tone = "look";
      tile.lines.push(marked("Low for a robot that stands still"));
    }
    return tile;
  };

  const practice = function (message, passed, lost) {
    const run = message.practice;
    const tile = {id: "practice", title: run.part ? "Practice, " + run.part.toLowerCase() : "Practice", tone: "",
      lines: []};
    if (lost) {
      return Object.assign(tile, {big: "Not known", tone: "unknown"});
    }
    if (run.state === "idle" || run.state === "busy") {
      tile.big = states[run.state];
      return tile;
    }
    if (run.state === "waiting") {
      tile.big = states.waiting;
      run.waitingFor.slice(0, 2).forEach((text) =>
        tile.lines.push(plain(text.charAt(0).toUpperCase() + text.slice(1))));
      return tile;
    }
    let left = run.state === "over" ? 0 : run.remainingSec;
    if (run.state === "running") {
      left -= passed / 1000;
    } else if (run.state === "countdown" && run.startsAt) {
      left = (Date.parse(run.startsAt) - Date.parse(message.now) - passed) / 1000;
    }
    tile.big = time(Math.ceil(Math.max(0, left) - 0.05));
    tile.short = true;
    const doing = run.state === "running" ? run.phase || "Running" : states[run.state];
    const drill = run.drill;
    const marks = run.state === "running" && !drill && run.marks > 0 ? ", " + count(run.marks, "mark", "marks") : "";
    if (drill && drill.target && run.state === "running") {
      tile.lines.push(plain("Drive to " + drill.target));
    }
    if (drill && (run.state === "running" || run.state === "over")) {
      tile.lines.push(plain(drill.count + (drill.goal > 0 ? " of " + drill.goal : "") + " done"));
    } else {
      tile.lines.push(plain(doing + marks));
    }
    if (drill && drill.problem) {
      tile.tone = "look";
      tile.lines.push(marked(drill.problem));
    }
    if (!run.robotsHeld) {
      tile.lines.push(quiet("Only a clock. Stop the robot at its Driver Station."));
    }
    return tile;
  };

  const lastRun = function (last, nowMs) {
    const tile = {
      id: "last", title: "Last run", tone: "",
      big: last.result || last.scores.map((score) => score.name + " " + Number(score.score.toFixed(2))).join(", ") ||
        time(last.seconds),
      lines: [plain(last.part + ", " + time(last.seconds) + (last.stopped ? ", ended early" : ""))],
    };
    if (last.marks > 0 && !last.result) {
      tile.lines.push(plain(count(last.marks, "mark", "marks")));
    }
    if (last.minBattery > 0) {
      tile.lines.push(plain("Lowest battery " + last.minBattery.toFixed(1) + " V"));
    }
    tile.lines.push(quiet(lasting(nowMs - Date.parse(last.endedAt)) + " ago"));
    return tile;
  };

  const code = function (code, nowMs) {
    const version = code.version.slice(0, 8);
    const tile = {id: "code", title: "Code on the robot", tone: "", big: code.branch || version, lines: []};
    if (code.branch && code.version) {
      tile.lines.push(plain(version));
    }
    if (code.changed) {
      tile.lines.push(marked("With changes that are not committed"));
    }
    if (code.since) {
      tile.lines.push(quiet("On it for " + lasting(nowMs - Date.parse(code.since))));
    }
    return tile;
  };

  const check = function (check) {
    const tile = {id: "check", title: "Robot check", tone: "", lines: []};
    const notKnown = check.notKnown > 0 ? [quiet(count(check.notKnown, "thing is", "things are") + " not known")] : [];
    if (check.wrong === 0) {
      tile.big = "Nothing found";
      tile.lines.push(quiet(count(check.total, "thing", "things") + " looked at"), ...notKnown);
      return tile;
    }
    tile.tone = check.lines[0].state === "bad" ? "bad" : "look";
    tile.big = check.wrong + " to look at";
    check.lines.forEach((line) =>
      tile.lines.push({text: line.words, look: line.state === "bad" ? "mark bad" : "mark"}));
    if (check.wrong > check.lines.length) {
      tile.lines.push(quiet("and " + (check.wrong - check.lines.length) + " more"));
    }
    tile.lines.push(...notKnown);
    return tile;
  };

  const devices = function (devices) {
    const quietOnes = devices.quiet.length + devices.more;
    const tile = {id: "devices", title: "Field devices", tone: "", lines: []};
    if (quietOnes === 0) {
      tile.big = devices.total === 1 ? "The one is there" : "All " + devices.total + " are there";
      return tile;
    }
    tile.tone = "look";
    tile.big = quietOnes + " of " + devices.total + " quiet";
    devices.quiet.forEach((name) => tile.lines.push(marked(name)));
    if (devices.more > 0) {
      tile.lines.push(quiet("and " + devices.more + " more"));
    }
    return tile;
  };

  // Whether the cameras record. It says nothing about the robot, whose own tile does.
  const cameras = function (light) {
    const tile = {id: "cameras", title: "Cameras", tone: "", lines: []};
    if (light.state === "silent") {
      tile.tone = "look";
      tile.big = "Not recording";
      tile.lines.push(marked("The camera program does not answer"));
      return tile;
    }
    const wrong = light.state === "wrong";
    tile.big = light.records ? "Recording" : wrong ? "Look at them" : light.state === "saving" ? "Saving" :
      light.state === "off" ? "Recording is off" : "Ready to record";
    tile.tone = wrong ? "look" : "";
    tile.lines.push(plain(light.cameras < light.expected ? light.cameras + " of " + light.expected + " cameras" :
      count(light.cameras, "camera", "cameras")));
    light.lines.forEach((line) => tile.lines.push(marked(line.words)));
    if (light.more > 0) {
      tile.lines.push(quiet("and " + light.more + " more"));
    }
    return tile;
  };

  const computers = function (message) {
    const known = message.computers;
    const tile = {id: "computers", title: "New computer? Scan this", tone: "", lines: []};
    if (known && known.waiting > 0) {
      tile.tone = "look";
      tile.lines.push(marked(count(known.waiting, "computer waits", "computers wait") + " to be let in"));
    }
    if (known && known.waiting === 0 && known.letIn > 0) {
      const are = known.here === 1 ? " is here" : " are here";
      tile.lines.push(plain(known.here + " of " + known.letIn + " let in" + are));
    }
    if (message.join) {
      tile.qr = message.join.url;
      tile.lines.push(quiet(message.join.words.replace(/^http:\/\//, "")));
    } else {
      tile.title = "Computers for the robot";
    }
    return tile;
  };

  // tiles gives {main, other, foot}. passed is how long ago the message came, in milliseconds, and lost says that
  // Galaxia has been silent for too long: then nothing is said that somebody could take for how the robot is now.
  const tiles = function (message, passed, lost) {
    const nowMs = Date.parse(message.now) + passed;
    if (message.use === "event") {
      return {
        main: [{
          id: "match", title: "On the field", tone: lost ? "unknown" : "", big: lost ? "Not known" : message.match,
          lines: [],
        }],
        other: message.devices && !lost ? [devices(message.devices)] : [],
        foot: "At an event this screen shows nothing of the robots. Setup, Displays has the screens for an event.",
      };
    }
    const first = message.practice ? practice(message, passed, lost) : null;
    const second = message.robot ? robot(message, passed, lost) : null;
    const main = message.use === "practice" ? [first, second] : [second, first];
    main.push(battery(message, passed, lost));
    const other = lost ? [] : [
      message.check && check(message.check), message.code && code(message.code, nowMs),
      message.practice && message.practice.last && lastRun(message.practice.last, nowMs),
      message.cameras && cameras(message.cameras), message.devices && devices(message.devices),
      (message.join || message.computers) && computers(message),
    ];
    return {
      main: main.filter(Boolean), other: other.filter(Boolean),
      foot: "The robot as it says itself, a moment late. This screen stops nothing. " +
        "Look at the light on the robot before you go near it.",
    };
  };

  return {tiles, time, lasting};
})();

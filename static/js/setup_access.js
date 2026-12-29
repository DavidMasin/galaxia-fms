// The page Who can reach what: people and devices against what they reach, from /api/v1/access. A line opens a panel
// where each change is saved as it is made; an undo is the same press again.

$(function () {
  // Somebody who may let computers in, and not manage accounts, has only that part of the page.
  const everything = $("#accessPage").data("everything");
  let view = everything ? null : {}; // The last answer.
  let soughtCode = ""; // The code of one of many that wait.
  let computers = null; // Those that work on the robot, or null for somebody who may not let them in.
  const ends = {};      // Until when, as chosen for each computer that waits.
  const owners = {};    // Whose own it is, as chosen for each.
  let roles = {};       // The roles and permissions there are.
  let open = null;      // What the panel shows: {person: id} or {device: mac}.
  let saving = false;
  let refusal = "";     // Why the last change made outside the panel was refused.
  let sure = "";        // What waits for a second press, since it cuts robots off.
  let asked = 0;        // Counts the readings, so that an old answer does not cover a newer one.

  const icons = {yes: "bi-check-lg", no: "bi-dash", asks: "bi-person", open: "bi-unlock"};
  const make = function (tag, classes, text) {
    const node = $(document.createElement(tag)).addClass(classes || "");
    return text === undefined ? node : node.text(text);
  };
  const sentence = (text) => text ? text.charAt(0).toUpperCase() + text.slice(1).replace(/([^.!?])$/, "$1.") : "";

  const ask = async function (method, path, body) {
    let response;
    try {
      response = await fetch(path, {
        method: method, body: body && JSON.stringify(body), headers: body ? {"Content-Type": "application/json"} : {},
      });
    } catch (error) {
      throw new Error("Galaxia does not answer. Check that it is running on the field's computer.");
    }
    const answer = await response.json().catch(() => ({}));
    if (!response.ok) {
      throw new Error(sentence(answer.error) || "Galaxia answered " + response.status + ".");
    }
    return answer;
  };

  // --- The list ---

  const cell = function (label, level, text, limit) {
    const node = make("span", "access-cell access-" + level).attr("title", limit || null);
    // "no" and what is only a tick are left out on a phone, where a line would get too long.
    node.toggleClass("access-quiet", level === "no" && text !== "Kept out");
    return node.append(make("i", "bi " + icons[level]).attr("aria-hidden", "true"),
      make("span").append(make("span", "access-label", label + (text === "Yes" ? "" : ": ")),
        make("span", text === "Yes" ? "access-value" : "", text)));
  };

  const line = function (name, details, cells, press) {
    const node = make(press ? "button" : "div", "access-line").attr("style", "--columns: " + Math.max(cells.length, 1));
    const who = make("span", "access-who").append(make("span", "", name));
    if (details) {
      who.append(make("small", "", details));
    }
    node.append(who, cells);
    return press ? node.attr("type", "button").on("click", press) : node;
  };

  const head = (first, names) => make("div", "access-head").attr("style", "--columns: " + names.length)
    .append(make("span", "", first), names.map((name) => make("span", "", name)));

  // Which thing a permission opens, for "who reaches the robot" over people and devices alike.
  const permissionOf = {robot: "robot", field: "field_mode"};

  const wanted = function (words) {
    const search = $("#search").val().trim().toLowerCase();
    return !search || words.filter(Boolean).join(" ").toLowerCase().includes(search);
  };

  const personLine = function (person) {
    const cells = view.columns.map(function (column) {
      const may = !person.disabled && !person.pending && !person.ended && person.permissions.includes(column.id);
      return cell(shortName(column), may ? "yes" : "no", may ? "Yes" : "No");
    });
    const state = person.pending ? "waits for your answer" : person.disabled ? "turned off" :
      person.ended ? "ended" : person.endsAt ? "until " + when(person.endsAt) : "";
    const details = [person.roleName + (person.team ? " " + person.team : ""), state,
      [...new Set(person.devices)].join(", ")];
    return line(person.name, details.filter(Boolean).join(" · "), cells, () => show({person: person.id}));
  };

  const lower = (text) => text.charAt(0).toLowerCase() + text.slice(1);

  const shortNames = {
    run_matches: "Matches", score: "Scores", devices: "Devices", field_mode: "Field's mode", robot: "Robot",
    robot_code: "Robot code", let_in: "Lets in", settings: "Settings", accounts: "Accounts",
  };
  const shortName = (permission) => shortNames[permission.id] || permission.name;

  const deviceDetails = (device) => [
    device.person || (device.wifiOnly ? "Wi-Fi only" : ""), device.ip,
    device.port ? (device.wireless ? "Wi-Fi" : "port " + device.port) : "",
    device.ip === view.address ? "this is you" : "", device.endsAt ? "until " + when(device.endsAt) : "",
  ].filter(Boolean).join(" · ");

  const deviceLine = function (device) {
    if (device.fixed) {
      return line(device.name, [device.ip, device.fixed].filter(Boolean).join(" · "), [], null);
    }
    const cells = device.reach.map((reach) => cell(thing(reach.thing).name, reach.level, reach.text, reach.limit));
    return line(device.name, deviceDetails(device), cells, () => show({device: device.mac}));
  };

  const thing = (id) => view.network.things.find((known) => known.id === id);

  const draw = function () {
    if (!everything) {
      drawComputers();
      return;
    }
    $("#notes").empty().append(view.notes.map((note) => make("div", "alert alert-warning py-2").append(
      document.createTextNode(note.text + " "),
      note.link ? make("a", "alert-link", "Change it").attr("href", note.link) : "")));

    // A computer that asks to be guarded is answered here, after a look at its screen.
    drawComputers();
    const shown = computers ? computers.waiting.map((waiting) => waiting.key) : [];
    $("#notes").append((view.network ? view.network.asking : []).filter((asking) => !shown.includes(asking.key)).map((asking) =>
      make("div", "alert alert-info py-2 d-flex flex-wrap align-items-center gap-2").append(
        make("span", "me-auto", asking.name + " (" + asking.address + ") " + (asking.kind === "station" ?
          "asks to change the field from its driver station app. Let it in only if the app there shows the code " +
          asking.code + "." : "asks to be guarded. Let it in only if its screen shows the code " + asking.code +
          ", then answer Yes on it.")),
        make("button", "btn btn-sm btn-secondary", "Let it in").attr("type", "button")
          .on("click", () => answerAsking(asking.key, true)))));

    $("#watching").text(!view.signInRequired ? "" : view.openReading ?
      "Without an account, everybody on the field's network can watch: displays, results, reports, and what happened. " +
      "Accounts has the switch." : "Without an account, nobody sees anything.");
    const reaches = $("#reaches").val();
    const people = view.people.filter((person) => wanted([person.name, person.username, person.roleName]) &&
      (!reaches || !person.disabled && !person.pending && !person.ended &&
        person.permissions.includes(permissionOf[reaches])));
    $("#people").empty().append(people.length ? [head("", view.columns.map(shortName)), ...people.map(personLine)] :
      make("p", "text-secondary mb-0", view.people.length ? "Nobody." : "Nobody has an account yet."));
    $("#people").closest("section").toggleClass("d-none", !!reaches && !permissionOf[reaches]);

    drawDevices(reaches);

    const stations = view.network && !reaches ? view.network.stations : [];
    $("#stationsPart").toggleClass("d-none", !stations.length);
    $("#stations").empty().append(stations.map((station) => line(station.name,
      [station.nameNow ? "now called " + station.nameNow : "", station.address, station.here ? "" : "not running now",
        station.byAddress ? "also let in by its address, which another computer can copy" : ""]
        .filter(Boolean).join(" · "),
      [make("button", "btn btn-sm btn-secondary", "Take it off").attr({type: "button",
        "aria-label": "Take " + station.name + " off"}).on("click", () => answerAsking(station.key, false))], null)));

    $("#programsPart").toggleClass("d-none", !view.programs.length || !!reaches);
    $("#programs").empty().append(view.programs.map((program) => line(program.name,
      program.roleName + " · " + (program.lastUsedAt ? "last used " + when(program.lastUsedAt) : "never used"),
      [], null)));
  };

  // Computers that work on the robot: those that wait for a yes, and those that got one.
  const drawComputers = function () {
    $("#computersPart").toggleClass("d-none", !computers);
    if (!computers || $("#joining").find(":focus").is("select, input")) {
      return;
    }
    $("#joiningHow").text(computers.page ? "On a new computer, on the field's network, open " + computers.page +
      (computers.short ? " (or " + computers.short + ")" : "") + ". It shows what to do. " : "");
    if (computers.page) {
      $("#joiningHow").append($("<a>", {href: "/join/sign", target: "_blank", rel: "noopener"}).text("A sign with a code to scan"));
    }
    const press = (text, kind, act) => make("button", "btn btn-sm " + kind, text).attr("type", "button")
      .prop("disabled", saving).on("click", act);
    $("#joining").empty().append(computers.waiting.map(function (waiting) {
      const field = waiting.wants.includes("field_mode");
      const gives = !waiting.wants.includes("robot") ? "It can switch the field's mode. That gives it nothing in Galaxia." :
        "This computer can then put code on the robot and can drive it. " + (field ?
          "It can also switch the field's mode, because it is a driver station. That gives it nothing in Galaxia." :
          "That gives it nothing in Galaxia, and not the field's mode.");
      const robot = waiting.wants.includes("robot");
      const owner = owners[waiting.key] || "";
      const noEnd = computers.noEnd !== false;
      // Somebody's own laptop is remembered as long as the admin chose, unless something else is chosen here.
      const chosen = ends[waiting.key] ?? (owner ? "own" : "week");
      const ending = chosen === "own" && !owner ? "week" : chosen;
      const own = computers.ownLaptops;
      const until = make("select", "form-select form-select-sm w-auto").attr("aria-label", "Until when").append(
        [owner && ["own", "As their own laptop: " + lower(own.name)], ["week", "A week"], ["tonight", "Tonight, until 5:00"],
          noEnd && ["", "Until somebody takes it off"]].filter(Boolean).map((option) =>
          make("option", "", option[1]).val(option[0]))).val(ending)
        .on("change", function () {
          ends[waiting.key] = this.value;
          atTheEnd.toggleClass("d-none", !this.value);
        });
      const whose = robot && computers.people && computers.people.length ? make("select", "form-select form-select-sm w-auto")
        .attr("aria-label", "Whose laptop it is").append(make("option", "", "Nobody's own").val(""),
          computers.people.map((person) => make("option", "", person.name + "'s own laptop").val(person.username)))
        .val(owner).on("change", function () {
          owners[waiting.key] = this.value;
          delete ends[waiting.key];
          this.blur();
          drawComputers();
        }) : "";
      const atTheEnd = make("div", "small", "A quarter of an hour before its time ends there is a warning here and on that " +
        "computer, and one press gives it one more hour. While somebody drives from it then, it keeps the robot for a while: " +
        "an hour at most.").toggleClass("d-none", !ending);
      return make("div", "alert alert-info access-joining").append(
        make("div", "access-joining-words").append(
          make("strong", "", waiting.name + (waiting.wants.includes("robot") ? " asks to work on the robot" : " asks to be this field's driver station")),
          make("div", "access-code", waiting.code),
          make("div", "small", "Let it in only if its own screen shows this code." +
            (waiting.sameName ? " More than one computer asks with this name, so go by the code." : "")),
          make("div", "small", waiting.mayLetIn ? gives : waiting.why),
          waiting.mayLetIn && !waiting.station ? atTheEnd : ""),
        waiting.mayLetIn ? make("div", "d-flex flex-wrap gap-2").append(whose, waiting.station ? "" : until,
          press("No", "btn-secondary", () => answerComputer(waiting, {letIn: false})),
          press("Let it in", "btn-primary", () => answerComputer(waiting, {letIn: true, code: waiting.code,
            wants: waiting.wants, owner: owner,
            // A driver station has no end from an admin. From anybody else its owner's laptop time counts.
            ends: waiting.station && (noEnd || !owner) ? "" : ending}))) : "");
    }));
    // Many may ask, also one computer under many names. The one in front of you is found by its own screen.
    if (computers.more || soughtCode) {
      const box = make("input", "form-control form-control-sm w-auto").attr({type: "text", placeholder: "ABCD-EFGH",
        "aria-label": "The code on the computer's screen", autocomplete: "off"}).val(soughtCode);
      const seek = (code) => { soughtCode = code; read(); };
      $("#joining").append(make("div", "alert alert-info access-joining").append(
        make("div", "access-joining-words").append(
          make("strong", "", !soughtCode ? computers.more + " more wait" : computers.waiting.length ? "Found by its code" :
            "None that waits shows this code"),
          make("div", "small", "Type the code that is on the computer's own screen to find it.")),
        make("div", "d-flex flex-wrap gap-2").append(box, press("Find it", "btn-secondary", () => seek(box.val().trim())),
          soughtCode ? press("Show all", "btn-secondary", () => seek("")) : "")));
    }
    const lists = {on: "on the robot's list", waiting: "not on the robot's list yet", off: "the robot's list is off"};
    $("#computers").empty().append(computers.computers.length ? computers.computers.map(function (computer) {
      const sureOf = "computer " + computer.key;
      const details = [computer.state, computer.here ? computer.robotAddress : "", computer.here ? lists[computer.list] : "",
        computer.owner ? computer.ownerName + "'s own" : "", computer.until ? "until " + when(computer.until) : ""]
        .filter(Boolean).join(" · ");
      const node = line(computer.name, sure === sureOf ?
        "It loses the robot within seconds, also while it drives or puts code on it." : details, [], null);
      if (computer.ending) {
        node.find(".access-who").append(make("small", "access-ends", (computer.ending.asked ?
          "Somebody there asks for more time. " : "") + computer.ending.text));
      }
      const more = computer.ending ? press("One more hour", "btn-secondary", () => extendComputer(computer))
        .attr("aria-label", "One more hour for " + computer.name) : "";
      return node.append(make("div", "d-flex gap-2 ms-auto").append(sure === sureOf ? "" : more, sure === sureOf ? [
        press("Keep it", "btn-secondary", () => confirmFirst("")),
        press("Take it off", "btn-danger", () => answerComputer(computer, {letIn: false, confirm: true})),
      ] : press("Take it off", "btn-secondary", () => confirmFirst(sureOf)).attr("aria-label", "Take " + computer.name + " off")));
    }) : make("p", "text-secondary mb-0", "No computer was let in yet."));
  };

  const drawDevices = function (reaches) {
    drawRobotList();
    const problems = view.network ? view.network.problems : [
      sentence(view.devicesError) + " Without it, only people are shown.",
    ];
    $("#networkProblem").toggleClass("d-none", !problems.length).empty().append(problems.map((text) =>
      make("div", "", text)));
    if (!view.network) {
      $("#devices").empty();
      $("#awayPart, #fieldPart").addClass("d-none");
      return;
    }
    if ($("#reaches option").length === 1) {
      $("#reaches").append(view.network.things.filter((known) => known.id !== "computers").map((known) =>
        make("option", "", "Who reaches: " + known.name).val(known.id)));
    }
    const devices = view.network.devices.filter((device) =>
      wanted([device.name, device.ip, device.mac, device.person, device.vendor]) &&
      (!reaches || device.reach.some((reach) => reach.thing === reaches && reach.level !== "no")));
    const names = view.network.things.map((known) => known.name);
    const list = (lines) => lines.length ? [head("", names), ...lines.map(deviceLine)] :
      make("p", "text-secondary mb-0", "None.");
    const fixed = devices.filter((device) => device.fixed);
    const away = devices.filter((device) => !device.fixed && !device.online);
    $("#devices").empty().append(list(devices.filter((device) => !device.fixed && device.online)));
    $("#awayPart").toggleClass("d-none", !away.length);
    $("#away").empty().append(list(away));
    $("#fieldPart").toggleClass("d-none", !fixed.length);
    $("#fixed").empty().append(fixed.map(deviceLine));
  };

  // The robot's own list as a whole. Who is on it is chosen on each device's line.
  const robotActions = {prepare: "Set the robot up", on: "Switch the list on", off: "Switch the list off",
    look: "Look again"};

  const drawRobotList = function () {
    const list = view.network && view.network.robot;
    $("#robotList").toggleClass("d-none", !list).empty();
    if (!list) {
      return;
    }
    const press = (action) => changeRobotList({action: action});
    const button = (text, act) => make("button", "btn btn-sm btn-secondary", text).attr("type", "button")
      .prop("disabled", saving).on("click", act);
    const words = make("div", "access-robot-words").append(make("strong", "", "The robot: "),
      saving ? "Working on it. The robot can take a minute." : list.text);
    if (list.checked && !saving) {
      words.append(make("div", "small text-secondary", "Read from the robot at " + new Date(list.checked)
        .toLocaleTimeString([], {hour: "2-digit", minute: "2-digit", second: "2-digit"}) +
        ". What changed on the robot after that does not show yet."));
    }
    const buttons = make("div", "d-flex flex-wrap gap-2");
    if (sure === "robotOn" && list.actions.includes("on")) {
      const listed = view.network.devices.filter((device) =>
        device.reach.some((reach) => reach.thing === "robot" && reach.choice === "listed")).map((device) => device.name);
      words.append(make("div", "pt-1", listed.length ? "Only " + listed.join(", ") + " and the field's computer will " +
        "reach the robot. Every other device is cut off at once, also one that is driving." :
        "Nothing but the field's computer is on the list, so no driver station could drive the robot. Put the " +
        "computers that drive on it first: press their line below."));
      buttons.append(button(listed.length ? "Switch it on now" : "Switch it on anyway", () => changeRobotList({action: "on", confirm: true})),
        button("Cancel", () => confirmFirst("")));
    } else if (sure === "robotPrepare" && list.actions.includes("prepare")) {
      words.append(make("div", "pt-1", "This puts a small program on the robot, which starts with it and keeps the list."));
      buttons.append(button("Put it on the robot", () => press("prepare")), button("Cancel", () => confirmFirst("")));
    } else {
      const questions = {on: "robotOn", prepare: "robotPrepare"};
      buttons.append(list.actions.map((action) => button(robotActions[action] || action,
        () => questions[action] ? confirmFirst(questions[action]) : press(action))));
    }
    $("#robotList").append(words, buttons);
  };

  const confirmFirst = function (what) {
    sure = what;
    drawRobotList();
    drawComputers();
    drawPanel();
  };

  const when = (at) => new Date(at).toLocaleString([], {month: "short", day: "numeric", hour: "2-digit",
    minute: "2-digit"});

  // --- The panel ---

  const panel = new bootstrap.Offcanvas("#panel");
  document.getElementById("panel").addEventListener("hidden.bs.offcanvas", () => { open = null; sure = ""; });

  const say = (text, failed) => $("#said").text(text).toggleClass("failed", !!failed);

  const show = function (what) {
    open = what;
    sure = "";
    say("");
    drawPanel();
    panel.show();
  };

  const showProblem = () => $("#problem").toggleClass("d-none", !refusal).text(refusal);

  // Sends a change, and shows how things are afterwards: also when it was refused, so that no switch stands wrong.
  const change = async function (send) {
    if (saving) {
      return;
    }
    saving = true;
    refusal = "";
    sure = "";
    asked++;
    say("Saving…");
    if (view.network) {
      drawRobotList();
    }
    $("#panelBody").find("button, input, select").prop("disabled", true);
    try {
      const answer = await send();
      if (everything) {
        view = answer.people ? answer : await ask("GET", "/api/v1/access?robot=1");
      }
      say("Saved.");
    } catch (error) {
      say(error.message, true);
      refusal = open ? "" : error.message;
    }
    saving = false;
    showProblem();
    draw();
    drawPanel();
  };

  const changePerson = (person, body) => change(() => ask("PATCH", "/api/v1/accounts/" + person.id, body));
  const changeDevice = (device, body) => change(() =>
    ask("PATCH", "/api/v1/access/devices/" + encodeURIComponent(device.mac), body));

  const changeRobotList = (body) => change(() => ask("POST", "/api/v1/access/robot", body));

  const answerAsking = (key, letIn) => change(() =>
    ask("POST", "/api/v1/access/asking/" + encodeURIComponent(key), {letIn: letIn}));

  const answerComputer = (computer, body) => change(async function () {
    computers = await ask("POST", "/api/v1/computers/" + encodeURIComponent(computer.key), body);
    return {};
  });

  const extendComputer = (computer) => change(async function () {
    computers = await ask("POST", "/api/v1/computers/" + encodeURIComponent(computer.key) + "/extend", {hours: 1});
    return {};
  });

  const toggle = function (label, on, help, press) {
    const id = "toggle" + toggle.count++;
    const input = make("input", "form-check-input").attr({type: "checkbox", role: "switch", id: id}).prop("checked", on)
      .prop("disabled", !press).on("change", function () { press(this.checked); });
    return make("div", "access-choice").append(make("div", "form-check form-switch mb-0").append(input,
      make("label", "form-check-label", label).attr("for", id)), help ? make("div", "form-text", help) : "");
  };
  toggle.count = 0;

  const select = function (label, options, value, help, press) {
    const id = "select" + toggle.count++;
    const input = make("select", "form-select").attr("id", id).append(options.map((option) =>
      make("option", "", option.name).val(option.value).prop("disabled", !!option.disabled)));
    input.val(value).on("change", function () { press(this.value); });
    return make("div", "access-choice").append(make("label", "form-label mb-1", label).attr("for", id), input,
      help.filter(Boolean).map((text) => make("div", "form-text", text)));
  };

  // How long somebody or something has what is chosen; the FMS's clock decides what tonight is.
  const howLong = function (endsAt, help, press) {
    const options = [{value: "", name: "Until somebody changes it"}, {value: "tonight", name: "Tonight, until 5:00"},
      {value: "week", name: "A week"}];
    if (endsAt) {
      options.splice(1, 0, {value: "now", name: "Until " + when(endsAt)});
    }
    return select("For how long", options, endsAt ? "now" : "",
      [help, "It goes by the field computer's clock, which shows " + view.clock + "."], (value) => value !== "now" && press(value));
  };

  const drawPanel = function () {
    if (!open) {
      return;
    }
    const body = $("#panelBody");
    const top = body.scrollTop();
    if (open.person) {
      const person = view.people.find((other) => other.id === open.person);
      if (!person) {
        return panel.hide();
      }
      drawPerson(body, person);
    } else {
      const device = view.network && view.network.devices.find((other) => other.mac === open.device);
      if (!device) {
        return panel.hide();
      }
      drawDevice(body, device);
    }
    body.scrollTop(top);
  };

  // What an account always keeps when its role has it; the FMS refuses it too.
  const always = ["view", "stop", "stop_own"];

  const drawPerson = function (body, person) {
    $("#panelTitle").text(person.name);
    body.empty().append(make("p", "text-secondary mb-2", person.username),
      make("p", "", person.can));
    if (person.pending) {
      body.append(make("p", "", "This person asked for an account. Choose a role for them on the Accounts page."),
        make("a", "btn btn-primary", "Answer").attr("href", "/setup/users"));
      return;
    }
    body.append(toggle("Can sign in", !person.disabled, "", (on) => changePerson(person, {disabled: !on})));
    // A team account needs its number, which the Accounts page asks for.
    body.append(select("Role", (roles.roles || []).map((role) => ({
      value: role.id, name: role.name, disabled: role.id === "team" && !person.team,
    })), person.role, [((roles.roles || []).find((role) => role.id === person.role) || {}).description],
    (value) => changePerson(person, {role: value})));
    if (person.role === "admin") {
      body.append(make("p", "access-choice mb-0",
        "An admin can do everything. Choose another role to choose single things."));
      return;
    }
    body.append(howLong(person.endsAt, person.ended ? "That time is over: choose another to let them in again." :
      "Then the account stops by itself. It stays in the list.", (ends) => changePerson(person, {ends: ends})));
    // Nothing asks an account for these: the first three are decided for a device, and anybody may join the queue.
    const byDevice = ["network", "internet", "share", "queue_own"];
    body.append(make("p", "access-choice mb-0 form-text",
      "The internet and the shared folder are not decided for a person, but for each device."));
    (roles.permissions || []).filter((permission) => !byDevice.includes(permission.id)).forEach(function (permission) {
      const has = person.permissions.includes(permission.id);
      const role = person.rolePermissions.includes(permission.id);
      const kept = role && always.includes(permission.id);
      const help = kept ? "Always, with this role" : has && !role ? "Added for this person" :
        !has && role ? "Taken away from this person" : "";
      body.append(toggle(permission.name, has, help, kept ? null : (on) =>
        changePerson(person, {permissions: {[permission.id]: on}})));
    });
  };

  const drawDevice = function (body, device) {
    $("#panelTitle").text(device.name);
    body.empty().append(make("p", "text-secondary mb-2",
      [device.ip, device.mac, device.vendor].filter(Boolean).join(" · ")));
    if (device.person) {
      body.append(make("p", "mb-2", device.person + " is signed in on it."));
    }
    if (device.can) {
      body.append(make("p", "mb-2", device.can));
    }
    if (device.keptOutBy.length) {
      body.append(make("p", "mb-2", "It cannot open " + device.keptOutBy.join(", ") + "."));
    }
    const presets = make("div", "access-presets mb-2").append(view.network.presets.map((preset) =>
      make("button", "btn btn-secondary", preset.name).attr({type: "button", title: preset.text})
        .prop("disabled", preset.closes && !!device.needed)
        .on("click", () => changeDevice(device, {preset: preset.id}))));
    body.append(presets, device.needed ? make("p", "form-text", "It cannot be kept out. " + device.needed) : "");
    if (device.changed) {
      body.append(howLong(device.endsAt, "Then it is as everybody again. Its name and who may open it stay.",
        (ends) => changeDevice(device, {ends: ends})));
    }

    device.reach.forEach(function (reach) {
      const known = thing(reach.thing);
      if (reach.thing === "computers") {
        drawOpenedBy(body, device, reach, known);
        return;
      }
      if (reach.thing === "robot" && known.choices.length) {
        drawRobotChoice(body, device, reach);
        return;
      }
      if (!known.choices.length) {
        body.append(make("div", "access-choice").append(make("div", "", known.name),
          make("div", "text-secondary", reach.text), reach.limit ? make("div", "form-text", reach.limit) : ""));
        return;
      }
      const options = known.choices.filter((choice) => !choice.old || choice.value === reach.choice).map((choice) => ({
        value: choice.value, name: choice.name,
        disabled: choice.closes && !!device.needed && ["galaxia", "field"].includes(known.id) &&
          reach.choice !== choice.value,
      }));
      const now = reach.choice || known.choices[0].name === reach.text ? "" : "Now: " + reach.text.charAt(0).toLowerCase() + reach.text.slice(1) +
        (reach.fromPort ? ", from the rule of port " + reach.fromPort : "") + ".";
      body.append(select(known.name, options, reach.choice, [now, reach.limit],
        (value) => changeDevice(device, {things: {[known.id]: value}})));
    });

    if (view.network.signInPage) {
      body.append(toggle("Never ask it to sign in on the Wi-Fi", device.skipsSignIn,
        "For things with no browser of their own.", (on) => changeDevice(device, {skipsSignIn: on})));
    }
    const name = make("input", "form-control").attr({type: "text", id: "deviceName", maxlength: 60}).val(device.name);
    body.append(make("form", "access-choice").append(make("label", "form-label mb-1", "Name").attr("for", "deviceName"),
      make("div", "input-group").append(name, make("button", "btn btn-secondary", "Save").attr("type", "submit")))
      .on("submit", function (event) {
        event.preventDefault();
        changeDevice(device, {name: name.val()});
      }));
    if (view.network.signInPage && (device.person || device.wifiOnly)) {
      body.append(make("div", "access-choice").append(make("button", "btn btn-secondary w-100", "Sign it out")
        .attr("type", "button").on("click", () => changeDevice(device, {signOut: true}))));
    }
  };

  // Whether the device is on the robot's own list. Taking it off while the list is on may stop a robot that drives, so
  // that is pressed twice.
  const drawRobotChoice = function (body, device, reach) {
    const listed = reach.choice === "listed";
    const cuts = listed && view.network.robot.on;
    const send = () => changeDevice(device, {things: {robot: listed ? "" : "listed"}, confirm: cuts});
    const button = (text, act) => make("button", "btn btn-secondary", text).attr("type", "button").on("click", act);
    const part = make("div", "access-choice").append(make("div", "", "Robot"),
      make("div", "text-secondary", reach.text), reach.limit ? make("div", "form-text", reach.limit) : "");
    if (device.endsAt) {
      part.append(make("div", "form-text", "The robot's list does not end by itself. A device on it stays on it after " +
        when(device.endsAt) + ", until somebody takes it off."));
    }
    const buttons = make("div", "d-flex flex-wrap gap-2 pt-2");
    if (cuts && sure === "robotOff") {
      part.append(make("div", "pt-2", device.name + " is cut off from the robot at once, also while it drives."));
      buttons.append(button("Cut it off now", send), button("Cancel", () => confirmFirst("")));
    } else {
      buttons.append(button(listed ? "Take it off the robot's list" : "Put it on the robot's list",
        cuts ? () => confirmFirst("robotOff") : send));
    }
    body.append(part.append(buttons));
  };

  // Who may open this computer. The computer keeps it itself, so the page says whether it does.
  const drawOpenedBy = function (body, device, reach, known) {
    const opened = device.openedBy;
    if (!opened || !opened.setup && !opened.guarded && !reach.choice) {
      return;
    }
    const part = select("Who may open this computer", known.choices, reach.choice,
      [reach.limit, reach.choice && !opened.guarded && !opened.asking ? opened.setup : ""],
      (value) => changeDevice(device, {things: {computers: value}}));
    if (reach.choice === "chosen") {
      const others = view.network.devices.filter((other) => !other.fixed && other.mac !== device.mac &&
        (["computer", "ds"].includes(other.kind) || opened.from.includes(other.mac)));
      part.append(make("div", "pt-2").append(others.map((other) => toggle(
        [other.name, other.ip].filter(Boolean).join(" · "), opened.from.includes(other.mac), "",
        (on) => changeDevice(device, {computersFrom: on ? [...opened.from, other.mac] :
          opened.from.filter((mac) => mac !== other.mac)})))));
    }
    const wrong = opened.tried.filter((tried) => tried.in !== tried.should);
    part.append(wrong.map((tried) => make("div", "form-text", tried.name + (tried.in ? " tried and got in." :
      " tried and did not get in."))));
    if (opened.guarded) {
      part.append(make("button", "btn btn-sm btn-secondary mt-2", "Stop guarding it").attr("type", "button")
        .on("click", () => answerAsking(opened.key, false)));
    }
    body.append(part, drawTry(device));
  };

  // Whether one computer can open another now. The panel is drawn again every few seconds and a try takes longer, so
  // what was chosen and answered is kept here, by the computer to open.
  const tries = {};
  const drawTry = function (device) {
    const trying = tries[device.mac] = tries[device.mac] || {from: "", busy: false, failed: false, text: ""};
    const id = "tryFrom" + toggle.count++;
    const from = make("select", "form-select").attr("id", id).append(
      make("option", "", "The field's computer").val(""),
      view.network.devices.filter((other) => !other.fixed && other.online && other.mac !== device.mac &&
        ["computer", "ds"].includes(other.kind)).map((other) => make("option", "",
        [other.name, other.ip].filter(Boolean).join(" · ")).val(other.mac)));
    from.val(trying.from).prop("disabled", trying.busy).on("change", function () {
      Object.assign(trying, {from: this.value, text: "", failed: false});
      this.blur();
      drawPanel();
    });
    const press = async function () {
      Object.assign(trying, {busy: true, failed: false, text: "Trying. This takes up to half a minute…"});
      drawPanel();
      try {
        const result = await ask("POST", "/api/v1/access/try", {from: trying.from, to: device.mac});
        const answer = {yes: "Yes. ", no: "No. ", unknown: "Not known. "}[result.answer] || "";
        Object.assign(trying, {failed: !result.asChosen, text: (result.tried ? answer : "Not tried. ") + result.text});
      } catch (error) {
        Object.assign(trying, {failed: true, text: error.message});
      }
      trying.busy = false;
      drawPanel();
    };
    return make("div", "access-choice").append(
      make("label", "form-label mb-1", "Can another computer open it now?").attr("for", id),
      make("div", "input-group").append(from, make("button", "btn btn-secondary", "Try it").attr("type", "button")
        .prop("disabled", trying.busy).on("click", press)),
      make("div", "form-text" + (trying.failed ? " access-failed" : ""), trying.text).attr("role", "status"));
  };

  // --- Reading ---

  const read = async function () {
    if (saving || document.hidden) {
      return;
    }
    const number = ++asked;
    try {
      if (everything) {
        const answer = await ask("GET", "/api/v1/access?robot=1");
        if (number !== asked) {
          return;
        }
        view = answer;
      }
      // Not for everybody who may see this page, and not there in an older field app.
      computers = await ask("GET", "/api/v1/computers" + (soughtCode ? "?code=" + encodeURIComponent(soughtCode) : "")).catch(function (error) {
        if (!everything) {
          throw error;
        }
        return null;
      });
      if (number !== asked) {
        return;
      }
      showProblem();
      draw();
      // Not under the hand of whoever is choosing something in it.
      if (!$("#panelBody").find(":focus").is("select, input")) {
        drawPanel();
      }
    } catch (error) {
      if (number === asked) {
        $("#problem").removeClass("d-none").text(error.message);
      }
    }
  };

  $("#search").on("input", () => view && draw());
  $("#reaches").on("change", () => view && draw());

  $("#historyPart").on("toggle", async function () {
    if (!this.open) {
      return;
    }
    try {
      const answer = await ask("GET", "/api/v1/audit?limit=300");
      const entries = answer.entries.filter((entry) => /^(access|accounts|tokens|invites)\./.test(entry.action));
      $("#history").empty().append(entries.length ? entries.slice(0, 50).map((entry) => line(
        entry.detail || entry.action, [entry.who || "Somebody", when(entry.at), entry.ok ? "" : "refused"]
          .filter(Boolean).join(" · "), [], null)) : make("p", "text-secondary mb-0", "Nothing yet."));
    } catch (error) {
      $("#history").text(error.message);
    }
  });

  ask("GET", "/api/v1/roles").then(function (answer) {
    roles = answer;
    drawPanel();
  }, () => {}).then(read);
  setInterval(read, 5000);
});

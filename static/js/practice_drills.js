// The drills page. Galaxia checks what is saved; this only shows the fields that a kind of drill uses.

$(function () {
  const mayRun = document.getElementById("drills").dataset.mayRun === "true";
  const modal = new bootstrap.Modal("#drillModal");
  let known = {drills: [], removed: [], sensors: [], lamps: []};
  let editing = null;

  const say = text => $("#drillsMessage").text(practiceSentence(text));
  const load = () => practiceSend("GET", "/drills").then(function (answer) {
    known = answer;
    draw();
  }).catch(error => say(error.message));
  const press = (method, path, body) => {
    say("");
    return practiceSend(method, path, body).then(load).catch(error => say(error.message));
  };

  const button = (text, look, action) => $("<button type='button' class='btn btn-sm'></button>").addClass(look).text(text)
    .on("click", action);

  const draw = function () {
    $("#drillList").empty().append(known.drills.map(function (drill) {
      const card = $("<section class='card card-body'></section>").append(
        $("<h2 class='h5'></h2>").text(drill.name), $("<p class='text-secondary'></p>").text(drill.words));
      if (drill.kind === "targets") {
        card.append($("<p></p>").text(drill.targets.map(target => target.name).join(", ")));
      }
      if (mayRun) {
        card.append($("<div class='practice-tools mt-auto'></div>").append(
          button("Choose", "btn-secondary", () => {
            say("");
            practiceSend("POST", "/setup", {part: drill.part}).then(() => location.assign("/practice"))
              .catch(error => say(error.message));
          }),
          button("Change", "btn-secondary", () => edit(drill)),
          button("Remove", "btn-outline-danger", () => press("DELETE", "/drills/" + encodeURIComponent(drill.id)))));
      }
      return card;
    }));
    $("#drillsRemoved").toggleClass("d-none", known.removed.length === 0 || !mayRun);
    $("#drillsRemovedList").empty().append(known.removed.map(drill => button("Bring back " + drill.name, "btn-secondary",
      () => press("POST", "/drills/" + encodeURIComponent(drill.id) + "/restore"))));
  };

  // A sensor is chosen together with whether it turns on or off.
  const inputKey = input => input.device ? JSON.stringify([input.device, input.channel, input.off]) : "";
  const sensorOptions = function (select, chosen, nobody) {
    const options = [["", nobody]];
    known.sensors.forEach(function (sensor) {
      const away = sensor.online ? "" : " (not connected)";
      const key = off => inputKey({device: sensor.device, channel: sensor.channel, off: off});
      options.push([key(false), sensor.name + (sensor.type === "counter" ? " counts" : " turns on") + away]);
      if (sensor.type !== "counter") {
        options.push([key(true), sensor.name + " turns off" + away]);
      }
    });
    choose(select, options, inputKey(chosen));
  };
  // Keeps a device that is gone in the list, so that opening a drill does not change it unseen.
  const choose = function (select, options, value) {
    if (value && !options.some(option => option[0] === value)) {
      options.push([value, "A device that is gone"]);
    }
    select.empty().append(options.map(([key, text, disabled]) =>
      $("<option></option>").val(key).text(text).prop("disabled", Boolean(disabled) && key !== value))).val(value);
  };
  const readInput = function (value) {
    const [device, channel, off] = value ? JSON.parse(value) : ["", "", false];
    return {device: device, channel: channel, off: off};
  };

  const addTarget = function (target) {
    const number = $("#drillTargets").children().length + 1;
    const sensor = $("<select class='form-select' data-of='sensor' aria-label='Who sees the robot there'></select>");
    const lamp = $("<select class='form-select' data-of='lamp' aria-label='Its light'></select>");
    sensorOptions(sensor, target.sensor, "Seen by: a person presses");
    choose(lamp, [["", "Light: only the screen"]].concat(known.lamps.map(one => [JSON.stringify([one.device, one.channel]),
      one.name + (one.problem ? " (may be a motor)" : one.online ? "" : " (not connected)"), one.problem !== ""])),
    target.lamp.device ? JSON.stringify([target.lamp.device, target.lamp.channel]) : "");
    const row = $("<div class='drill-target'></div>").append(
      $("<div class='input-group'></div>").append(
        $("<input class='form-control' maxlength='20' required>").attr("aria-label", "Name of target " + number).val(target.name),
        $("<button type='button' class='btn btn-secondary' aria-label='Take this target away'><i class='bi bi-x-lg'></i></button>")
          .on("click", () => row.remove())),
      known.sensors.length > 0 || target.sensor.device ? sensor : null, known.lamps.length > 0 || target.lamp.device ? lamp : null);
    $("#drillTargets").append(row);
    return row;
  };
  const noInput = {device: "", channel: "", off: false}, noLamp = {device: "", channel: ""};
  const newTarget = name => ({name: name, sensor: noInput, lamp: noLamp});

  const kind = () => $("input[name=drillKind]:checked").val();
  const drawKind = function () {
    $("#drillForm [data-kinds]").each(function () {
      const used = this.dataset.kinds.split(" ").includes(kind());
      // A field that is not shown must not keep the form from being sent.
      $(this).toggleClass("d-none", !used).find("input, select").prop("disabled", !used);
    });
    $("#drillGoalLabel").text(kind() === "targets" ? "How many targets" : "How many cycles");
    $("#drillLengthLabel").text(["fastest", "targets"].includes(kind()) ? "Give up after" : "How long");
    const sensor = $("#drillCounter").val() !== "" && kind() !== "targets";
    $("#drillQuietBox").toggleClass("d-none", !sensor).find("input").prop("disabled", !sensor);
  };

  const edit = function (drill) {
    editing = drill;
    const now = drill || {name: "", kind: "cycles", seconds: 120, goal: 10, quietSec: 2, counter: noInput, targets: []};
    $("#drillTitle").text(drill ? "Change the drill" : "Make a drill");
    $("#drillError").text("");
    $("#drillChanged").toggleClass("d-none", !drill);
    $("#drillName").val(now.name);
    $("input[name=drillKind]").val([now.kind]);
    $("#drillGoal").val(now.goal || 10);
    $("#drillMinutes").val(Math.floor(now.seconds / 60));
    $("#drillSeconds").val(now.seconds % 60);
    $("#drillQuiet").val(now.kind === "targets" ? 2 : now.quietSec);
    sensorOptions($("#drillCounter"), now.counter, "A person presses");
    $("#drillTargets").empty();
    (now.targets.length > 0 ? now.targets : ["Left", "Middle", "Right"].map(newTarget)).forEach(addTarget);
    drawKind();
    modal.show();
  };

  $("#drillNew").on("click", () => edit(null));
  $("input[name=drillKind], #drillCounter").on("change", drawKind);
  $("#drillTargetAdd").on("click", () => addTarget(newTarget("")).find("input").trigger("focus"));
  $("#drillForm").on("submit", function (event) {
    event.preventDefault();
    const targets = kind() !== "targets" ? [] : $("#drillTargets").children().toArray().map(function (row) {
      const [device, channel] = JSON.parse($(row).find("[data-of=lamp]").val() || "[\"\", \"\"]");
      return {
        name: $(row).find("input").val(), sensor: readInput($(row).find("[data-of=sensor]").val()),
        lamp: {device: device, channel: channel},
      };
    });
    practiceSend("POST", "/drills", {
      id: editing ? editing.id : "", name: $("#drillName").val(), kind: kind(), goal: Number($("#drillGoal").val()),
      seconds: Number($("#drillMinutes").val()) * 60 + Number($("#drillSeconds").val()),
      counter: readInput(kind() === "targets" ? "" : $("#drillCounter").val()),
      quietSec: kind() === "targets" ? 0 : Number($("#drillQuiet").val()), targets: targets,
    }).then(function () {
      modal.hide();
      say("");
      return load();
    }).catch(error => $("#drillError").text(practiceSentence(error.message)));
  });
  load();
});

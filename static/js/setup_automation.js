// The Automation page. The server says everything in words and checks everything; this file draws it and collects what
// people fill in. A change is sent at once and the page is loaded again from the server afterwards.

$(function () {
  const base = "/setup/automation/";
  const switchable = ["digital", "relay"];
  let data = null;
  let status = null;
  let editing = null;   // {kind, previous, value}
  let script = [];

  const post = function (path, body) { return DevicePages.post(path.startsWith("/") ? path : base + path, body); };

  const badge = function (kind, text) { return $("<span class='badge'>").addClass("text-bg-" + kind).text(text); };

  const button = function (text, kind, action) {
    return $("<button type='button' class='btn'>").addClass("btn-" + kind).text(text).on("click", action);
  };

  const load = function () {
    return DevicePages.request("GET", base + "data").then(function (answer) {
      data = answer;
      $("#gameName").text(data.game + ", " + data.profile);
      $("#expressions").empty().append(data.expressions.map(function (choice) {
        return $("<option>").val(choice.id).text(choice.words);
      }));
      $("#sounds").empty().append((data.sounds || []).map(function (sound) { return $("<option>").val(sound); }));
      drawRules();
      drawParts();
      drawChecks();
      drawScript();
    }).catch(DevicePages.fail);
  };

  const problemsOf = function (kind, id) {
    return data.problems.filter(function (problem) { return problem.kind === kind && problem.id === id; });
  };

  const problemList = function (problems) {
    return problems.map(function (problem) {
      return $("<div class='small'>").addClass(problem.warning ? "text-warning" : "text-danger")
        .text((problem.step ? "Step " + problem.step + ": " : "") + problem.message);
    });
  };

  // ---------------------------------------------------------------------------------------------------------------
  // The lists

  const drawRules = function () {
    $("#rulesEmpty").toggleClass("d-none", data.config.automations.length > 0);
    $("#ruleList").empty().append(data.config.automations.map(function (rule) {
      const words = data.words[rule.id];
      const card = $("<div class='card rule mb-2'>").attr("data-id", rule.id).toggleClass("rule-off", !!rule.off);
      const name = rule.name || rule.id;
      const toggle = $("<input type='checkbox' class='form-check-input' role='switch'>").prop("checked", !rule.off)
        .attr("aria-label", name + " is on").on("change", function () {
          post("/api/v1/automations/" + rule.id + (this.checked ? "/on" : "/off")).catch(DevicePages.fail).then(load);
        });
      card.append($("<div class='d-flex flex-wrap align-items-center gap-2'>")
        .append($("<div class='form-check form-switch mb-0'>").append(toggle))
        .append($("<span class='rule-name'>").text(name)).append($("<span class='rule-state me-auto'>"))
        .append(button("Run now", "secondary", function () {
          post("/api/v1/automations/" + rule.id + "/run").catch(DevicePages.fail);
        })).append(button("Edit", "secondary", function () { editRule(rule); })));
      card.append($("<div class='mt-1'>").text(words.when));
      words.conditions.forEach(function (text) { card.append($("<div class='rule-condition'>").text(text)); });
      card.append($("<ol class='rule-steps'>").append(words.steps.map(function (text, i) {
        return $("<li>").text(rule.steps[i].together ? text + ", at the same time" : text);
      })));
      return card.append(problemList(problemsOf("automation", rule.id)));
    }));
    showStatus();
  };

  const showStatus = function () {
    if (status === null || data === null) {
      return;
    }
    const alerts = $("#pageAlerts").empty();
    const add = function (kind, text) {
      alerts.append($("<div class='alert py-2 mb-2'>").addClass("alert-" + kind).text(text));
    };
    if (status.broken) { add("danger", "The automations stopped working: " + status.broken); }
    if (status.loadError) { add("danger", status.loadError); }
    if (status.paused) { add("warning", "The automations are paused: none of them starts."); }
    $("#pauseAll").text(status.paused ? "Let them go on" : "Pause all");
    status.automations.forEach(function (rule) {
      const card = $("#ruleList .rule").filter(function () { return $(this).data("id") === rule.id; });
      const box = card.find(".rule-state").empty();
      if (rule.broken) {
        box.append(badge("danger", "Has mistakes"));
      } else if (rule.running) {
        box.append(badge("success", "Step " + rule.step + " of " + rule.steps));
      } else if (rule.failed) {
        box.append(badge("warning", "Failed")).append($("<span class='ms-2 small'>").text(rule.lastText));
      } else if (rule.lastTime) {
        box.append($("<span class='small text-secondary'>").text(rule.count + (rule.count === 1 ? " time" : " times") +
          ", last at " + new Date(rule.lastTime).toLocaleTimeString()));
      }
      card.find(".rule-steps li").removeClass("step-now").eq(rule.running ? rule.step - 1 : 1000).addClass("step-now");
    });
    status.checks.forEach(function (check) {
      const box = $("#checkList .rule").filter(function () { return $(this).data("id") === check.id; })
        .find(".rule-state").empty();
      box.append(check.ok ? badge("success", "OK now") : badge(check.onlyWarn ? "warning" : "danger", "Not so now"));
    });
  };

  const drawParts = function () {
    const known = {};
    data.config.movingParts.forEach(function (part) { known[part.output] = true; });
    // What a device itself says moves something is guarded too, with the usual limits.
    const parts = data.config.movingParts.concat(data.outputs.filter(function (output) {
      return output.moving && !known[output.ref];
    }).map(function (output) { return {output: output.ref, name: output.name, usual: true}; }));
    $("#partList").empty().append(parts.length === 0 ? $("<div class='card card-body text-secondary'>").text(
      "Nothing moves yet. An output that drives a motor, a solenoid or a valve belongs here.") :
        parts.map(function (part) {
      const lines = [];
      lines.push(part.during === "any" ? "Moves during a match, and between matches when a person starts it" :
        "Moves only during a match, or while a person holds its button");
      lines.push("At most " + (part.max_on || 10) + " seconds without a break" +
        (part.min_off ? ", then rests for " + part.min_off + " seconds" : ""));
      if (part.on_stop === "hold") { lines.push("Stays powered when everything is stopped"); }
      if (part.never_with) { lines.push("Never together with " + part.never_with.map(channelName).join(", ")); }
      const card = $("<div class='card rule mb-2'>").append($("<div class='d-flex flex-wrap align-items-center gap-2'>")
        .append($("<span class='rule-name me-auto'>").text(part.name || channelName(part.output)))
        .append(part.usual ? badge("secondary", "Usual limits") : "")
        .append(button("Edit", "secondary", function () { editPart(part); })));
      lines.forEach(function (text) { card.append($("<div class='rule-condition'>").text(text)); });
      return card.append(problemList(problemsOf("part", part.output)));
    }));
  };

  const drawChecks = function () {
    $("#checkList").empty().append(data.config.checks.length === 0 ? $("<div class='card card-body text-secondary'>")
      .text("No checks yet. For example: the field gate is closed, the stage is back at its start.") :
      data.config.checks.map(function (check) {
        return $("<div class='card rule mb-2'>").attr("data-id", check.id).toggleClass("rule-off", !!check.off)
          .append($("<div class='d-flex flex-wrap align-items-center gap-2'>")
            .append($("<span class='rule-name'>").text(check.name || check.id))
              .append($("<span class='rule-state me-auto'>"))
            .append(check.off ? badge("secondary", "Off") : "")
            .append(button("Edit", "secondary", function () { editCheck(check); })))
          .append($("<div class='rule-condition'>").text((check.only_warn ? "Warns unless " :
            "No match starts unless ") +
            check.that)).append(problemList(problemsOf("check", check.id)));
      }));
    showStatus();
  };

  const channelName = function (ref) {
    const channel = data.outputs.concat(data.inputs).find(function (one) { return one.ref === ref; });
    return channel ? channel.name : ref;
  };

  // ---------------------------------------------------------------------------------------------------------------
  // Fields of the forms. Each edits one key of an object, and drops the key when it is empty.

  let nextId = 0;

  const field = function (label, input, help, width) {
    const id = "field" + (++nextId);
    input.attr("id", id);
    return $("<div>").addClass(width || "col-md-6")
      .append($("<label class='form-label mb-1'>").attr("for", id).text(label)).append(input)
      .append(help ? $("<div class='form-text'>").text(help) : "");
  };

  const set = function (object, key, value) {
    if (value === "" || value === undefined || value === null || value === false || Number.isNaN(value)) {
      delete object[key];
    } else {
      object[key] = value;
    }
    changed();
  };

  const textInput = function (object, key, list) {
    return $("<input class='form-control' autocomplete='off'>").attr("list", list || null).val(object[key] || "")
      .on("input", function () { set(object, key, this.value); });
  };

  const numberInput = function (object, key, step) {
    return $("<input type='number' class='form-control' min='0'>").attr("step", step || "any").val(object[key])
      .on("input", function () { set(object, key, this.value === "" ? "" : Number(this.value)); });
  };

  // choices are {id, words}. then is called after a change, to draw the form again where its shape depends on it.
  const selectInput = function (object, key, choices, then) {
    const select = $("<select class='form-select'>").append(choices.map(function (choice) {
      return $("<option>").val(choice.id).text(choice.words);
    }));
    const value = object[key] === undefined ? "" : String(object[key]);
    if (value !== "" && !choices.some(function (choice) { return choice.id === value; })) {
      select.append($("<option>").val(value).text(value + " (not there now)"));
    }
    return select.val(value).on("change", function () {
      set(object, key, this.value);
      if (then) {
        then(this.value);
      }
    });
  };

  const checkbox = function (object, key, label, then) {
    const id = "field" + (++nextId);
    return $("<div class='form-check'>").append($("<input type='checkbox' class='form-check-input'>").attr("id", id)
      .prop("checked", !!object[key]).on("change", function () {
        set(object, key, this.checked);
        if (then) {
          then(this.checked);
        }
      })).append($("<label class='form-check-label'>").attr("for", id).text(label));
  };

  const channelChoices = function (channels, types, optional) {
    const list = channels.filter(function (channel) { return !types || types.includes(channel.type); })
      .map(function (channel) {
        return {id: channel.ref, words: channel.name + (channel.online ? "" : " (offline)")};
      });
    return [{id: "", words: optional ? "None" : list.length ? "Choose" : "No device has one yet"}].concat(list);
  };

  const expressionHelp = "Pick one from the list, or write an expression.";

  // ---------------------------------------------------------------------------------------------------------------
  // The editor

  const openEditor = function (kind, previous, value, title) {
    editing = {kind: kind, previous: previous, value: value};
    $("#editTitle").text(title);
    $("#editDelete").toggleClass("d-none", !previous);
    $("#editSave").toggleClass("d-none", kind === "gallery").text(kind === "template" ? "Add" : "Save");
    drawEditor();
    bootstrap.Modal.getOrCreateInstance("#editModal").show();
  };

  const copy = function (value) { return JSON.parse(JSON.stringify(value)); };

  const drawEditor = function () {
    const body = $("#editBody").empty();
    ({gallery: drawGallery, template: drawTemplate, automation: drawRule, part: drawPart, check: drawCheck})[
      editing.kind](body, editing.value);
    body.append("<div id='editProblems' class='mt-3'></div>");
    changed();
  };

  let draftTimer = null;

  // Anything in the form changed: an automation is checked and said in words while it is being written.
  const changed = function () {
    clearTimeout(draftTimer);
    if (editing === null || editing.kind !== "automation") {
      return;
    }
    const current = editing;
    draftTimer = setTimeout(function () {
      post("draft", {previous: current.previous, automation: current.value}).then(function (answer) {
        if (editing !== current) {
          return;
        }
        const words = answer.words;
        $("#inWords").empty().append($("<div>").text(words.when)).append(words.conditions.map(function (text) {
          return $("<div class='small text-secondary'>").text(text);
        })).append($("<ol class='mb-0'>").append(words.steps.map(function (text) { return $("<li>").text(text); })));
        $("#editProblems").empty().append(problemList(answer.problems));
      }).catch(function (error) {
        if (editing === current) {
          $("#editProblems").empty().append($("<div class='small text-danger'>").text(error.message));
        }
      });
    }, 300);
  };

  const drawGallery = function (body) {
    let group = "";
    let row = null;
    body.append($("<p>").text(
      "Pick what should happen and answer a few questions. You can change every detail later."));
    data.templates.forEach(function (template) {
      if (template.group !== group) {
        group = template.group;
        row = $("<div class='row g-2 mb-3'>");
        body.append($("<h6 class='mt-2'>").text(group)).append(row);
      }
      row.append($("<div class='col-md-6'>")
        .append($("<button type='button' class='card card-body template-card w-100'>")
        .append($("<strong>").text(template.title)).append($("<span class='small text-secondary'>")
          .text(template.description))
        .on("click", function () { openTemplate(template, {}); })));
    });
    body.append($("<h6 class='mt-2'>").text("Something else"))
      .append(button("Start from nothing", "secondary", function () { newRule(); }));
  };

  const openTemplate = function (template, answers) {
    template.fields.forEach(function (one) {
      if (answers[one.id] === undefined) {
        answers[one.id] = one.default || "";
      }
    });
    openEditor("template", "", {template: template, answers: answers}, template.title);
  };

  const drawTemplate = function (body, value) {
    body.append($("<p>").text(value.template.description));
    const row = $("<div class='row g-3'>").appendTo(body);
    const answers = value.answers;
    value.template.fields.forEach(function (one) {
      const label = one.label + (one.optional ? " (optional)" : "");
      let input;
      switch (one.kind) {
        case "output":
        case "input":
          input = selectInput(answers, one.id, channelChoices(one.kind === "output" ? data.outputs : data.inputs,
            one.types, one.optional));
          break;
        case "event":
          input = selectInput(answers, one.id, [{id: "", words: "Choose"}].concat(data.events));
          break;
        case "alliance":
          input = selectInput(answers, one.id, [{id: "", words: "Choose"}].concat(data.alliances));
          break;
        case "number":
          input = $("<input type='number' step='any' class='form-control'>").attr({min: one.min, max: one.max || null})
            .val(answers[one.id]).on("input", function () { answers[one.id] = this.value; });
          break;
        default:
          input = textInput(answers, one.id, one.kind === "sound" ? "sounds" : null);
      }
      row.append(field(label, input));
    });
    if (value.template.moving) {
      body.append($("<div class='alert alert-warning mt-3 mb-0'>")
        .text("This moves something. It is added to the moving " +
        "parts: it stops with every emergency stop and has a longest time it may move. Keep hands clear when you try " +
        "it."));
    }
  };

  const newRule = function () {
    openEditor("automation", "", {id: "", name: "", when: {event: "match.start"}, steps: [{}]}, "New automation");
  };

  const editRule = function (rule) { openEditor("automation", rule.id, copy(rule), "Edit automation"); };

  const triggerKinds = [
    {id: "event", words: "Something happens in the match"}, {id: "input", words: "A sensor or button changes"},
    {id: "becomes", words: "A condition becomes true"}, {id: "changes", words: "A value changes"},
    {id: "hand", words: "Only when a person presses its button"},
  ];

  const inputHappenings = {
    digital: [{id: "pressed", words: "turns on"}, {id: "released", words: "turns off"}],
    counter: [{id: "counted", words: "counts one"}, {id: "above", words: "goes above"}, {id: "below",
      words: "goes below"}],
    analog: [{id: "above", words: "goes above"}, {id: "below", words: "goes below"}],
    text: [{id: "read", words: "reads something"}],
  };

  const drawRule = function (body, rule) {
    const again = drawEditor;
    body.append($("<div class='row g-3'>")
      .append(field("Name", textInput(rule, "name"), "", "col-md-8"))
      .append(field("Alliance", selectInput(rule, "alliance", [{id: "", words: "None"}].concat(data.alliances)),
        "What \"own\" means in it.", "col-md-4")));

    body.append("<h5 class='mt-3'>When</h5>");
    const when = rule.when;
    const kind = {kind: ["event", "input", "becomes", "changes", "hand"].find(function (one) {
      return when[one] !== undefined && when[one] !== false;
    }) || "event"};
    const row = $("<div class='row g-3'>").appendTo(body);
    row.append(field("Starts when", selectInput(kind, "kind", triggerKinds, function (value) {
      rule.when = value === "hand" ? {hand: true} : {[value]: ""};
      if (value === "changes") { rule.when.to = "any"; }
      again();
    })));
    if (kind.kind === "event") {
      row.append(field("What happens", selectInput(when, "event", [{id: "", words: "Choose"}].concat(data.events))));
    } else if (kind.kind === "input") {
      const channel = data.inputs.find(function (one) { return one.ref === when.input; });
      row.append(field("Sensor or button", selectInput(when, "input", channelChoices(data.inputs), function (ref) {
        const chosen = data.inputs.find(function (one) { return one.ref === ref; });
        const happenings = inputHappenings[chosen ? chosen.type : "digital"] || inputHappenings.analog;
        rule.when = {input: ref, is: happenings[0].id};
        again();
      })));
      if (channel) {
        row.append(field("What it does", selectInput(when, "is", inputHappenings[channel.type] ||
           inputHappenings.analog, again)));
        if (when.is === "above" || when.is === "below") {
          row.append(field("Value", $("<input type='number' step='any' class='form-control'>").val(when.than)
            .on("input", function () {
              when.than = this.value === "" ? undefined : Number(this.value);
              changed();
            }))).append(field("Margin", numberInput(when, "margin"),
              "How far back it must go before it counts again."));
        } else if (when.is === "read") {
          row.append(field("Only this text", textInput(when, "text")));
        }
        if (when.is !== "counted" && when.is !== "read") {
          row.append(field("Must stay so for (seconds)", numberInput(when, "for")));
        }
        if (channel.type === "digital") {
          row.append($("<div class='col-12'>").append(checkbox(when, "person",
            "A person presses it (moving parts may then move between matches too)")));
        }
      }
    } else if (kind.kind === "becomes") {
      row.append(field("Condition", textInput(when, "becomes", "expressions"), expressionHelp, "col-12"))
        .append(field("Must stay so for (seconds)", numberInput(when, "for")));
    } else if (kind.kind === "changes") {
      row.append(field("Value", textInput(when, "changes", "expressions"),
        "For example own.score, with an alliance chosen."))
        .append(field("Which way", selectInput(when, "to", [{id: "any", words: "Any change"}, {id: "up",
          words: "Goes up"},
          {id: "down", words: "Goes down"}])));
    }
    body.append($("<div class='mt-2'>").append(checkbox(rule, "button", "Button on the Field control page")));

    body.append("<h5 class='mt-3'>Do this</h5>");
    rule.steps.forEach(function (step, i) { body.append(drawStep(rule, step, i)); });
    body.append(button("Add step", "secondary", function () { rule.steps.push({}); again(); }));

    const details = $("<details class='mt-3'>").prop("open", !!editing.details).on("toggle", function () {
      editing.details = this.open;
    }).append("<summary class='py-2'>More conditions</summary>").appendTo(body);
    const more = $("<div class='row g-3'>").appendTo(details);
    const phases = $("<div class='d-flex flex-wrap gap-3'>");
    data.phases.forEach(function (phase) {
      const box = {on: (rule.phases || []).includes(phase.id)};
      phases.append(checkbox(box, "on", phase.words, function (on) {
        const others = (rule.phases || []).filter(function (id) { return id !== phase.id; });
        set(rule, "phases", on ? others.concat(phase.id) : others.length ? others : "");
      }));
    });
    more.append($("<div class='col-12'>").append("<div class='form-label mb-1'>Only during (none means any time)</div>")
      .append(phases))
      .append(field("Only if", textInput(rule, "if", "expressions"), expressionHelp))
      .append(field("Ends as soon as this is not true", textInput(rule, "while", "expressions"), expressionHelp))
      .append(field("Started again while it runs", selectInput(rule, "again", [{id: "", words: "Starts over"},
        {id: "ignore", words: "Goes on, ignores it"}])))
      .append(field("At most once every (seconds)", numberInput(rule, "cooldown"), "", "col-md-3"))
      .append(field("Do the steps (times)", numberInput(rule, "repeat", 1), "", "col-md-3"))
      .append($("<div class='col-12'>")
        .append(checkbox(rule, "during_stop", "Goes on while a stop is pressed (moving parts still stay still)"))
        .append(checkbox(rule, "every_game", "Keep it for every game played on this field")));

    body.append("<h5 class='mt-3'>In words</h5><div class='in-words' id='inWords'></div>");
  };

  const stepKinds = [
    {id: "output", words: "Use an output"}, {id: "sound", words: "Play a sound on the audience display"},
    {id: "wait", words: "Wait"}, {id: "say", words: "Tell the scorekeeper"}, {id: "field",
      words: "Do something with the field"},
  ];

  const durations = [
    {id: "for", words: "For some seconds"}, {id: "until", words: "Until something is true"},
    {id: "stay", words: "Until this automation ends"},
  ];

  const drawStep = function (rule, step, i) {
    const again = drawEditor;
    const box = $("<div class='step'>");
    const kind = {kind: ["output", "sound", "wait", "say", "field"].find(function (one) { return one in step; }) || ""};
    const replace = function (value) { rule.steps[i] = value; again(); };
    const move = function (to) {
      rule.steps.splice(to, 0, rule.steps.splice(i, 1)[0]);
      delete rule.steps[0].together;
      again();
    };
    const head = $("<div class='d-flex align-items-center gap-2 mb-2'>").append($("<strong class='me-auto'>")
      .text("Step " + (i + 1)));
    if (i > 0) {
      head.append(button("Up", "secondary btn-sm", function () { move(i - 1); }));
    }
    head.append(button("Remove", "outline-danger btn-sm", function () {
      rule.steps.splice(i, 1);
      if (rule.steps.length > 0) { delete rule.steps[0].together; }
      again();
    }));
    const row = $("<div class='row g-3'>");
    row.append(field("What", selectInput(kind, "kind", [{id: "", words: "Choose"}].concat(stepKinds), function (value) {
      replace(value === "wait" ? {wait: true, for: 1} : value === "" ? {} : {[value]: ""});
    })));
    if (kind.kind === "sound") {
      row.append(field("Sound", textInput(step, "sound", "sounds")));
    } else if (kind.kind === "say") {
      row.append(field("Message", textInput(step, "say")));
    } else if (kind.kind === "field") {
      row.append(field("Do", selectInput(step, "field", [{id: "", words: "Choose"}].concat(data.fieldActions))));
    } else if (kind.kind === "output") {
      const channel = data.outputs.find(function (one) { return one.ref === step.output; });
      row.append(field("Output", selectInput(step, "output", channelChoices(data.outputs), function (ref) {
        const chosen = data.outputs.find(function (one) { return one.ref === ref; });
        const next = {output: ref};
        if (chosen && chosen.type === "led_strip") {
          Object.assign(next, {look: {p: "solid", c: ["#ffffff"]}, for: 2});
        } else if (chosen && chosen.type === "display") {
          Object.assign(next, {text: "", for: 5});
        } else if (chosen && chosen.type !== "sound") {
          Object.assign(next, {level: "1", for: 2});
        }
        replace(next);
      })));
      drawOutput(row, step, channel ? channel.type : "", again);
    }
    if (kind.kind === "wait" || kind.kind === "output" && step.output && !("play" in step)) {
      const channel = data.outputs.find(function (one) { return one.ref === step.output; });
      if (!channel || channel.type !== "sound") {
        drawDuration(row, step, kind.kind, again);
      }
    }
    if (i > 0) {
      row.append($("<div class='col-12'>").append(checkbox(step, "together",
        "At the same time as the step before it")));
    }
    return box.append(head, row);
  };

  const drawOutput = function (row, step, type, again) {
    if (switchable.includes(type)) {
      const show = {as: step.look && step.look.p === "blink" ? "blink" : step.level === "0" ? "0" :
        step.level === "1" ? "1" : "x"};
      const choices = [{id: "1", words: "On"}, {id: "blink", words: "Blinking"}, {id: "0", words: "Off"}];
      if (show.as === "x") {
        choices.push({id: "x", words: "By an expression"});
      }
      row.append(field("Shows", selectInput(show, "as", choices, function (value) {
        delete step.look;
        step.level = value === "blink" ? "1" : value;
        if (value === "blink") { step.look = {p: "blink", ms: 600}; }
        again();
      })));
      if (show.as === "x") { row.append(field("Expression", textInput(step, "level", "expressions"))); }
      if (step.look) { row.append(field("One blink (milliseconds)", numberInput(step.look, "ms", 50))); }
    } else if (type === "pwm") {
      row.append(field("Level, from 0 to 1", textInput(step, "level"), "A number or an expression."));
    } else if (type === "display") {
      row.append(field("Text", textInput(step, "text"), "An expression between braces is filled in: {own.score}"));
    } else if (type === "sound") {
      row.append(field("Sound on the device", textInput(step, "play")));
    } else if (type === "led_strip") {
      const look = step.look = step.look || {p: "solid", c: ["#ffffff"]};
      row.append(field("Pattern", selectInput(look, "p", ["solid", "blink", "pulse", "chase", "rainbow", "progress",
        "off"]
        .map(function (id) { return {id: id, words: id.charAt(0).toUpperCase() + id.slice(1)}; }), function (pattern) {
          if (pattern === "off" || pattern === "rainbow") { delete look.c; } else { look.c = look.c || ["#ffffff"]; }
          if (pattern !== "progress") { delete look.v; }
          again();
        })));
      if (look.c) {
        const colour = {is: look.c[0] === "alliance" ? "alliance" : "own"};
        row.append(field("Colour", selectInput(colour, "is", [{id: "own", words: "This one"},
          {id: "alliance", words: "The alliance's"}], function (value) {
          look.c[0] = value === "alliance" ? "alliance" : "#ffffff";
          again();
        }), "", "col-md-3"));
        if (colour.is === "own") {
          row.append(field("Pick", $("<input type='color' class='form-control form-control-color'>").val(look.c[0])
            .on("input", function () { look.c[0] = this.value; changed(); }), "", "col-md-3"));
        }
      }
      if (look.p === "progress") { row.append(field("How full, from 0 to 1", textInput(look, "v", "expressions"))); }
      if (!["solid", "off", "progress"].includes(look.p)) {
        row.append(field("One round (milliseconds)", numberInput(look, "ms", 50)));
      }
    }
  };

  const drawDuration = function (row, step, kind, again) {
    const length = {is: step.stay ? "stay" : "until" in step ? "until" : "for"};
    row.append(field("How long", selectInput(length, "is", kind === "wait" ? durations.slice(0, 2) : durations,
      function (value) {
      delete step.stay;
      delete step.until;
      delete step.late;
      if (value === "stay") { step.stay = true; delete step.for; } else { step.for = step.for || 2; }
      if (value === "until") { step.until = ""; }
      again();
    })));
    if (length.is === "until") {
      row.append(field("Until", textInput(step, "until", "expressions").off("input").on("input", function () {
        step.until = this.value;
        changed();
      }), expressionHelp)).append(field("If it takes longer", selectInput(step, "late", [
        {id: "", words: "Stop and say so"}, {id: "go_on", words: "Go on with the next step"}])));
    }
    if (length.is !== "stay") {
      row.append(field(length.is === "until" ? "At most (seconds)" : "Seconds", numberInput(step, "for")));
    }
  };

  const editPart = function (part) {
    const value = copy(part);
    delete value.usual;
    openEditor("part", part.usual ? "" : part.output, value, "Moving part");
  };

  const drawPart = function (body, part) {
    const outputs = data.outputs.filter(function (one) { return switchable.includes(one.type) || one.type === "pwm"; });
    const output = outputs.find(function (one) { return one.ref === part.output; });
    if (!output || output.type !== "pwm") {
      delete part.on_stop;
    }
    body.append($("<div class='row g-3'>")
      .append(field("Output", selectInput(part, "output", channelChoices(outputs), drawEditor)))
      .append(field("Name", textInput(part, "name")))
      .append(field("May move", selectInput(part, "during", [
        {id: "", words: "Only during a match"}, {id: "any", words: "Also between matches, when a person starts it"}])))
      .append(field("Longest time without a break (seconds)", numberInput(part, "max_on"), "10 if empty.", "col-md-3"))
      .append(field("Rest after it (seconds)", numberInput(part, "min_off"), "", "col-md-3"))
      .append(output && output.type === "pwm" ? field("When everything is stopped", selectInput(part, "on_stop", [
        {id: "", words: "Power off"}, {id: "hold", words: "Keep it as it is"}]),
      "Keep it only for a servo, which would travel if it lost its signal.") : "")
      .append(field("Never together with", $("<select multiple class='form-select'>").append(
        outputs.filter(function (one) { return one.ref !== part.output; }).map(function (one) {
          return $("<option>").val(one.ref).text(one.name);
        })).val(part.never_with || []).on("change", function () {
        set(part, "never_with", $(this).val().length ? $(this).val() : "");
      }), "For example the two directions of one motor.")));
  };

  const editCheck = function (check) { openEditor("check", check.id, copy(check), "Check before a match"); };

  const drawCheck = function (body, check) {
    body.append($("<div class='row g-3'>")
      .append(field("Name", textInput(check, "name")))
      .append(field("What must be true", textInput(check, "that", "expressions"), expressionHelp))
      .append(field("What to say when it is not", textInput(check, "say"), "", "col-12"))
      .append($("<div class='col-12'>")
        .append(checkbox(check, "only_warn", "Only warn, the match may start anyway"))
        .append(checkbox(check, "off", "Switched off"))));
  };

  $("#editSave").on("click", function () {
    const value = editing.value;
    let sent;
    if (editing.kind === "template") {
      sent = post("templates/" + value.template.id, {answers: Object.fromEntries(
        Object.entries(value.answers).map(function (one) { return [one[0], String(one[1])]; }))});
    } else {
      sent = post("save", {previous: editing.previous, [editing.kind]: value});
    }
    const save = $(this).prop("disabled", true);
    sent.then(function () {
      bootstrap.Modal.getOrCreateInstance("#editModal").hide();
      return load();
    }).catch(function (error) {
      $("#editProblems").empty().append($("<div class='alert alert-danger py-2 mb-0'>").text(error.message));
      $("#editProblems")[0].scrollIntoView({block: "nearest"});
    }).finally(function () { save.prop("disabled", false); });
  });

  $("#editDelete").on("click", function () {
    if (!confirm("Delete it?")) {
      return;
    }
    post("delete/" + editing.kind, {previous: editing.previous}).then(function () {
      bootstrap.Modal.getOrCreateInstance("#editModal").hide();
      return load();
    }).catch(DevicePages.fail);
  });

  $("#editModal").on("hidden.bs.modal", function () { editing = null; });

  // ---------------------------------------------------------------------------------------------------------------
  // The dry run

  const scriptKinds = [
    {id: "input", words: "A sensor or button is pressed"}, {id: "button", words: "An automation's button is pressed"},
    {id: "stop", words: "A field stop is pressed"}, {id: "release", words: "The stop is released"},
    {id: "allow", words: "A person lets things move again"}, {id: "abort", words: "The match is aborted"},
    {id: "offline", words: "A device loses its connection"}, {id: "online", words: "A device comes back"},
  ];

  const drawScript = function () {
    const devices = [];
    data.inputs.concat(data.outputs).forEach(function (channel) {
      const id = channel.ref.split("/")[0];
      if (!devices.some(function (one) { return one.id === id; })) {
        devices.push({id: id, words: channel.device || id});
      }
    });
    const lists = {
      input: channelChoices(data.inputs), offline: devices, online: devices,
      button: data.config.automations.map(function (rule) { return {id: rule.id, words: rule.name || rule.id}; }),
    };
    $("#scriptList").empty().append(script.map(function (item, i) {
      const line = $("<div class='d-flex flex-wrap align-items-center gap-2 mb-2'>").append("<span>At</span>")
        .append($("<input type='number' class='form-control script-time' step='any'>")
          .attr("aria-label", "Seconds into the match")
          .val(item.at).on("input", function () { item.at = Number(this.value); })).append("<span>s</span>")
        .append(selectInput(item, "kind", scriptKinds, function () { item.which = ""; drawScript(); })
          .addClass("w-auto").attr("aria-label", "What happens"));
      if (lists[item.kind]) {
        line.append(selectInput(item, "which", [{id: "",
          words: "Choose"}].concat(lists[item.kind].filter(function (one) {
          return one.id !== "";
        }))).addClass("w-auto").attr("aria-label", "Which one"));
      }
      return line.append(button("Remove", "outline-danger", function () { script.splice(i, 1); drawScript(); }));
    }));
  };

  $("#addScript").on("click", function () {
    script.push({at: 5, kind: "input", which: ""});
    drawScript();
  });

  $("#playMatch").on("click", function () {
    const items = script.filter(function (item) {
      return item.which || !["input", "button", "offline", "online"].includes(item.kind);
    }).map(function (item) {
      return ["input", "button", "offline", "online"].includes(item.kind) ? {at: item.at, [item.kind]: item.which} :
        {at: item.at, field: item.kind};
    });
    const play = $(this).prop("disabled", true).text("Playing");
    post("dry_run", {script: items, pressAll: $("#pressAll").prop("checked")}).then(drawDryRun).catch(DevicePages.fail)
      .finally(function () { play.prop("disabled", false).text("Play a match"); });
  });

  const clock = function (seconds) {
    const whole = Math.abs(Math.round(seconds * 10) / 10);
    const minutes = Math.floor(whole / 60);
    const rest = (whole - minutes * 60).toFixed(whole % 1 ? 1 : 0).padStart(whole % 1 ? 4 : 2, "0");
    return (seconds < 0 ? "-" : "") + minutes + ":" + rest;
  };

  const lookColour = function (command) {
    return command && command.c && command.c.length ? command.c[0] :
      command && command.p === "rainbow" ? "linear-gradient(90deg, red, orange, yellow, green, blue, violet)" : null;
  };

  const drawDryRun = function (result) {
    const box = $("#dryResult").empty();
    const length = result.to - result.from;
    const place = function (from, to) {
      return {left: (from - result.from) / length * 100 + "%", width: (to - from) / length * 100 + "%"};
    };
    result.problems.forEach(function (text) { box.append($("<div class='alert alert-danger py-2 mb-2'>")
      .text(text)); });
    if (result.unused.length > 0) {
      const names = result.unused.map(function (id) {
        const rule = data.config.automations.find(function (one) { return one.id === id; });
        return rule ? rule.name || rule.id : id;
      });
      box.append($("<div class='alert alert-warning py-2 mb-2'>").text("Never started in this match: " +
        names.join(", ")));
    }
    const line = $("<div class='timeline'>");
    const phases = $("<div class='track phases'>").append(result.phases.map(function (phase) {
      return $("<div class='span'>").css(place(phase.from, phase.to)).text(phase.name).attr("title", phase.name);
    }));
    line.append("<div class='track-name'>Match</div>").append(phases);
    result.outputs.forEach(function (track) {
      const spans = track.spans.filter(function (span) { return span.on; }).map(function (span) {
        const colour = lookColour(span.command);
        const bar = $("<div class='span'>").css(place(span.from, span.to))
          .attr("title", clock(span.from) + " to " + clock(span.to) + (span.command && span.command.p ? ", " +
            span.command.p : "") +
            (span.command && span.command.text ? ", " + span.command.text : ""));
        return colour ? bar.css("background", colour) : bar.addClass(track.moving ? "moves" : "lit");
      });
      line.append($("<div class='track-name'>").text(track.name).attr("title", track.name))
        .append($("<div class='track'>").append(spans));
    });
    const axis = $("<div class='axis'>");
    const every = length > 100 ? 30 : length > 40 ? 10 : 5;
    for (let at = Math.ceil(result.from / every) * every; at < result.to; at += every) {
      axis.append($("<span>").css("left", (at - result.from) / length * 100 + "%").text(clock(at)));
    }
    line.append("<div></div>").append(axis);
    const events = $("<div class='automation-log'>").append(result.events.map(function (event) {
      return $("<div class='entry'>").append($("<span class='when'>").text(clock(event.at)))
        .append($("<span>").toggleClass("text-danger", event.kind === "problem")
          .append(event.name ? $("<strong>").text(event.name + ": ") : "")
          .append(document.createTextNode((event.kind === "sound" ? "Sound " : "") + event.text)));
    }));
    box.append($("<div class='card card-body mb-3'>").append(line))
      .append($("<div class='card card-body'>").append("<h5>What happened</h5>").append(events));
  };

  $("#rehearse").on("click", function () {
    if (confirm("This plays a real match on the field: lights, sounds and moving parts work, and every robot is " +
      "bypassed. Is everyone off the field?")) {
      post("rehearsal").then(function () { window.location = "/field_control"; }).catch(DevicePages.fail);
    }
  });

  // ---------------------------------------------------------------------------------------------------------------
  // The rest of the page

  $("#addAutomation").on("click", function () { openEditor("gallery", "", {}, "Add automation"); });
  $("#addPart").on("click", function () { openEditor("part", "", {output: "", name: ""}, "Moving part"); });
  $("#addCheck").on("click", function () {
    openEditor("check", "", {id: "", name: "", that: ""}, "Check before a match");
  });
  $("#pauseAll").on("click", function () {
    post("/api/v1/automations/" + (status && status.paused ? "resume" : "pause")).catch(DevicePages.fail);
  });
  $("#importButton").on("click", function () { $("#importFile").trigger("click"); });
  $("#importFile").on("change", function () {
    const file = this.files[0];
    this.value = "";
    if (!file || !confirm("Replace every automation of this game and every check with those of " + file.name + "?")) {
      return;
    }
    file.text().then(function (text) { return post("import", {yaml: text}); }).then(function () {
      DevicePages.notify("Imported.", "success");
      return load();
    }).catch(DevicePages.fail);
  });

  let revision = null;
  new CheesyWebsocket("/field_control/websocket", {
    may: function () {},
    status: function (event) {
      status = event.data;
      // Someone else changed something, or a device came with new channels.
      if (revision !== null && revision !== status.revision && editing === null) {
        load();
      }
      revision = status.revision;
      showStatus();
    },
    log: function (event) {
      const entries = event.data || [];
      $("#log").empty().append(entries.map(function (entry) {
        return $("<div class='entry'>").append($("<span class='when'>").text(new Date(entry.time).toLocaleTimeString()))
          .append($("<span>").append(entry.name ? $("<strong>").text(entry.name + ": ") : "")
            .append(document.createTextNode(entry.text)));
      }));
      if (entries.length === 0) {
        $("#log").append("<span class='text-secondary'>Nothing yet.</span>");
      }
    },
  }, {
    open: function () { $("#feedStatus").addClass("d-none"); },
    close: function () { $("#feedStatus").removeClass("d-none"); },
  });

  load().then(function () {
    // Another page can offer a ready-made automation for a device: ?add=<template>&<question>=<answer>.
    const query = new URLSearchParams(window.location.search);
    const template = data && data.templates.find(function (one) { return one.id === query.get("add"); });
    if (template) {
      const answers = {};
      template.fields.forEach(function (one) {
        if (query.has(one.id)) { answers[one.id] = query.get(one.id); }
      });
      openTemplate(template, answers);
    }
  });
});

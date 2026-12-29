// The batteries of the robot: all of them, one of them, and the labels. What people entered goes in as text, never as HTML.

$(function () {
  const {icon, make} = RobotShared;
  const failed = (error) => $("#batteryFailed").text(error ? error.message : "").toggleClass("d-none", !error);

  const ask = async function (method, path, body) {
    let response;
    try {
      response = await fetch("/api/v1/batteries" + path, {
        method: method, body: body && JSON.stringify(body), headers: body ? {"Content-Type": "application/json"} : {},
        signal: AbortSignal.timeout(20000),
      });
    } catch (error) {
      throw new Error("Galaxia does not answer. Check that it is running on the field's computer.");
    }
    const answer = await response.json().catch(() => ({}));
    if (!response.ok) {
      const text = answer.error || "Galaxia answered " + response.status;
      throw new Error(text.charAt(0).toUpperCase() + text.slice(1) + ".");
    }
    return answer;
  };

  // --- Words ---

  const span = function (seconds) {
    const minutes = Math.floor(seconds / 60);
    if (minutes < 1) {
      return Math.round(seconds) + " s";
    }
    return minutes < 60 ? minutes + " min" : minutes < 2880 ? Math.floor(minutes / 60) + " h " + minutes % 60 + " min" :
      Math.floor(minutes / 1440) + " days";
  };
  const ago = (time) => span(Math.max((Date.now() - new Date(time)) / 1000, 0));
  const volts = (value) => value === null ? "–" : value.toFixed(1) + " V";
  const count = (number, one) => number + " " + one + (number === 1 ? "" : "s");
  const when = (time) => moment(time).format("D MMM, HH:mm");
  const levels = {
    unknown: ["bi-question-circle", "Not known yet"], good: ["bi-check-circle-fill", "Good"],
    tired: ["bi-exclamation-triangle-fill", "Tired"], retire: ["bi-x-octagon-fill", "Test or retire"],
  };
  const tired = function (battery) {
    const [name, words] = levels[battery.tired.level];
    return make("span", "battery-tired").attr({"data-level": battery.tired.level, title: battery.tired.words})
      .append(icon(name), document.createTextNode(" " + words));
  };
  const stateOf = (battery) => battery.inRobot ? "In the robot" : battery.retired ? "Retired" : battery.aside ? "Set aside" :
    battery.chargedAt && (!battery.restingSince || battery.chargedAt >= battery.restingSince) ? "Charged" :
      battery.restingSince ? "Resting for " + ago(battery.restingSince) : "Not used yet";

  // chooser says for a recording which battery it was with.
  const chooser = function (use, batteries, done) {
    const select = make("select", "form-select form-select-sm").attr("aria-label", "Battery of " + when(use.started));
    select.append(make("option", "", "Not known").val(""));
    batteries.forEach((battery) => select.append(make("option", "", "Battery " + battery.name).val(battery.id)));
    return select.val(use.battery).on("change", function () {
      ask("PATCH", "/uses/" + encodeURIComponent(use.recording), {battery: select.val()}).then(done, function (error) {
        select.val(use.battery);
        failed(error);
      });
    });
  };
  const useRow = (use, batteries, done) => make("div", "battery-use").append(
    make("a", "", when(use.started)).attr("href", "/robot/recordings/" + encodeURIComponent(use.recording)),
    make("span", "text-secondary", "Driven " + span(use.seconds) + ", from " + volts(use.start) + " to " + volts(use.low) +
      (use.milliOhm === null ? "" : ", " + use.milliOhm.toFixed(0) + " mΩ")),
    chooser(use, batteries, done));

  // --- All batteries ---

  const startPage = function () {
    let view = null;
    let drawn = "";
    let showing = false;

    const act = function (method, path, body) {
      failed(null);
      return ask(method, path, body).then(draw, failed);
    };
    const put = (id) => act("POST", "/current", {battery: id});

    const drawQuestion = function () {
      const question = view.question;
      $("#batteryQuestion").toggleClass("d-none", !question);
      if (!question) {
        return;
      }
      $("#questionWords").text(question.words);
      const others = view.batteries.filter((battery) => !battery.retired && !battery.inRobot)
        .sort((a, b) => (b.id === question.guess) - (a.id === question.guess));
      $("#questionAnswers").empty().append(
        others.map((battery) => make("button", "btn btn-secondary", "Battery " + battery.name).attr("type", "button")
          .on("click", () => put(battery.id))),
        make("button", "btn btn-secondary", question.kind === "changed" ? "It is still " +
          (view.current ? "battery " + view.current.name : "the same") : "Not now").attr("type", "button")
          .on("click", () => act("POST", "/current", {same: true})));
    };

    const row = function (battery) {
      const button = make("button", "btn btn-secondary btn-sm", battery.inRobot ? "In the robot" : "Put in").attr({
        type: "button", "aria-label": battery.inRobot ? "Battery " + battery.name + " is in the robot" :
          "Put battery " + battery.name + " in the robot",
      }).prop("disabled", battery.inRobot || battery.retired).on("click", () => put(battery.id));
      return make("div", "battery-row" + (battery.retired || battery.aside ? " battery-out" : "")).append(
        make("div").append(make("a", "", battery.name).attr("href", "/batteries/" + encodeURIComponent(battery.id)),
          battery.note ? make("small", "", battery.note) : ""),
        make("div", "", stateOf(battery)),
        make("div", battery.uses ? "" : "battery-none", battery.uses ? count(battery.uses, "recording") : "–")
          .append(battery.uses ? make("small", "", span(battery.seconds) + " driven") : ""),
        make("div", battery.load === null && battery.low === null ? "battery-none" : "").append(battery.load === null ? "–" : volts(battery.load) + " driving hard",
          battery.low === null ? "" : make("small", "", "Lowest ever " + volts(battery.low))),
        tired(battery), button);
    };

    const draw = function (answer) {
      view = answer;
      // Words of time change by themselves; everything else only when it is something else.
      const key = JSON.stringify(view) + Math.floor(Date.now() / 60000);
      if (key === drawn) {
        return;
      }
      drawn = key;
      drawQuestion();
      $("#batteryAdvice").toggleClass("d-none", !view.advice.level);
      $("#adviceWords").text(view.advice.words);
      const some = view.batteries.length > 0;
      $("#batteryCards, #batteryListBox, #toLabels").toggleClass("d-none", !some);
      $("#batteryFirst").toggleClass("d-none", some);
      const current = view.current;
      $("#currentName").text(current ? current.name : "Not known");
      $("#currentWords").text(current ? "For " + ago(current.since) + ". Driven " + span(current.seconds) + " with it" +
        (current.low === null ? "" : ", down to " + volts(current.low)) + "." : "Press Put in beside the battery that is in it.");
      $("#currentOut").toggleClass("d-none", !current);
      $("#nextName").text(view.next ? view.next.name : "None");
      $("#nextWords").text(view.next ? view.next.words : "There is no other battery that may be taken.");
      $("#nextPut").toggleClass("d-none", !view.next);
      // A press must not lose its button, nor somebody with a keyboard their place, because a number changed.
      const focused = $("#batteryList .btn").index(document.activeElement);
      $("#batteryList").empty().append([...view.batteries].sort((a, b) => a.retired - b.retired || a.name.localeCompare(b.name,
        undefined, {numeric: true})).map(row));
      if (focused >= 0) {
        $("#batteryList .btn").eq(focused).trigger("focus");
      }
      $("#unassignedBox").toggleClass("d-none", !some || !view.unassigned);
      $("#unassignedShow").text(showing ? "Hide them" : "Show " + count(view.unassigned, "recording"));
    };

    const drawUnassigned = function () {
      if (!showing) {
        $("#unassigned").empty();
        return Promise.resolve();
      }
      return ask("GET", "/uses?limit=100").then((answer) => $("#unassigned").empty().append(
        answer.uses.map((use) => useRow(use, view.batteries, function (next) {
          draw(next);
          drawUnassigned();
        }))), failed);
    };

    $("#nextPut").on("click", () => put(view.next.battery));
    $("#currentOut").on("click", () => put(""));
    $("#adviceHeard").on("click", () => act("POST", "/current", {same: true}));
    $("#unassignedShow").on("click", function () {
      showing = !showing;
      drawn = "";
      draw(view);
      drawUnassigned();
    });
    $("#addForm").on("submit", async function (event) {
      event.preventDefault();
      const names = $("#addNames").val().split(",").map((name) => name.trim()).filter(Boolean);
      failed(null);
      while (names.length) {
        try {
          draw(await ask("POST", "", {name: names[0]}));
        } catch (error) {
          failed(new Error("Battery " + names[0] + ": " + error.message));
          break;
        }
        names.shift();
      }
      $("#addNames").val(names.join(", ")); // What was not added stays to be put right.
    });

    let lost = false;
    const look = function () {
      ask("GET", "").then(function (answer) {
        if (lost) {
          failed(null);
        }
        lost = false;
        draw(answer);
      }, function (error) {
        lost = true;
        failed(error);
      }).finally(() => setTimeout(look, 3000));
    };
    look();
  };

  // --- One battery ---

  const drawChart = function (uses) {
    const shown = uses.filter((use) => use.load !== null && use.seconds >= 20).reverse(); // Oldest first.
    $("#batteryChartBox").toggleClass("d-none", shown.length < 2);
    if (shown.length < 2) {
      return;
    }
    const node = function (tag, attributes, text) {
      const made = document.createElementNS("http://www.w3.org/2000/svg", tag);
      Object.entries(attributes).forEach(([name, value]) => made.setAttribute(name, value));
      made.textContent = text || "";
      return made;
    };
    const box = $("#batteryChart").empty();
    const width = Math.max(box.width(), 260);
    const height = 200;
    const edge = {left: 42, right: 14, top: 12, bottom: 26};
    const image = node("svg", {viewBox: "0 0 " + width + " " + height, height: height, role: "group",
      "aria-label": "Lowest voltage while driving hard, by date"});
    const low = Math.floor(Math.min(...shown.map((use) => use.load)) - 0.5);
    const high = Math.ceil(Math.max(...shown.map((use) => use.load)) + 0.5);
    const from = Number(new Date(shown[0].started));
    const to = Number(new Date(shown.at(-1).started));
    const x = (time) => edge.left + 8 + (time - from) / Math.max(to - from, 1) * (width - edge.left - edge.right - 16);
    const y = (value) => edge.top + (high - value) / (high - low) * (height - edge.top - edge.bottom);
    for (let step = low; step <= high; step += high - low > 5 ? 2 : 1) {
      image.append(node("line", {class: "grid", x1: edge.left, x2: width - edge.right, y1: y(step), y2: y(step)}),
        node("text", {x: edge.left - 6, y: y(step) + 4, "text-anchor": "end"}, step + " V"));
    }
    const day = (time) => moment(time).format(to - from < 86400000 ? "HH:mm" : "D MMM");
    image.append(node("text", {x: edge.left, y: height - 6}, day(from)),
      node("text", {x: width - edge.right, y: height - 6, "text-anchor": "end"}, day(to)));
    const tip = make("div", "battery-tip d-none");
    shown.forEach(function (use) {
      const at = {cx: x(Number(new Date(use.started))), cy: y(use.load)};
      const words = when(use.started) + ": " + volts(use.load) + ", driven " + span(use.seconds);
      const link = node("a", {href: "/robot/recordings/" + encodeURIComponent(use.recording), "aria-label": words});
      link.append(node("circle", {...at, r: 5, class: "dot"}), node("circle", {...at, r: 12, class: "hit"}));
      $(link).on("mouseenter focus", () => tip.text(words).removeClass("d-none").css({
        left: Math.min(Math.max(at.cx, 110), width - 110), top: at.cy}))
        .on("mouseleave blur", () => tip.addClass("d-none"));
      image.append(link);
    });
    box.append(image, tip);
  };

  const startOne = function () {
    const id = decodeURIComponent(location.pathname.split("/").at(-1));
    const path = "/" + encodeURIComponent(id);
    let battery = null;
    let uses = [];
    let filled = false;
    let sure = false;

    const draw = function (answer, batteries) {
      battery = answer.battery;
      uses = answer.uses;
      $("#batteryAll").removeClass("d-none");
      $("#batteryName").text("Battery " + battery.name);
      document.title = "Battery " + battery.name;
      $("#batteryState").text(stateOf(battery));
      $("#batteryPut").prop("disabled", battery.inRobot || battery.retired).text(battery.inRobot ? "It is in the robot" :
        "Put it in the robot");
      $("#batteryTired").empty().append(tired(battery), document.createTextNode(". " + battery.tired.words));
      const facts = [
        ["Recordings", String(battery.uses)], ["Driven", span(battery.seconds)], ["Lowest ever", volts(battery.low)],
        ["Usually, driving hard", volts(battery.load)], ["Goes down by", volts(battery.drop)],
      ];
      if (battery.milliOhm !== null) {
        facts.push(["Resistance, with the cables", battery.milliOhm.toFixed(0) + " mΩ"]);
      }
      if (battery.lastUsed) {
        facts.push(["Last used", when(battery.lastUsed)]);
      }
      $("#batteryFacts").empty().append(facts.map(([name, value]) => make("div").append(make("dt", "", name),
        make("dd", "", value))));
      $("#batteryNoUses").toggleClass("d-none", uses.length > 0);
      $("#batteryUses").empty().append(uses.map((use) => useRow(use, batteries, load)));
      drawChart(uses);
      if (!filled) {
        filled = true;
        $("#formName").val(battery.name);
        $("#formBought").val(battery.bought);
        $("#formNote").val(battery.note);
      }
      $("#batteryAside").text(battery.aside ? "It may be taken again" : "Set it aside");
      $("#batteryRetired").text(battery.retired ? "Use it again" : "Retire it");
      $("#batteryDelete").toggleClass("d-none", !answer.manage);
    };
    const load = () => Promise.all([ask("GET", path), ask("GET", "")]).then(([one, all]) => draw(one, all.batteries))
      .catch(failed);
    const change = function (method, where, body) {
      failed(null);
      return ask(method, where, body).then(load, function (error) {
        failed(error);
        throw error;
      });
    };
    const quietly = (promise) => promise.catch(() => {}); // The page says it already.

    $("#batteryPut").on("click", () => quietly(change("POST", "/current", {battery: id})));
    $("#batteryCharged").on("click", () => quietly(change("PATCH", path, {charged: true})));
    $("#batteryAside").on("click", () => quietly(change("PATCH", path, {aside: !battery.aside})));
    $("#batteryRetired").on("click", () => quietly(change("PATCH", path, {retired: !battery.retired})));
    $("#batteryForm").on("submit", function (event) {
      event.preventDefault();
      $("#formSaved").text("");
      quietly(change("PATCH", path, {
        name: $("#formName").val(), bought: $("#formBought").val(), note: $("#formNote").val(),
      }).then(() => $("#formSaved").text("Saved")));
    }).on("input", () => $("#formSaved").text(""));
    $("#batteryDelete").on("click", function () {
      if (!sure) {
        sure = true;
        $(this).text("Press again to delete it");
        return;
      }
      ask("DELETE", path).then(() => location.assign("/batteries"), failed);
    });
    $(window).on("resize", () => drawChart(uses));
    load();
  };

  // --- Labels ---

  const startLabels = function () {
    const local = ["localhost", "127.0.0.1", "[::1]"].includes(location.hostname);
    const address = local ? $("#batteryLabels").data("address") : location.origin;
    $("#labelsAddress").text(address);
    $("#labelsPrint").on("click", () => window.print());
    ask("GET", "").then(function (view) {
      $("#labels").append(view.batteries.filter((battery) => !battery.retired).map(function (battery) {
        const code = qrcode(0, "M");
        code.addData(address + "/batteries/" + encodeURIComponent(battery.id));
        code.make();
        return make("div", "battery-label").append(
          $(code.createSvgTag({cellSize: 4, margin: 8, scalable: true})),
          make("div").append(make("span", "", "Battery"), make("b", battery.name.length > 4 ? "long" : "", battery.name)));
      }));
    }, failed);
  };

  if ($("#batteryLabels").length) {
    startLabels();
  } else if ($("#batteryOne").length) {
    startOne();
  } else {
    startPage();
  }
});

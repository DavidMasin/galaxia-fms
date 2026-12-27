// The Field electronics page: adding a device step by step, how each one is doing, what it does, checking the whole
// field by hand, the field map and labels. The address's hash says which view is open, so that the browser's back
// button works and a label's QR code opens its device. A view is drawn in sections, and a section is only replaced
// when it changed and nobody is typing in it.

const HEALTH = {
  good: {badge: "success", icon: "check-circle-fill", word: "Working"},
  note: {badge: "secondary", icon: "info-circle-fill", word: "Not finished"},
  warning: {badge: "warning", icon: "exclamation-triangle-fill", word: "Look at it"},
  problem: {badge: "danger", icon: "x-octagon-fill", word: "Does not work"},
};

const ADD_STEPS = ["find", "name", "jobs", "check", "done"];
const ADD_TITLES = {find: "Find it", name: "Name it", jobs: "Choose what it does", check: "Try it", done: "Ready"};

const Electronics = {
  game: null,          // The active game, for its alliances and stations.
  sections: {},        // The HTML each section was last drawn with.
  view: "",            // The view that is open, as the hash says it.
  adding: {how: "wifi", kit: ""},
  kits: null,          // The ready-made devices, once they are loaded.
  serial: null,        // The computer's USB ports, while the guide shows them.
  firmware: null,      // The firmware files, once somebody asked for them.
  replacing: null,     // The replacement being prepared: {with, channels}.
  detail: {},          // What GET /api/v1/devices/{id} said last, for the history.
  checkStarted: "",    // What the check going on was started for.
  moving: null,        // The part somebody is holding the button of.
  dragging: false,     // Somebody is dragging a device over the map.
  draft: {},           // Names and places being typed in the guide, by device.

  start: function () {
    DeviceJobs.onChange = function () { Electronics.draw(true); };
    DeviceJobs.start();
    this.refreshAfterChanges();
    DevicePages.onChange(function () { Electronics.draw(); });
    DevicePages.onEvent(function (event) {
      Electronics.updateLive();
      if (event.type === "device.input") {
        Electronics.flash(event.data);
      }
    });
    DevicePages.connect({game: function (event) {
      Electronics.game = event.data;
      Electronics.draw();
    }});
    window.addEventListener("hashchange", Electronics.open);
    // A check that nobody finished must not keep the buttons of the field switched off.
    window.addEventListener("pagehide", function () {
      if (Electronics.checkStarted !== "") {
        fetch("/api/v1/device-check", {method: "DELETE", keepalive: true});
      }
    });
    $(document).on("click", "[data-do]", function (event) {
      event.preventDefault();
      const action = Electronics.actions[$(this).attr("data-do")];
      action.call(Electronics, $(this).attr("data-id"), $(this).attr("data-arg"), $(this));
    });
    $(document).on("change", "[data-set]", function () {
      const value = this.type === "checkbox" ? this.checked : this.value;
      Electronics.change($(this).attr("data-id"), {[$(this).attr("data-set")]: value});
    });
    $(document).on("input", "[data-draft]", function () {
      const id = $(this).attr("data-id");
      Electronics.draft[id] = Electronics.draft[id] || {};
      Electronics.draft[id][$(this).attr("data-draft")] = this.value;
    });
    $(document).on("change", "[data-swap]", function () {
      Electronics.replacing.channels[$(this).attr("data-swap")] = this.value;
    });
    Electronics.startHolding();
    Electronics.startDragging();
    Electronics.open();
  },

  // The feed tells of a change within two seconds. Whoever made it should see it at once, so every request that
  // changes something is followed by the state as it is then.
  refreshAfterChanges: function () {
    const request = DevicePages.request;
    DevicePages.request = function (method, url, body) {
      const answer = request.call(DevicePages, method, url, body);
      if (method === "GET" || url.endsWith("/move")) {
        return answer;
      }
      return answer.then(function (data) {
        return request.call(DevicePages, "GET", "/setup/devices/state").then(function (state) {
          if (!Electronics.dragging) {
            DevicePages.setState(state);
          }
          return data;
        }, function () { return data; });
      });
    };
  },

  // ------------------------------------------------------------------------------------------------------------
  // Drawing

  parts: function () {
    return location.hash.replace(/^#/, "").split("/").map(decodeURIComponent);
  },

  open: function () {
    const hash = location.hash;
    Electronics.view = hash;
    Electronics.sections = {};
    Electronics.replacing = null;
    DeviceJobs.form = null;
    const parts = Electronics.parts();
    $("#view").empty();
    // The check belongs to the view that shows it.
    Electronics.checkFor(parts[0] === "check" ? "all" : (parts[0] === "add" && parts[2] === "check") ? parts[1] : "");
    if (parts[0] === "device") {
      Electronics.loadDetail(parts[1]);
    }
    if (parts[0] === "add" && (parts.length < 2 || parts[1] === "")) {
      // Another page can choose what is being added: #add//empty.
      if (parts[2]) {
        Electronics.adding.how = parts[2];
      }
      if (Electronics.adding.how === "empty") {
        Electronics.loadKits();
      }
      Electronics.loadSerial();
    }
    Electronics.draw(true);
    window.scrollTo(0, 0);
  },

  go: function (...parts) {
    location.hash = parts.map(encodeURIComponent).join("/");
  },

  draw: function (force) {
    if (DevicePages.state === null) {
      return;
    }
    const parts = Electronics.parts();
    const views = {
      "": this.listView, map: this.mapView, add: this.addView, device: this.deviceView, check: this.checkView,
      labels: this.labelsView,
    };
    (views[parts[0]] || this.listView).call(this, parts, force);
    this.updateLive();
  },

  // Draws one section of the view that is open, if it changed and nobody is typing in it.
  section: function (id, html, force) {
    let box = $("#view > [data-section='" + id + "']");
    if (box.length === 0) {
      box = $("<div>").attr("data-section", id).appendTo("#view");
    }
    const typing = box.find("input:not([type=radio]):not([type=checkbox]):focus, select:focus, textarea:focus");
    if (this.sections[id] === html || (typing.length > 0 && !force)) {
      return;
    }
    // Somebody working with the keyboard stays where they were.
    const focused = document.activeElement && box[0].contains(document.activeElement) ?
      box.find("button, a, input, select, textarea").index(document.activeElement) : -1;
    this.sections[id] = html;
    box.html(html);
    if (focused >= 0) {
      const again = box.find("button, a, input, select, textarea")[focused];
      if (again) {
        again.focus({preventScroll: true});
      }
    }
  },

  updateLive: function () {
    document.querySelectorAll("[data-live]").forEach(function (span) {
      const [id, channelId] = span.getAttribute("data-live").split("|");
      const info = DevicePages.device(id);
      const channel = DevicePages.channel(id, channelId);
      const html = DevicePages.formatInput(channel, info && info.online && info.inputs ? info.inputs[channelId] : null);
      if (span.innerHTML !== html) {
        span.innerHTML = html;
      }
    });
  },

  flash: function (data) {
    $("[data-row='" + data.id + "|" + data.channel + "']").removeClass("input-flash").each(function () {
      void this.offsetWidth; // Restarts the animation.
    }).addClass("input-flash");
  },

  title: function (title, back, buttons) {
    return "<div class='d-flex align-items-center flex-wrap gap-2 mb-3'>" + (back === null ? "" :
      "<a class='btn btn-secondary' href='#" + back + "' aria-label='Back'><i class='bi bi-arrow-left'></i></a>") +
      "<h3 class='me-auto mb-0'>" + title + "</h3>" + (buttons || "") + "</div>";
  },

  healthBadge: function (health) {
    const look = HEALTH[health.level];
    return "<span class='badge text-bg-" + look.badge + "'><i class='bi bi-" + look.icon + "' aria-hidden='true'></i> " +
      look.word + "</span>";
  },

  let: function (state) {
    return DevicePages.state.devices.filter(function (info) { return info.state === state && !info.builtIn; });
  },

  jobsOf: function (id) {
    return (DevicePages.state.jobs || {})[id] || [];
  },

  jobOf: function (id, channel) {
    return this.jobsOf(id).find(function (job) { return job.channel === channel; }) || null;
  },

  channelsOf: function (info) {
    return info.manifest ? info.manifest.channels || [] : [];
  },

  channelName: function (channel) {
    return channel.name || channel.id;
  },

  channelIcon: function (channel) {
    if (channel.safety) {
      return "sign-stop";
    }
    const icons = {
      digital: channel.dir === "in" ? "hand-index" : "lightbulb", counter: "123", analog: "speedometer2",
      encoder: "arrow-repeat", text: "upc-scan", relay: "plug", pwm: "sliders", led_strip: "lightbulb", display: "123",
      sound: "volume-up",
    };
    return channel.moving ? "gear-wide-connected" : icons[channel.type] || "circle";
  },

  // The stations, alliances and the field, as places a device can be at.
  places: function () {
    const places = [];
    if (this.game) {
      (this.game.alliances || []).forEach(function (alliance) { places.push(alliance.name + " side"); });
      (this.game.stations || []).forEach(function (station) { places.push("Station " + station); });
    }
    return places.concat(["Middle of the field", "Scoring table"]);
  },

  // The place a device says it is for, in the words of places().
  suggestedPlace: function (info) {
    const place = info.manifest ? info.manifest.place : "";
    if (!place || !this.game) {
      return "";
    }
    if ((this.game.stations || []).includes(place)) {
      return "Station " + place;
    }
    const alliance = (this.game.alliances || []).find(function (alliance) { return alliance.id === place; });
    return alliance ? alliance.name + " side" : (place === "field" ? "Middle of the field" : "");
  },

  matchNotice: function () {
    return DevicePages.state.matchBusy ? "<div class='alert alert-warning'>A match is running. What the devices do " +
      "can be changed when it is over.</div>" : "";
  },

  // ------------------------------------------------------------------------------------------------------------
  // The list and the map

  listView: function (parts, force) {
    const e = DevicePages.escape;
    const waiting = this.let("pending");
    const devices = this.let("approved");
    const blocked = this.let("blocked");
    this.section("title", this.title("Field electronics", null,
      "<a class='btn btn-secondary' href='#check'><i class='bi bi-clipboard-check'></i> Check the field</a>" +
      "<a class='btn btn-secondary' href='#map'><i class='bi bi-map'></i> Map</a>" +
      "<a class='btn btn-secondary' href='#labels'><i class='bi bi-qr-code'></i> Labels</a>" +
      "<a class='btn btn-" + (devices.length === 0 ? "secondary" : "primary") + "' href='#add'>" +
      "<i class='bi bi-plus-lg'></i> Add a device</a>"), force);

    const online = devices.filter(function (info) { return info.online; }).length;
    const attention = devices.filter(function (info) {
      return info.health.level === "problem" || info.health.level === "warning";
    }).length;
    let summary = "";
    if (devices.length > 0) {
      const kind = attention > 0 ? "warning" : "success";
      summary = "<div class='alert alert-" + kind + " d-flex align-items-center gap-2'><i class='bi bi-" +
        (attention > 0 ? "exclamation-triangle-fill" : "check-circle-fill") + "' aria-hidden='true'></i><span>" +
        online + " of " + devices.length + " connected. " + (attention > 0 ? attention +
        (attention === 1 ? " device needs" : " devices need") + " a look." : "Nothing needs a look.") + "</span></div>";
    }
    this.section("summary", this.matchNotice() + this.outputsOffNotice() + this.motionNotice() + summary, force);

    this.section("waiting", waiting.length === 0 ? "" : "<div class='card mb-3 device-pending'><div class='card-body'>" +
      "<h5>New here</h5><p class='text-body-secondary'>Nothing they send counts until you set them up.</p>" +
      waiting.map(this.waitingHtml, this).join("") + "</div></div>", force);

    const order = {problem: 0, warning: 1, note: 2, good: 3};
    const sorted = devices.slice().sort(function (a, b) {
      return order[a.health.level] - order[b.health.level] || a.place.localeCompare(b.place) ||
        a.name.localeCompare(b.name);
    });
    let html = "";
    if (sorted.length === 0) {
      html = "<div class='card card-body text-center py-5'><i class='bi bi-cpu display-5' aria-hidden='true'></i>" +
        "<p class='mt-3 mb-1 fs-5'>No devices yet</p><p class='text-body-secondary'>Sensors, buttons, lights and " +
        "displays on the field are added here.</p><div><a class='btn btn-primary' href='#add'>Add the first one</a>" +
        "</div></div>";
    }
    html += "<div class='electronics-grid'>" + sorted.map(this.cardHtml, this).join("") + "</div>";
    if (blocked.length > 0) {
      html += "<details class='mt-3'><summary>Blocked devices (" + blocked.length + ")</summary>" +
        blocked.map(function (info) {
          return "<div class='d-flex align-items-center gap-2 mt-2'><span class='me-auto'>" + e(info.name) + "</span>" +
            "<button type='button' class='btn btn-secondary btn-sm' data-do='unblock' data-id='" + e(info.id) +
            "'>Let it wait again</button></div>";
        }).join("") + "</details>";
    }
    html += "<p class='text-body-secondary mt-4 mb-0'>In detail: <a href='/setup/devices'>every channel</a>, " +
      "<a href='/setup/bindings'>the rules behind the jobs</a>, <a href='/setup/lighting'>how the lights look</a>, " +
      "<a href='/setup/devices/virtual'>simulated devices</a>.</p>";
    this.section("devices", html, force);
  },

  outputsOffNotice: function () {
    return DevicePages.state.outputsOff ? "<div class='alert alert-warning'>All outputs are switched off by hand, so " +
      "no light or display shows anything.</div>" : "";
  },

  moves: function (info) {
    return this.channelsOf(info).some(function (channel) { return channel.moving; });
  },

  // Whether the parts that move something may move, if the field has any.
  motionNotice: function () {
    const motion = DevicePages.state.motion;
    if (!motion || motion.parts === 0) {
      return "";
    }
    const box = function (kind, text, button) {
      return "<div class='alert alert-" + kind + " d-flex align-items-center flex-wrap gap-2'><span class='me-auto'>" +
        text + "</span>" + button + "</div>";
    };
    if (!motion.lock) {
      return box("secondary", "Moving parts may move.",
        "<button type='button' class='btn btn-danger btn-stop' data-do='stopMotion'>Stop moving parts</button>");
    }
    const reason = DevicePages.escape(motion.lock.reason);
    if (motion.lock.active) {
      return box("danger", "Moving parts are kept still: " + reason + ". They can be let go when that is over.", "");
    }
    return box("warning", "Moving parts are kept still: " + reason + ". Look at the field before you let them go.",
      "<button type='button' class='btn btn-secondary' data-do='allowMotion'>Let them move</button>");
  },

  waitingHtml: function (info) {
    const e = DevicePages.escape;
    const channels = this.channelsOf(info).map(this.channelName).join(", ");
    return "<div class='d-flex align-items-center flex-wrap gap-2 py-2 border-top'><div class='me-auto'><b>" +
      e(info.name) + "</b> <span class='text-body-secondary'>" + e(info.id) + "</span><div class='small " +
      "text-body-secondary'>" + (info.online ? "Connected now" : "Was here " + e(this.day(info.lastSeen))) +
      (channels ? ". It has: " + e(channels) : "") + "</div></div>" +
      "<a class='btn btn-primary' href='#add/" + encodeURIComponent(info.id) + "/name'>Set it up</a>" +
      "<button type='button' class='btn btn-outline-danger' data-do='block' data-id='" + e(info.id) +
      "'>Not ours</button></div>";
  },

  day: function (time) {
    return DevicePages.isZeroTime(time) ? "never" : new Date(time).toLocaleString([], {
      day: "numeric", month: "short", hour: "2-digit", minute: "2-digit",
    });
  },

  cardHtml: function (info) {
    const e = DevicePages.escape;
    const worst = info.health.items[0];
    const jobs = this.jobsOf(info.id);
    let html = "<a class='card card-body electronics-card' href='#device/" + encodeURIComponent(info.id) + "'>" +
      "<div class='d-flex align-items-start gap-2'><div class='me-auto'><div class='device-name'>" + e(info.name) +
      "</div><div class='small text-body-secondary'>" + e(info.place || "No place yet") + "</div></div>" +
      this.healthBadge(info.health) + "</div>";
    if (worst) {
      html += "<div class='mt-2'>" + e(worst.text) + "</div>";
    }
    html += "<ul class='job-list'>" + jobs.map(function (job) {
      return "<li>" + e(job.text) + "</li>";
    }).join("") + "</ul>";
    return html + "</a>";
  },

  mapView: function (parts, force) {
    const e = DevicePages.escape;
    const devices = this.let("approved");
    const placed = devices.filter(function (info) { return info.mapX !== null; });
    const rest = devices.filter(function (info) { return info.mapX === null; });
    this.section("title", this.title("Field map", "") + "<p class='text-body-secondary'>Drag each device to where it " +
      "is on the field. Its colour says how it is doing. Each end of the field has its alliance's colour; Match Play " +
      "shows the alliances the other way round.</p>", force);
    const dot = function (info) {
      const look = HEALTH[info.health.level];
      return "<a class='map-device text-bg-" + look.badge + "' href='#device/" + encodeURIComponent(info.id) +
        "' data-map='" + e(info.id) + "' draggable='false'" + (info.mapX === null ? "" : " style='left: " +
        100 * info.mapX + "%; top: " + 100 * info.mapY + "%'") + "><i class='bi bi-" + look.icon +
        "' aria-hidden='true'></i> " + e(info.name) + "</a>";
    };
    if (!this.dragging) {
      this.section("map", "<div class='field-map' id='fieldMap'><div class='field-map-side field-map-first'></div>" +
        "<div class='field-map-side field-map-second'></div><div class='field-map-middle'></div>" +
        placed.map(dot).join("") + "</div>", force);
      this.section("rest", "<div class='map-rest' id='mapRest'><h5>Not on the map</h5>" + (rest.length === 0 ?
        "<p class='text-body-secondary mb-0'>Every device is on the map. Drag one here to take it off.</p>" :
        "<div class='d-flex flex-wrap gap-2'>" + rest.map(dot).join("") + "</div>") + "</div>", force);
    }
  },

  startDragging: function () {
    let drag = null;
    $(document).on("pointerdown", "[data-map]", function (jqueryEvent) {
      const event = jqueryEvent.originalEvent; // This jQuery copies nothing of a pointer's position.
      if (event.button !== 0) {
        return;
      }
      drag = {element: this, id: $(this).attr("data-map"), x: event.clientX, y: event.clientY, moved: false};
    });
    $(document).on("pointermove", function (jqueryEvent) {
      const event = jqueryEvent.originalEvent;
      if (drag === null) {
        return;
      }
      if (!drag.moved && Math.hypot(event.clientX - drag.x, event.clientY - drag.y) < 8) {
        return;
      }
      Electronics.dragging = drag.moved = true;
      drag.element.style.position = "fixed";
      drag.element.style.left = event.clientX + "px";
      drag.element.style.top = event.clientY + "px";
      drag.element.classList.add("map-dragging");
    });
    const drop = function (jqueryEvent) {
      const event = jqueryEvent.originalEvent;
      if (drag === null) {
        return;
      }
      const done = drag;
      drag = null;
      if (!done.moved) {
        return;
      }
      Electronics.dragging = false;
      done.element.addEventListener("click", function (click) { click.preventDefault(); }, {once: true});
      Electronics.sections.map = Electronics.sections.rest = "";
      const map = document.getElementById("fieldMap");
      if (map === null || event.type === "pointercancel") {
        Electronics.draw(true);
        return;
      }
      const box = map.getBoundingClientRect();
      const x = (event.clientX - box.left) / box.width;
      const y = (event.clientY - box.top) / box.height;
      const inside = x >= 0 && x <= 1 && y >= 0 && y <= 1;
      const info = DevicePages.device(done.id);
      info.mapX = inside ? x : null;
      info.mapY = inside ? y : null;
      Electronics.change(done.id, inside ? {mapX: x, mapY: y} : {onMap: false});
      setTimeout(function () { Electronics.draw(true); }, 0);
    };
    $(document).on("pointerup pointercancel", drop);
  },

  // ------------------------------------------------------------------------------------------------------------
  // One device

  loadDetail: function (id) {
    DevicePages.request("GET", "/api/v1/devices/" + encodeURIComponent(id)).then(function (data) {
      Electronics.detail[id] = data;
      Electronics.draw();
    }, function () { /* The view says itself that there is no such device. */ });
  },

  deviceView: function (parts, force) {
    const e = DevicePages.escape;
    const id = parts[1];
    const info = DevicePages.device(id);
    if (info === null) {
      this.section("title", this.title("There is no such device", ""), force);
      this.section("health", "<p>It was removed, or replaced by another one.</p>", force);
      ["jobs", "settings", "more", "history"].forEach(function (name) { this.section(name, "", force); }, this);
      return;
    }
    if (info.state === "pending") {
      this.go("add", id, "name");
      return;
    }
    this.section("title", this.title(e(info.name), "", (info.online ? "<button type='button' class='btn " +
      "btn-secondary' data-do='identify' data-id='" + e(id) + "'><i class='bi bi-lightbulb'></i> Blink</button>" : "") +
      "<a class='btn btn-primary' href='#add/" + encodeURIComponent(id) + "/check'>Try it</a>"), force);

    let health = this.matchNotice() + (this.moves(info) ? this.motionNotice() : "") +
      "<div class='card card-body mb-3'><div class='d-flex align-items-center gap-2'>" +
      this.healthBadge(info.health) + "<span class='text-body-secondary'>" + (info.online ? "Connected" :
      "Last seen " + e(this.day(info.lastSeen))) + "</span></div>";
    info.health.items.forEach(function (item) {
      health += "<div class='d-flex align-items-center flex-wrap gap-2 mt-3'><div class='me-auto'><b>" + e(item.text) +
        "</b>" + (item.fix ? "<div class='text-body-secondary'>" + e(item.fix) + "</div>" : "") + "</div>" +
        Electronics.fixButton(info, item) + "</div>";
    });
    this.section("health", health + "</div>", force);
    this.section("jobs", "<div class='card card-body mb-3'><h5>What it does</h5>" + this.jobsHtml(info) + "</div>",
      force);
    this.section("settings", this.settingsHtml(info), force);
    this.section("more", this.moreHtml(info), force);
    const history = this.detail[id] ? this.detail[id].history || [] : [];
    this.section("history", "<div class='card card-body'><h5>What happened to it</h5>" + (history.length === 0 ?
      "<p class='text-body-secondary mb-0'>Nothing since the FMS started.</p>" : "<ul class='history'>" +
      history.slice().reverse().map(function (entry) {
        return "<li><span class='text-body-secondary num'>" + e(Electronics.day(entry.time)) + "</span> " +
          e(entry.text) + "</li>";
      }).join("") + "</ul>") + "</div>", force);
  },

  // The button that does what the advice of a health item says, where one does.
  fixButton: function (info, item) {
    const button = function (action, text) {
      return "<button type='button' class='btn btn-secondary' data-do='" + action + "' data-id='" +
        DevicePages.escape(info.id) + "'>" + text + "</button>";
    };
    switch (item.code) {
      case "new_token":
        return button("accept-key", "It is the same board");
      case "fault":
        return button("clear-faults", "Clear the fault");
      case "memory":
      case "silent":
        return info.online ? button("restart", "Restart it") : "";
      case "check_failed":
      case "unchecked":
      case "stop_unchecked":
        return "<a class='btn btn-secondary' href='#add/" + encodeURIComponent(info.id) + "/check'>Try it</a>";
    }
    return "";
  },

  // Every channel with what it does, and the job chooser under the one being set up.
  jobsHtml: function (info) {
    const e = DevicePages.escape;
    const channels = this.channelsOf(info);
    if (channels.length === 0) {
      return "<p class='text-body-secondary mb-0'>It has not connected yet, so the FMS does not know what it has.</p>";
    }
    return channels.map(function (channel) {
      const job = Electronics.jobOf(info.id, channel.id);
      const open = DeviceJobs.isOpen(info.id, channel.id);
      const arguments_ = "data-id='" + e(info.id) + "' data-arg='" + e(channel.id) + "'";
      let html = "<div class='channel-row' data-row='" + e(info.id) + "|" + e(channel.id) + "'>" +
        "<i class='bi bi-" + Electronics.channelIcon(channel) + " channel-icon' aria-hidden='true'></i>" +
        "<div class='channel-text'><b>" + e(Electronics.channelName(channel)) + "</b> " +
        (channel.dir === "in" ? "<span data-live='" + e(info.id) + "|" + e(channel.id) + "'></span>" :
        DevicePages.outputHtml(info.id, channel)) +
        "<div>" + (job ? e(job.text) : "<span class='text-body-secondary'>Does nothing yet</span>") + "</div>";
      if (job && job.problems) {
        html += "<div class='text-danger'>" + job.problems.map(e).join("; ") + "</div>";
      }
      if (job && job.job === "custom") {
        html += "<div class='small text-body-secondary'>Written by hand on the <a href='/setup/bindings'>Bindings</a> " +
          "page. Choosing a job here replaces it.</div>";
      }
      html += "</div>";
      if (!open && !DevicePages.state.matchBusy) {
        html += "<div class='channel-buttons'><button type='button' class='btn btn-secondary' data-do='chooseJob' " + arguments_ + ">" + (job ? "Change" : "Choose") + "</button>" +
          (job ? "<button type='button' class='btn btn-secondary' data-do='clearJob' " + arguments_ +
          " aria-label='Take the job away'><i class='bi bi-x-lg'></i></button>" : "") + "</div>";
      }
      return html + "</div>" + (open ? DeviceJobs.html() : "");
    }).join("");
  },

  placeInput: function (info, value, attributes) {
    const e = DevicePages.escape;
    return "<label class='form-label' for='devicePlace'>Where it is</label><input type='text' class='form-control' " +
      "id='devicePlace' list='places' autocomplete='off' value='" + e(value) + "' data-id='" + e(info.id) + "' " +
      attributes + "><datalist id='places'>" + this.places().map(function (place) {
        return "<option value='" + e(place) + "'>";
      }).join("") + "</datalist>";
  },

  settingsHtml: function (info) {
    const e = DevicePages.escape;
    return "<div class='card card-body mb-3'><h5>About it</h5><div class='row g-3'>" +
      "<div class='col-md-6'><label class='form-label' for='deviceName'>Name</label><input type='text' " +
      "class='form-control' id='deviceName' value='" + e(info.name) + "' data-set='name' data-id='" + e(info.id) +
      "'></div><div class='col-md-6'>" + this.placeInput(info, info.place, "data-set='place'") + "</div>" +
      "<div class='col-12'><label class='form-label' for='deviceNotes'>Notes, such as which pin or cable</label>" +
      "<textarea class='form-control' rows='2' id='deviceNotes' data-set='notes' data-id='" + e(info.id) + "'>" +
      e(info.notes) + "</textarea></div><div class='col-12'>" + this.requiredHtml(info) + "</div></div></div>";
  },

  requiredHtml: function (info) {
    const e = DevicePages.escape;
    return "<div class='form-check form-switch'><input type='checkbox' class='form-check-input' id='deviceRequired' " +
      "data-set='required' data-id='" + e(info.id) + "'" + (info.required ? " checked" : "") +
      "><label class='form-check-label' for='deviceRequired'>A match waits for it: no match starts while it is not " +
      "connected</label></div>";
  },

  moreHtml: function (info) {
    const e = DevicePages.escape;
    const id = "data-id='" + e(info.id) + "'";
    const manifest = info.manifest || {};
    const others = this.let("approved").filter(function (other) {
      return other.id !== info.id && Electronics.jobsOf(other.id).length > 0;
    });
    let html = "<div class='card card-body mb-3'><h5>More</h5>";
    if (this.replacing !== null) {
      html += this.replaceHtml(info);
    } else if (this.firmware !== null) {
      html += this.firmwareHtml(info);
    } else {
      html += "<div class='d-flex flex-wrap gap-2'>" + (info.online ?
        "<button type='button' class='btn btn-secondary' data-do='restart' " + id + ">Restart it</button>" : "") +
        (manifest.ota ? "<button type='button' class='btn btn-secondary' data-do='showFirmware' " + id +
        ">Update its firmware</button>" : "") +
        "<button type='button' class='btn btn-secondary' data-do='startReplace' " + id + ">Replace it</button>" +
        "<a class='btn btn-secondary' href='#labels/" + encodeURIComponent(info.id) + "'>Print its label</a>" +
        "<button type='button' class='btn btn-outline-danger' data-do='block' " + id + ">Block it</button>" +
        "<button type='button' class='btn btn-outline-danger' data-do='remove' " + id + ">Remove it</button></div>";
      if (others.length > 0 && manifest.channels) {
        html += "<div class='mt-3'>" + this.copyHtml(info, others) + "</div>";
      }
    }
    return html + "<div class='small text-body-secondary mt-3'>" + e(info.id) + (manifest.board ? " · " +
      e(manifest.board) : "") + (manifest.fw ? " · firmware " + e(manifest.fw) : "") + (info.online ? " · " +
      e(DevicePages.presenceText(info)) : "") + "</div></div>";
  },

  copyHtml: function (info, others) {
    const e = DevicePages.escape;
    // The likeliest one to copy from is built the same.
    const same = function (other) {
      return JSON.stringify(Electronics.channelsOf(other).map(function (channel) { return [channel.id, channel.type]; }));
    };
    const sorted = others.slice().sort(function (a, b) {
      return (same(b) === same(info)) - (same(a) === same(info)) || a.name.localeCompare(b.name);
    });
    return "<label class='form-label' for='copyFrom'>Do the same as another device</label>" +
      "<div class='d-flex flex-wrap gap-2'><select class='form-select w-auto' id='copyFrom'>" +
      sorted.map(function (other) {
        return "<option value='" + e(other.id) + "'>" + e(other.name) + (other.place ? " (" + e(other.place) + ")" :
          "") + "</option>";
      }).join("") + "</select><button type='button' class='btn btn-secondary' data-do='copy' data-id='" + e(info.id) +
      "' data-arg='mirror'>Copy for the other alliance</button><button type='button' class='btn btn-secondary' " +
      "data-do='copy' data-id='" + e(info.id) + "'>Copy as it is</button></div>";
  },

  replaceHtml: function (info) {
    const e = DevicePages.escape;
    const replacing = this.replacing;
    const candidates = DevicePages.state.devices.filter(function (other) {
      return other.id !== info.id && !other.builtIn && other.state !== "blocked" && other.online &&
        other.manifest &&
        Electronics.jobsOf(other.id).length === 0;
    });
    let html = "<h6>Replace " + e(info.name) + "</h6><p>Switch the new board on. It takes over the name, the place " +
      "and every job, in every game. The old one is then forgotten.</p>";
    if (candidates.length === 0) {
      html += "<p class='text-body-secondary'><span class='spinner-border spinner-border-sm'></span> Waiting for a " +
        "new device to connect.</p>";
    } else {
      html += "<label class='form-label' for='replaceWith'>The new one</label><select class='form-select w-auto mb-3' " +
        "id='replaceWith'><option value=''>Choose</option>" + candidates.map(function (other) {
          return "<option value='" + e(other.id) + "'" + (other.id === replacing.with ? " selected" : "") + ">" +
            e(other.name) + " (" + e(other.id) + ")</option>";
        }).join("") + "</select>";
    }
    if (replacing.error) {
      html += "<div class='alert alert-danger py-2'>" + e(replacing.error) + "</div>";
    }
    let fits = replacing.with && replacing.swaps && !replacing.error;
    (replacing.swaps || []).forEach(function (swap) {
      const chosen = replacing.channels[swap.channel] || swap.to;
      fits = fits && swap.choices.length > 0;
      html += "<div class='d-flex align-items-center flex-wrap gap-2 mb-2'><span>" + e(swap.name) + " goes to</span>" +
        (swap.choices.length === 0 ? "<b class='text-danger'>nothing: the new one has nothing like it</b>" :
        "<select class='form-select w-auto' data-swap='" + e(swap.channel) + "'>" + swap.choices.map(function (id) {
          return "<option" + (id === chosen ? " selected" : "") + ">" + e(id) + "</option>";
        }).join("") + "</select>") + "</div>";
    });
    return html + "<div class='d-flex gap-2'><button type='button' class='btn btn-primary' data-do='replace' data-id='" +
      e(info.id) + "'" + (fits ? "" : " disabled") + ">Replace it</button><button type='button' class='btn " +
      "btn-secondary' data-do='cancelMore'>Cancel</button></div>";
  },

  firmwareHtml: function (info) {
    const e = DevicePages.escape;
    let html = "<h6>Update the firmware</h6><p>The board loads the file from the FMS, checks it, and restarts with it. " +
      "Leave it switched on. If the new firmware does not work, the board goes back to the old one.</p>";
    this.firmware.forEach(function (file) {
      html += "<div class='d-flex align-items-center flex-wrap gap-2 py-2 border-top'><span class='me-auto'><b>" +
        e(file.name) + "</b> " + (file.version ? "version " + e(file.version) + " " : "") +
        "<span class='text-body-secondary'>" + Math.round(file.size / 1024) + " kB</span></span>" +
        "<button type='button' class='btn btn-secondary' data-do='update' data-id='" + e(info.id) + "' data-arg='" +
        e(file.name) + "'>Load this</button><button type='button' class='btn btn-outline-danger' " +
        "data-do='deleteFirmware' data-arg='" + e(file.name) + "' aria-label='Delete " + e(file.name) +
        "'><i class='bi bi-trash'></i></button></div>";
    });
    return html + "<div class='border-top pt-3 mt-2 d-flex flex-wrap gap-2'><label class='btn btn-secondary mb-0'>Add a " +
      "file<input type='file' accept='.bin' class='d-none' id='firmwareFile'></label><button type='button' " +
      "class='btn btn-secondary' data-do='cancelMore'>Close</button></div>";
  },

  // ------------------------------------------------------------------------------------------------------------
  // The guide

  addView: function (parts, force) {
    const id = parts[1] || "";
    const step = id === "" ? "find" : (ADD_STEPS.includes(parts[2]) ? parts[2] : "name");
    const info = id === "" ? null : DevicePages.device(id);
    const e = DevicePages.escape;
    const known = info !== null && info.state === "approved" && step !== "find";
    this.section("title", this.title(info === null ? "Add a device" : e(info.name),
      known && step === "check" ? "device/" + encodeURIComponent(id) : "") + "<ol class='steps'>" +
      ADD_STEPS.map(function (name, i) {
        const at = ADD_STEPS.indexOf(step);
        return "<li class='" + (i < at ? "done" : i === at ? "now" : "") + "'" + (i === at ? " aria-current='step'" :
          "") + "><span>" + (i < at ? "<i class='bi bi-check-lg'></i>" : i + 1) + "</span> " + ADD_TITLES[name] + "</li>";
      }).join("") + "</ol>", force);
    if (step !== "find" && info === null) {
      this.section("step", "<p>This device is gone. <a href='#add'>Look for it again.</a></p>", force);
      return;
    }
    const steps = {
      find: this.findStep, name: this.nameStep, jobs: this.jobsStep, check: this.checkStep, done: this.doneStep,
    };
    steps[step].call(this, info, force);
  },

  nextButtons: function (back, next, text) {
    return "<div class='d-flex justify-content-between gap-2 mt-4'><a class='btn btn-secondary' href='#" + back +
      "'>Back</a><a class='btn btn-primary' href='#" + next + "'>" + (text || "Next") + "</a></div>";
  },

  findStep: function (info, force) {
    const e = DevicePages.escape;
    const state = DevicePages.state;
    const waiting = this.let("pending");
    const idle = this.let("approved").filter(function (info) {
      return info.online && Electronics.jobsOf(info.id).length === 0;
    });
    let found = "<div class='card card-body mb-3'><h5>Found</h5>";
    if (waiting.length + idle.length === 0) {
      found += "<p class='mb-0'><span class='spinner-border spinner-border-sm' aria-hidden='true'></span> Looking. " +
        "A device shows up here by itself as soon as it connects.</p>";
    } else {
      found += waiting.map(this.waitingHtml, this).join("") + idle.map(function (info) {
        return "<div class='d-flex align-items-center flex-wrap gap-2 py-2 border-top'><div class='me-auto'><b>" +
          e(info.name) + "</b><div class='small text-body-secondary'>Let in already, but it does nothing yet</div>" +
          "</div><a class='btn btn-primary' href='#add/" + encodeURIComponent(info.id) + "/jobs'>Set it up</a></div>";
      }).join("");
    }
    this.section("found", found + "</div>", force);

    const ways = [
      ["wifi", "router", "It has a program", "A board that was set up before"],
      ["empty", "cpu", "A new, empty board", "Build one of the ready-made devices"],
      ["usb", "usb-plug", "On a USB cable", "Plugged into this computer"],
      ["phone", "phone", "A phone or tablet", "As a button and a light"],
      ["try", "joystick", "Just try it", "A simulated device"],
    ];
    const how = this.adding.how;
    let html = "<div class='card card-body mb-3'><h5>What are you adding?</h5><div class='job-grid mb-3'>" +
      ways.map(function (way) {
        return "<button type='button' class='job-choice" + (way[0] === how ? " chosen' aria-pressed='true" : "") +
          "' data-do='how' data-arg='" + way[0] + "'><i class='bi bi-" + way[1] + "' aria-hidden='true'></i><span><b>" +
          way[2] + "</b><small>" + way[3] + "</small></span></button>";
      }).join("") + "</div>";
    const address = state.mqtt.hosts[0] || "";
    const port = state.mqtt.port;
    if (how === "wifi") {
      html += "<ol><li>Switch it on, near the access point of the field devices.</li><li>Its light blinks while it " +
        "looks for the FMS. Give it half a minute.</li><li>It shows up above. Choose <b>Set it up</b>.</li></ol>" +
        "<p class='mb-0'>It looks for the FMS at <b class='num'>" + e(address) + "</b>, port <b class='num'>" +
        e(port) + "</b>.</p>";
    } else if (how === "empty") {
      const setup = "http://localhost:8795/" + (this.adding.kit ? "#" + encodeURIComponent(this.adding.kit) : "");
      html += this.kitsHtml() + "<ol><li>Plug the board into a computer with a USB cable.</li><li>Start " +
        "<b>galaxia-device-setup</b> on that computer and, there, open <a href='" + e(setup) + "' target='_blank' " +
        "rel='noopener'>" + e(setup.slice(7)) + "</a>. It shows how to wire it and what to buy.</li><li>Load its " +
        "program. Use <b class='num'>" + e(address) + "</b> as the address of the FMS.</li><li>Put it in its place " +
        "and switch it on. It shows up above, with its jobs chosen for you.</li></ol><p class='mb-0'>" +
        "Writing your own program? <a href='/setup/devices'>The Devices page</a> gives you a key and an example.</p>";
    } else if (how === "usb") {
      html += this.serialHtml();
    } else if (how === "phone") {
      const url = this.address() + "/panels/element";
      html += "<div class='d-flex flex-wrap gap-4 align-items-center'><div class='qr'>" + this.qr(url, 5) + "</div><ol " +
        "class='mb-0'><li>Connect the phone to the field's Wi-Fi.</li><li>Scan this with its camera, or open<br>" +
        "<a href='" + e(url) + "' target='_blank' rel='noopener'>" + e(url) + "</a></li><li>It shows up above.</li></ol>" +
        "</div><p class='mt-3 mb-0 text-body-secondary'>A phone can count and light up. It can never start a match or " +
        "stop a robot.</p>";
    } else {
      html += "<p>It behaves like a real one, so you can see how everything works before you build it.</p>" +
        "<div class='d-flex flex-wrap gap-2'>" + VIRTUAL_TEMPLATES.map(function (template, i) {
          return "<button type='button' class='btn btn-secondary' data-do='simulate' data-arg='" + i + "'>" +
            e(template.label) + "</button>";
        }).join("") + "</div>";
    }
    this.section("how", html + "</div>", force);

    const down = state.transports.filter(function (transport) { return !transport.running && transport.error; });
    const mqttOff = !port;
    let help = "<details class='card card-body mb-3'" + (mqttOff || down.length > 0 ? " open" : "") +
      "><summary><b>It does not show up</b></summary><ul class='mb-0 mt-2'>";
    if (mqttOff) {
      help += "<li class='text-danger'>The FMS is not listening for devices: MQTT is turned off in <a " +
        "href='/setup/settings'>Settings</a>.</li>";
    }
    down.forEach(function (transport) {
      help += "<li class='text-danger'>The FMS is not listening on " + e(transport.name) + ": " +
        e(transport.error || "it is not running") + "</li>";
    });
    help += "<li>Is its light on? If not, it has no power.</li><li>Is it on the field devices' Wi-Fi? Its password may " +
      "have changed.</li><li>Is the FMS computer's address <b class='num'>" + e(address) + "</b> the one in its " +
      "settings?</li><li>Does Windows Firewall on the FMS computer let galaxia-fms through?</li><li>Does it say another " +
      "device's name? Two boards with the same id push each other out.</li></ul></details>";
    this.section("help", help, force);
  },

  // The ready-made devices to choose from, or the one that was chosen.
  kitsHtml: function () {
    const e = DevicePages.escape;
    if (this.kits === null) {
      return "<p>Looking up the ready-made devices.</p>";
    }
    const chosen = this.kit(this.adding.kit);
    if (chosen) {
      const boards = {devkit: "an ESP32 DevKit (Wi-Fi)", eth: "a WT32-ETH01 (network cable)"};
      const parts = chosen.parts.map(function (part) {
        return e(part.name) + (part.optional ? " <span class='text-body-secondary'>(if you want)</span>" : "");
      });
      return "<div class='card card-body mb-3'><div class='d-flex align-items-start gap-2'><div class='me-auto'><h5>" +
        e(chosen.title) + "</h5><p class='mb-0'>" + e(chosen.summary) + "</p></div><button type='button' class='btn " +
        "btn-secondary text-nowrap' data-do='kit' data-arg=''>Another one</button></div><ul class='mt-3 mb-0'>" +
        "<li>Board: " + e(chosen.boards.map(function (board) { return boards[board] || board; }).join(", or ")) +
        "</li>" + (chosen.volts > 0 ? "<li>Its own supply: " + chosen.volts + " V, " + chosen.amps + " A</li>" : "") +
        (parts.length > 0 ? "<li>On it: " + parts.join(", ") + "</li>" : "") + "</ul>" +
        (chosen.notes.length > 0 ? "<details class='mt-2' open><summary><b>Before you build it</b></summary>" +
          "<ul class='mb-0'>" +
          chosen.notes.map(function (note) { return "<li>" + e(note) + "</li>"; }).join("") + "</ul></details>" : "") +
        "</div>";
    }
    let group = "";
    let html = "";
    this.kits.forEach(function (kit) {
      if (kit.group !== group) {
        html += (group ? "</div>" : "") + "<h6 class='mt-3'>" + e(kit.group) + "</h6><div class='job-grid'>";
        group = kit.group;
      }
      html += "<button type='button' class='job-choice' data-do='kit' data-arg='" + e(kit.id) + "'><span><b>" +
        e(kit.title) + "</b><small>" + e(kit.summary) + "</small></span></button>";
    });
    return html + (group ? "</div>" : "") + "<h6 class='mt-4'>Then</h6>";
  },

  kit: function (id) {
    return (this.kits || []).find(function (kit) { return kit.id === id; });
  },

  loadKits: function () {
    if (this.kits === null) {
      DevicePages.request("GET", "/api/v1/device-kits").then(function (data) {
        Electronics.kits = data.kits;
        Electronics.draw(true);
      }, DevicePages.fail);
    }
  },

  // The address phones and labels use: the one devices reach the FMS at, with this page's port.
  address: function () {
    const local = ["localhost", "127.0.0.1", "[::1]"].includes(location.hostname);
    const host = local ? DevicePages.state.mqtt.hosts[0] || location.hostname : location.hostname;
    return location.protocol + "//" + host + (location.port ? ":" + location.port : "");
  },

  qr: function (text, size) {
    const code = qrcode(0, "M");
    code.addData(text);
    code.make();
    return code.createSvgTag({cellSize: size, margin: 2 * size, scalable: true});
  },

  loadSerial: function () {
    if (this.adding.how !== "usb") {
      return;
    }
    DevicePages.request("GET", "/setup/devices/serial/ports").then(function (data) {
      Electronics.serial = data;
      Electronics.draw();
    }, DevicePages.fail);
  },

  serialHtml: function () {
    const e = DevicePages.escape;
    let html = "<p>The cable goes into the computer that runs the FMS. Choose the port the board is on; the FMS then " +
      "keeps it for devices.</p>";
    if (this.serial === null) {
      return html + "<p class='mb-0'>Looking at the ports.</p>";
    }
    const ports = this.serial.ports.filter(function (port) { return port.present || port.chosen; });
    if (ports.length === 0) {
      html += "<p>No USB port with a board on it. Try another cable: many only charge.</p>";
    }
    ports.forEach(function (port) {
      html += "<div class='d-flex align-items-center flex-wrap gap-2 py-2 border-top'><span class='me-auto'><b>" +
        e(port.name) + "</b> <span class='text-body-secondary'>" + e(port.product || port.description || "") + "</span>" +
        (port.state && port.state.error ? "<div class='text-danger'>" + e(port.state.error) + "</div>" : "") + "</span>" +
        "<button type='button' class='btn btn-secondary' data-do='serial' data-id='" + e(port.name) + "' data-arg='" +
        (port.chosen ? "close" : "open") + "'>" + (port.chosen ? "Stop using it" : "Use it") + "</button></div>";
    });
    return html + "<button type='button' class='btn btn-secondary mt-2 align-self-start' data-do='serialAgain'>Look again</button>";
  },

  nameStep: function (info, force) {
    const e = DevicePages.escape;
    const draft = this.draft[info.id] || {};
    const name = draft.name !== undefined ? draft.name : info.name;
    const place = draft.place !== undefined ? draft.place : info.place || this.suggestedPlace(info);
    // Only a device that was let in takes commands. Letting it in is harmless: it does nothing without a job.
    this.section("step", "<div class='card card-body'><p>Is this the one in your hand? " + (info.online ?
      "<button type='button' class='btn btn-secondary ms-2' data-do='meet' data-id='" + e(info.id) +
      "'><i class='bi bi-lightbulb'></i> " + (info.state === "pending" ? "Let it in and make it blink" :
      "Make it blink") + "</button>" : "It is not connected now.") + "</p>" +
      "<div class='mb-3'><label class='form-label' for='newName'>Name</label><input type='text' class='form-control' " +
      "id='newName' maxlength='60' value='" + e(name) + "' data-draft='name' data-id='" + e(info.id) + "'>" +
      "<div class='form-text'>What you would call it on the radio, such as Red goal sensor.</div></div>" +
      "<div class='mb-2'>" + this.placeInput(info, place, "data-draft='place'") + "</div>" +
      "<div class='d-flex flex-wrap gap-2'>" + this.places().map(function (option) {
        return "<button type='button' class='btn btn-outline-secondary btn-sm place-chip" + (option === place ?
          " active' aria-pressed='true" : "") + "' data-do='place' data-id='" + e(info.id) + "' data-arg='" +
          e(option) + "'>" + e(option) + "</button>";
      }).join("") + "</div><div class='d-flex justify-content-between gap-2 mt-4'>" +
      "<a class='btn btn-secondary' href='#add'>Back</a><button type='button' class='btn btn-primary' " +
      "data-do='accept' data-id='" + e(info.id) + "'>" + (info.state === "pending" ? "This is ours, go on" : "Next") +
      "</button></div></div>", force);
  },

  jobsStep: function (info, force) {
    const id = encodeURIComponent(info.id);
    const others = this.let("approved").filter(function (other) {
      return other.id !== info.id && Electronics.jobsOf(other.id).length > 0 &&
        Electronics.channelsOf(other).some(function (channel) {
          return Electronics.channelsOf(info).some(function (own) {
            return own.id === channel.id && own.type === channel.type;
          });
        });
    });
    let html = this.matchNotice() + "<div class='card card-body'><p>Choose a job for each thing the device has. What " +
      "you do not need can stay without one.</p>" + this.jobsHtml(info);
    if (others.length > 0 && !DeviceJobs.isOpen(info.id)) {
      html += "<div class='mt-3 pt-3 border-top'>" + this.copyHtml(info, others) + "</div>";
    }
    this.section("step", html + (DeviceJobs.isOpen(info.id) ? "" : this.nextButtons("add/" + id + "/name",
      "add/" + id + "/check")) + "</div>", force);
  },

  checkStep: function (info, force) {
    const id = encodeURIComponent(info.id);
    const waiting = this.checkable(info).length;
    this.section("step", this.matchNotice() + (this.moves(info) ? this.motionNotice() : "") +
      "<div class='card card-body'><p>Use everything on it once. While you " +
      "try it, its buttons do nothing to the field; stops always work.</p>" + (waiting === 0 ?
      "<p class='text-body-secondary'>Nothing on it has a job, so there is nothing to try.</p>" :
      this.checkRows(info)) + this.nextButtons("add/" + id + "/jobs", "add/" + id + "/done") + "</div>", force);
  },

  doneStep: function (info, force) {
    const e = DevicePages.escape;
    const good = info.health.level === "good";
    const items = info.health.items.map(function (item) {
      return "<li>" + e(item.text) + (item.fix ? ". " + e(item.fix) : "") + "</li>";
    }).join("");
    this.section("step", "<div class='card card-body'><div class='text-center py-3'><i class='bi bi-" + (good ?
      "check-circle-fill text-success" : "info-circle-fill") + " display-4' aria-hidden='true'></i><p class='fs-4 mb-0'>" +
      e(info.name) + (good ? " is ready" : " is set up") + "</p><p class='text-body-secondary'>" + e(info.place) +
      "</p></div>" + (items ? "<p class='mb-1'>Still open:</p><ul>" + items + "</ul>" : "") + "<ul class='job-list'>" +
      this.jobsOf(info.id).map(function (job) { return "<li>" + e(job.text) + "</li>"; }).join("") + "</ul>" +
      this.requiredHtml(info) + "<div class='d-flex flex-wrap gap-2 mt-4'><a class='btn btn-primary' href='#'>Done</a>" +
      "<a class='btn btn-secondary' href='#add'>Add another</a><a class='btn btn-secondary' href='#labels/" +
      encodeURIComponent(info.id) + "'>Print its label</a><a class='btn btn-secondary' href='#map'>Put it on the map</a>" +
      "</div></div>", force);
  },

  // ------------------------------------------------------------------------------------------------------------
  // Checking by hand

  // Begins and ends the check on the FMS as the views that need it open and close.
  checkFor: function (what) {
    if (what === this.checkStarted) {
      return;
    }
    const before = this.checkStarted;
    this.checkStarted = what;
    const end = before === "" ? Promise.resolve() : DevicePages.request("DELETE", "/api/v1/device-check")
      .catch(function () { /* It ends by itself. */ });
    if (what !== "") {
      end.then(function () {
        return DevicePages.post("/api/v1/device-check", {devices: what === "all" ? [] : [what]});
      }).catch(function (error) {
        Electronics.checkStarted = "";
        DevicePages.fail(error);
      });
    }
  },

  checkable: function (info) {
    return this.channelsOf(info).filter(function (channel) {
      return Electronics.jobOf(info.id, channel.id) !== null;
    });
  },

  checkState: function (info, channel) {
    const now = info.checking ? info.checking[channel.id] : "";
    return now || "waiting";
  },

  checkRows: function (info) {
    const e = DevicePages.escape;
    const virtual = (DevicePages.state.virtual || []).some(function (view) { return view.id === info.id; });
    const tries = {
      digital: "Press it and let go, or block the sensor once", counter: "Let one piece through",
      analog: "Change what it measures", encoder: "Turn it", text: "Hold a tag or code to it",
    };
    return this.checkable(info).map(function (channel) {
      const state = Electronics.checkState(info, channel);
      const data = "data-id='" + e(info.id) + "' data-arg='" + e(channel.id) + "'";
      const last = (info.checks || {})[channel.id];
      let hint;
      let buttons = "";
      if (!info.online) {
        hint = "Not connected";
      } else if (state === "ok") {
        hint = "Works";
      } else if (state === "failed") {
        hint = "Does not work. Look at its wires and try again.";
      } else if (channel.dir === "in") {
        hint = state === "half" ? "Good, now let go" : channel.safety ? "Press the stop and release it" :
          tries[channel.type];
      } else {
        hint = channel.moving ? "Hold the button and watch it move" : "Let it show itself, and watch";
      }
      if (info.online && channel.dir === "in" && state !== "ok") {
        buttons += (virtual && channel.type === "digital" ? "<button type='button' class='btn btn-secondary' " +
          "data-do='press' " + data + ">Press it (simulated)</button>" : "") + (state === "failed" ? "" :
          "<button type='button' class='btn btn-secondary' data-do='failed' " + data + ">Nothing happens</button>");
      } else if (info.online && channel.dir === "out") {
        buttons += channel.moving ? "<button type='button' class='btn btn-secondary btn-hold' data-hold='" + e(info.id) +
          "|" + e(channel.id) + "'>Hold to move</button>" : "<button type='button' class='btn btn-secondary' " +
          "data-do='show' " + data + ">Show</button>";
        if (state !== "ok") {
          buttons += "<button type='button' class='btn btn-secondary' data-do='works' " + data + ">It works</button>" +
            "<button type='button' class='btn btn-secondary' data-do='failed' " + data + ">It does not</button>";
        }
      }
      const icons = {ok: "check-circle-fill text-success", failed: "x-octagon-fill text-danger", half: "circle-half",
        waiting: "circle"};
      return "<div class='channel-row' data-row='" + e(info.id) + "|" + e(channel.id) + "'><i class='bi bi-" +
        icons[state] + " channel-icon' aria-hidden='true'></i><div class='channel-text'><b>" +
        e(Electronics.channelName(channel)) + "</b> " + (channel.dir === "in" ? "<span data-live='" + e(info.id) + "|" +
        e(channel.id) + "'></span>" : DevicePages.outputHtml(info.id, channel)) + "<div>" + e(hint) + "</div>" +
        (last && state === "waiting" ? "<div class='small text-body-secondary'>Last time, " +
        e(Electronics.day(last.time)) + ": " + (last.ok ? "worked" : "did not work") + "</div>" : "") +
        "</div><div class='channel-buttons'>" + buttons + "</div></div>";
    }).join("");
  },

  checkView: function (parts, force) {
    const e = DevicePages.escape;
    const devices = this.let("approved").filter(function (info) {
      return Electronics.checkable(info).length > 0;
    }).sort(function (a, b) { return a.place.localeCompare(b.place) || a.name.localeCompare(b.name); });
    const counts = {ok: 0, failed: 0, all: 0};
    devices.forEach(function (info) {
      Electronics.checkable(info).forEach(function (channel) {
        counts.all++;
        const state = Electronics.checkState(info, channel);
        if (counts[state] !== undefined) {
          counts[state]++;
        }
      });
    });
    const share = counts.all === 0 ? 0 : Math.round(100 * (counts.ok + counts.failed) / counts.all);
    this.section("title", this.title("Check the field", ""), force);
    this.section("progress", this.matchNotice() + this.motionNotice() + "<div class='check-progress'><div class='d-flex gap-3'><b class='num'>" +
      (counts.ok + counts.failed) + " of " + counts.all + " tried</b>" + (counts.failed > 0 ?
      "<b class='text-danger num'>" + counts.failed + (counts.failed === 1 ? " does" : " do") + " not work</b>" : "") +
      (counts.all > 0 && counts.ok === counts.all ? "<b class='text-success'>Everything works</b>" : "") + "</div>" +
      "<div class='progress mt-2' role='progressbar' aria-label='Tried' aria-valuenow='" + share + "' " +
      "aria-valuemin='0' aria-valuemax='100'><div class='progress-bar bg-success' style='width: " + share +
      "%'></div></div></div><p class='text-body-secondary'>Walk around the field with your phone and use everything " +
      "once. Until you leave this page the buttons do nothing to the field; stops always work.</p>", force);
    this.section("devices", devices.length === 0 ? "<p>No device has a job yet, so there is nothing to check.</p>" :
      devices.map(function (info) {
        return "<div class='card card-body mb-3'><div class='d-flex align-items-center gap-2'><h5 class='me-auto mb-0'>" +
          e(info.name) + " <small class='text-body-secondary'>" + e(info.place) + "</small></h5>" + (info.online ?
          "<button type='button' class='btn btn-secondary' data-do='identify' data-id='" + e(info.id) +
          "'>Blink</button>" : "<span class='badge text-bg-danger'>Not connected</span>") + "</div>" +
          Electronics.checkRows(info) + "</div>";
      }).join(""), force);
  },

  // A part that moves only moves while its button is held: the FMS is told again and again, and stops it when it
  // hears nothing.
  startHolding: function () {
    const url = function (key) {
      const [id, channel] = key.split("|");
      return DeviceJobs.url(id, channel, "move");
    };
    const stop = function () {
      const held = Electronics.moving;
      if (held !== null) {
        Electronics.moving = null;
        clearInterval(held.timer);
        DevicePages.post(url(held.key), {level: 0}).catch(function () { /* It stops by itself. */ });
      }
    };
    $(document).on("pointerdown", "[data-hold]", function (event) {
      event.preventDefault();
      stop();
      const key = $(this).attr("data-hold");
      const move = function () {
        DevicePages.post(url(key), {level: 1}).catch(function (error) {
          stop();
          DevicePages.fail(error);
        });
      };
      Electronics.moving = {key: key, timer: setInterval(move, 250)};
      move();
    });
    $(document).on("pointerup pointercancel", stop);
    $(document).on("contextmenu", "[data-hold]", function (event) { event.preventDefault(); });
    window.addEventListener("blur", stop);
    window.addEventListener("hashchange", stop);
  },

  // ------------------------------------------------------------------------------------------------------------
  // Labels

  labelsView: function (parts, force) {
    const e = DevicePages.escape;
    const devices = this.let("approved").filter(function (info) { return !parts[1] || info.id === parts[1]; });
    this.section("title", "<div class='d-print-none'>" + this.title("Labels", parts[1] ? "device/" +
      encodeURIComponent(parts[1]) : "", "<button type='button' class='btn btn-primary' data-do='print'>" +
      "<i class='bi bi-printer'></i> Print</button>") + "<p class='text-body-secondary'>Stick one on each device. " +
      "Scanning it opens the device here, with what is wrong and how to replace it.</p></div>", force);
    this.section("labels", "<div class='labels'>" + devices.map(function (info) {
      return "<div class='device-label'>" + Electronics.qr(Electronics.address() + "/setup/electronics#device/" +
        encodeURIComponent(info.id), 3) + "<div><b>" + e(info.name) + "</b><span>" + e(info.place) + "</span><small>" +
        e(info.id) + "</small></div></div>";
    }).join("") + "</div>" + (devices.length === 0 ? "<p>There are no devices to make labels for.</p>" : ""), force);
  },

  // ------------------------------------------------------------------------------------------------------------
  // What the buttons do

  post: function (id, end, body) {
    return DevicePages.post("/api/v1/devices/" + encodeURIComponent(id) + "/" + end, body);
  },

  change: function (id, changes) {
    return DevicePages.request("PATCH", "/api/v1/devices/" + encodeURIComponent(id), changes)
      .catch(DevicePages.fail);
  },

  simple: function (end, done) {
    return function (id) {
      Electronics.post(id, end).then(function () {
        if (done) {
          DevicePages.notify(done, "success");
        }
      }).catch(DevicePages.fail);
    };
  },

  loadPlan: function (id) {
    const replacing = this.replacing;
    replacing.error = "";
    replacing.swaps = null;
    replacing.channels = {};
    if (!replacing.with) {
      this.draw(true);
      return;
    }
    DevicePages.request("GET", "/api/v1/devices/" + encodeURIComponent(id) + "/replacement/" +
      encodeURIComponent(replacing.with)).then(function (data) {
      replacing.swaps = data.channels;
      Electronics.draw(true);
    }, function (error) {
      replacing.error = error.message;
      Electronics.draw(true);
    });
  },

  loadFirmware: function () {
    return DevicePages.request("GET", "/api/v1/device-firmware").then(function (data) {
      Electronics.firmware = data.files;
      Electronics.draw(true);
    }).catch(DevicePages.fail);
  },
};

Electronics.actions = {
  identify: Electronics.simple("identify"),
  unblock: Electronics.simple("unblock"),
  "accept-key": Electronics.simple("accept-key", "Its new key is accepted. It connects again in a moment."),
  "clear-faults": Electronics.simple("clear-faults", "The fault is cleared."),
  restart: Electronics.simple("restart", "It restarts now."),

  allowMotion: function () {
    if (confirm("Is everybody clear of the moving parts?")) {
      DevicePages.post("/api/v1/device-motion/allow", {}).catch(DevicePages.fail);
    }
  },

  stopMotion: function () {
    DevicePages.post("/api/v1/device-motion/stop", {}).catch(DevicePages.fail);
  },

  block: function (id) {
    const info = DevicePages.device(id);
    if (info.state === "pending" || confirm("Block " + info.name + "? The FMS refuses it until you let it back in.")) {
      this.post(id, "block").catch(DevicePages.fail);
    }
  },

  remove: function (id) {
    const info = DevicePages.device(id);
    if (!confirm("Remove " + info.name + " and what it does? If it connects again, it is a new device.")) {
      return;
    }
    DevicePages.request("DELETE", "/api/v1/devices/" + encodeURIComponent(id)).then(function () {
      Electronics.go("");
    }).catch(DevicePages.fail);
  },

  chooseJob: function (id, channel) {
    DeviceJobs.open(id, channel, this.jobOf(id, channel)).catch(DevicePages.fail);
  },

  clearJob: function (id, channel) {
    DevicePages.request("DELETE", DeviceJobs.url(id, channel, "job")).catch(DevicePages.fail);
  },

  copy: function (id, arg) {
    this.post(id, "copy", {from: $("#copyFrom").val(), mirror: arg === "mirror"}).then(function () {
      DevicePages.notify("Copied.", "success");
    }).catch(DevicePages.fail);
  },

  how: function (id, arg) {
    this.adding.how = arg;
    this.adding.kit = "";
    this.loadSerial();
    if (arg === "empty") {
      this.loadKits();
    }
    this.draw(true);
  },

  kit: function (id, arg) {
    this.adding.kit = arg;
    this.draw(true);
  },

  serial: function (port, arg) {
    DevicePages.post("/setup/devices/serial/ports", {port: port, open: arg === "open"}).then(function (data) {
      Electronics.serial = data;
      Electronics.draw(true);
    }).catch(DevicePages.fail);
  },

  serialAgain: function () {
    this.loadSerial();
  },

  simulate: function (id, arg) {
    const template = VIRTUAL_TEMPLATES[Number(arg)];
    let n = 1;
    while (DevicePages.device(template.id + "-" + n) !== null) {
      n++;
    }
    DevicePages.post("/setup/devices/virtual/create", {manifest: {
      id: template.id + "-" + n, name: template.name + " " + n, channels: template.channels,
    }}).catch(DevicePages.fail);
  },

  place: function (id, arg) {
    this.draft[id] = this.draft[id] || {};
    this.draft[id].place = arg;
    this.draw(true);
  },

  // A device that is let in connects again with its new rights, so blinking has to wait until it is back.
  meet: function (id) {
    const blink = function (tries) {
      return Electronics.post(id, "identify").catch(function (error) {
        if (tries === 0) {
          throw error;
        }
        return new Promise(function (resolve) { setTimeout(resolve, 700); }).then(function () {
          return blink(tries - 1);
        });
      });
    };
    const letIn = DevicePages.device(id).state === "pending" ? this.post(id, "approve") : Promise.resolve();
    letIn.then(function () { return blink(12); }).then(function () {
      DevicePages.notify("It blinks for five seconds. If it is another one that blinks, go back and choose again.",
        "success");
    }).catch(DevicePages.fail);
  },

  // Lets a device in, if that was not done yet: a person says that it is theirs, and names it.
  accept: function (id) {
    const info = DevicePages.device(id);
    const changes = {name: $("#newName").val().trim(), place: $("#devicePlace").val().trim()};
    if (changes.name === "") {
      $("#newName").trigger("focus");
      return;
    }
    const approve = info.state === "pending" ? this.post(id, "approve") : Promise.resolve();
    approve.then(function () {
      return DevicePages.request("PATCH", "/api/v1/devices/" + encodeURIComponent(id), changes);
    }).then(function () {
      info.state = "approved";
      Object.assign(info, changes);
      delete Electronics.draft[id];
      Electronics.go("add", id, "jobs");
    }).catch(DevicePages.fail);
  },

  show: function (id, channel) {
    DevicePages.post(DeviceJobs.url(id, channel, "show")).catch(DevicePages.fail);
  },

  works: function (id, channel) {
    DevicePages.post(DeviceJobs.url(id, channel, "checked"), {ok: true}).catch(DevicePages.fail);
  },

  failed: function (id, channel) {
    DevicePages.post(DeviceJobs.url(id, channel, "checked"), {ok: false}).catch(DevicePages.fail);
  },

  // A simulated button is pressed and let go. A stop circuit reads 0 while its button is pressed.
  press: function (id, channelId) {
    const channel = DevicePages.channel(id, channelId);
    const url = "/setup/devices/virtual/" + encodeURIComponent(id) + "/input";
    const rest = channel.safety ? 1 : 0;
    const set = function (value) { return DevicePages.post(url, {channel: channelId, value: value}); };
    set(rest).then(function () { return set(1 - rest); }).then(function () {
      setTimeout(function () { set(rest).catch(DevicePages.fail); }, 400);
    }).catch(DevicePages.fail);
  },

  startReplace: function () {
    this.replacing = {with: "", swaps: null, channels: {}, error: ""};
    this.draw(true);
  },

  replace: function (id) {
    const next = this.replacing.with;
    this.post(id, "replacement/" + encodeURIComponent(next), {channels: this.replacing.channels}).then(function () {
      DevicePages.notify("Replaced. Try the new one before the next match.", "success");
      Electronics.go("add", next, "check");
    }).catch(DevicePages.fail);
  },

  showFirmware: function () {
    this.loadFirmware();
  },

  update: function (id, file) {
    this.post(id, "update", {file: file}).then(function () {
      Electronics.firmware = null;
      DevicePages.notify("The board loads it now. This takes about a minute.", "success");
      Electronics.draw(true);
    }).catch(DevicePages.fail);
  },

  deleteFirmware: function (id, file) {
    if (confirm("Delete " + file + "?")) {
      DevicePages.request("DELETE", "/api/v1/device-firmware/" + encodeURIComponent(file)).then(function () {
        return Electronics.loadFirmware();
      }).catch(DevicePages.fail);
    }
  },

  cancelMore: function () {
    this.replacing = null;
    this.firmware = null;
    this.draw(true);
  },

  print: function () {
    window.print();
  },
};

$(document).on("change", "#replaceWith", function () {
  Electronics.replacing.with = this.value;
  Electronics.loadPlan(Electronics.parts()[1]);
});

$(document).on("change", "#firmwareFile", function () {
  const file = this.files[0];
  if (!file) {
    return;
  }
  const name = file.name.replace(/[^a-zA-Z0-9._-]+/g, "-").replace(/^[^a-zA-Z0-9]+/, "");
  fetch("/api/v1/device-firmware/" + encodeURIComponent(name), {method: "PUT", body: file}).then(function (response) {
    return response.json().then(function (data) {
      if (!response.ok) {
        throw new Error(data.error);
      }
      return Electronics.loadFirmware();
    });
  }).catch(DevicePages.fail);
});

$(function () {
  Electronics.start();
});

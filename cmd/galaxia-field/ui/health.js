"use strict";
// The Health tab: the field hardware over the whole event. For each thing the field keeps trying to reach, a
// timeline of when it was connected, trying or lost, its uptime while it was needed, its drops and its errors; the
// switch's ports with their link drops and error counters; and a log of what happened. Uses $, el, api, toast,
// modal, closeModal, linkIcons and linkStates from app.js.

(() => {
  let report = null;
  let timer = null;
  const open = new Set();

  window.healthTab = (show) => {
    clearInterval(timer);
    if (show) {
      load();
      timer = setInterval(load, 5000);
    }
  };

  async function load() {
    try {
      report = await api("/api/health");
    } catch (error) {
      notice(error.message);
      return;
    }
    notice(report.switch.readError ? "Could not read the switch at the last try: " + report.switch.readError : "");
    render();
  }

  function notice(text) {
    const node = $("#health-notice");
    node.className = "notice error" + (text ? "" : " hidden");
    node.textContent = text;
  }

  // Go sends a time never set as year 1.
  const isSet = (value) => !!value && new Date(value).getFullYear() > 2000;
  const time = (value) => new Date(value).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
  const dateTime = (value) => {
    const date = new Date(value);
    const today = new Date().toDateString() === date.toDateString();
    return (today ? "" : date.toLocaleDateString([], { weekday: "short", day: "numeric", month: "short" }) + " ") +
      date.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", second: "2-digit" });
  };
  function length(seconds) {
    seconds = Math.max(0, Math.round(seconds));
    if (seconds < 60) return seconds + " s";
    if (seconds < 3600) return Math.floor(seconds / 60) + " min";
    if (seconds < 48 * 3600) return Math.floor(seconds / 3600) + " h " + Math.floor((seconds % 3600) / 60) + " min";
    return Math.floor(seconds / 86400) + " days";
  }
  const percent = (fraction) => fraction < 0 ? "–" :
    (fraction >= 0.9995 ? "100" : (Math.floor(fraction * 1000) / 10).toFixed(1)) + "%";
  const uptimeLevel = (fraction) => fraction < 0 ? "off" : fraction >= 0.99 ? "ok" : fraction >= 0.95 ? "trying" : "lost";

  const groups = [
    { name: "Field hardware", match: (item) => ["radio", "switch", "fms", "router"].includes(item.kind) },
    { name: "Robots", match: (item) => item.kind === "robot" },
    { name: "Field devices", match: (item) => item.kind === "device" || item.kind === "phone" },
    { name: "Cameras", match: (item) => item.kind === "camera" },
  ];

  function render() {
    if (!report) return;
    const started = new Date(report.started).getTime();
    const now = new Date(report.now).getTime();
    const span = Math.max(1, now - started);
    renderStats(span);
    $("#health-groups").replaceChildren(...groups.map((group) => {
      const items = report.items.filter(group.match);
      if (!items.length) return null;
      return el("div", { class: "health-card" },
        el("div", { class: "health-card-head" },
          el("h3", {}, group.name),
          el("div", { class: "health-axis muted" }, el("span", {}, time(report.started)), el("span", {}, "now"))),
        ...items.map((item) => itemRow(item, started, span)));
    }).filter(Boolean));
    if (!report.items.length) {
      $("#health-groups").replaceChildren(el("div", { class: "health-card muted" },
        "Nothing recorded yet. The radio, switch and Galaxia show here as soon as the field app tries to reach them."));
    }
    renderPorts();
    renderLog();
  }

  function renderStats(span) {
    const hardware = report.items.filter(groups[0].match);
    let up = 0, wanted = 0, drops = 0, failures = 0;
    for (const item of report.items) {
      drops += item.drops;
      failures += item.failures;
    }
    for (const item of hardware) {
      up += item.upSeconds;
      wanted += item.wantedSeconds;
    }
    let portErrors = 0, flaps = 0;
    for (const port of report.ports) {
      portErrors += port.inErrors + port.outErrors;
      flaps += port.flaps;
    }
    const fraction = wanted > 0 ? up / wanted : -1;
    const stat = (value, label, level = "") => el("div", { class: "health-stat " + level },
      el("b", {}, value), el("span", {}, label));
    $("#health-stats").replaceChildren(
      stat(length(span / 1000), "since " + dateTime(report.started)),
      stat(percent(fraction), "field hardware uptime", uptimeLevel(fraction)),
      stat(String(drops), drops === 1 ? "connection dropped" : "connections dropped", drops ? "lost" : "ok"),
      stat(String(failures), failures === 1 ? "failed check" : "failed checks", failures ? "trying" : "ok"),
      stat(String(portErrors), "switch port errors", portErrors ? "trying" : "ok"),
      stat(String(flaps), flaps === 1 ? "cable link drop" : "cable link drops", flaps ? "trying" : "ok"),
      report.switch.uptimeSeconds ? stat(length(report.switch.uptimeSeconds), "switch up for" +
        (report.switch.restarts ? ` · ${report.switch.restarts} restart${report.switch.restarts === 1 ? "" : "s"}` : ""),
        report.switch.restarts ? "lost" : "") : null);
  }

  function timeline(item, started, span) {
    const bar = el("div", { class: "health-timeline" });
    for (const segment of item.segments) {
      const from = Math.max(started, new Date(segment.start).getTime());
      const to = isSet(segment.end) ? new Date(segment.end).getTime() : started + span;
      if (to <= from) continue;
      const left = ((from - started) / span) * 100;
      const width = Math.max(0.25, ((to - from) / span) * 100);
      bar.append(el("i", {
        class: "seg " + segment.state, style: `left:${left}%;width:${width}%`,
        title: `${segmentName(segment.state)} · ${time(segment.start)}–${isSet(segment.end) ? time(segment.end) : "now"} (${length((to - from) / 1000)})`,
      }));
    }
    return bar;
  }

  function segmentName(state) {
    if (state === "gap") return "Field app not running";
    return (linkStates[state] || { label: state }).label;
  }

  function itemRow(item, started, span) {
    const uptime = report.uptime[item.id];
    const level = item.state === "gap" ? "off" : (linkStates[item.state] || linkStates.off).level;
    const errors = item.errors || [];
    const expanded = open.has(item.id);
    const row = el("div", { class: "health-row " + level + (expanded ? " open" : "") },
      el("button", { class: "health-row-main", onclick: () => { expanded ? open.delete(item.id) : open.add(item.id); render(); } },
        el("div", { class: "health-icon" }, linkIcons[item.kind] || "💻"),
        el("div", { class: "health-name" },
          el("div", {}, item.name),
          el("div", { class: "muted" }, [item.target, item.detail].filter(Boolean).join(" · "))),
        timeline(item, started, span),
        el("div", { class: "health-num " + uptimeLevel(uptime) }, el("b", {}, percent(uptime)), el("span", {}, "uptime")),
        el("div", { class: "health-num" + (item.drops ? " lost" : "") }, el("b", {}, item.drops), el("span", {}, "drops")),
        el("div", { class: "health-num" + (item.failures ? " trying" : "") }, el("b", {}, item.failures), el("span", {}, "errors")),
        el("span", { class: "link-pill " + level }, el("i", { class: "link-pill-dot" }), segmentName(item.state))));
    if (expanded) {
      row.append(el("div", { class: "health-detail" },
        el("div", { class: "muted" }, `First tried ${dateTime(item.firstSeen)} · connected ${length(item.upSeconds)} of the ${length(item.wantedSeconds)} it was needed`),
        errors.length ? el("table", { class: "health-errors" },
          el("tr", {}, el("th", {}, "Why it was not connected"), el("th", {}, "Times"), el("th", {}, "Last")),
          ...errors.map((error) => el("tr", {}, el("td", {}, error.text), el("td", {}, error.count), el("td", {}, dateTime(error.last)))))
          : el("div", { class: "muted" }, "No errors so far.")));
    }
    return row;
  }

  function renderPorts() {
    const note = $("#health-switch-note");
    const ports = report.ports.filter((port) => port.role || port.up || port.flaps || port.inErrors || port.outErrors);
    if (!report.ports.length) {
      note.textContent = "";
      $("#health-ports").replaceChildren(el("div", { class: "muted health-empty" },
        "The app reads the switch's ports when it can reach the switch over SNMP (the ProCurve 1700 driver on Setup)."));
      return;
    }
    note.textContent = isSet(report.switch.read) ? "· read " + dateTime(report.switch.read) : "";
    $("#health-ports").replaceChildren(el("table", { class: "vlan-table health-port-table" },
      el("tr", {}, ...["Port", "Link", "Cable link drops", "Errors in", "Errors out", "Last error"].map((name) => el("th", {}, name))),
      ...ports.map((port) => el("tr", { class: port.inErrors + port.outErrors ? "warn" : "" },
        el("td", {}, port.label),
        el("td", {}, el("span", { class: "link-pill " + (port.up ? "ok" : port.role ? "lost" : "off") },
          el("i", { class: "link-pill-dot" }), port.up ? "Up" + (port.speed ? " · " + port.speed : "") : "No link")),
        el("td", {}, port.flaps),
        el("td", {}, port.inErrors),
        el("td", {}, port.outErrors),
        el("td", {}, isSet(port.lastError) ? dateTime(port.lastError) : "–")))));
  }

  function renderLog() {
    const problemsOnly = $("#health-problems").checked;
    const events = report.events.filter((event) => !problemsOnly || event.state === "lost" || event.state === "trying" ||
      event.state === "gap").slice(0, 300);
    $("#health-log").replaceChildren(...(events.length ? events.map((event) =>
      el("div", { class: "health-event " + ((linkStates[event.state] || {}).level || "off") },
        el("span", { class: "health-event-time" }, dateTime(event.time)),
        el("span", { class: "health-event-icon" }, linkIcons[event.kind] || (event.kind === "port" ? "🔌" : "🖥️")),
        el("span", { class: "health-event-name" }, event.name),
        el("span", { class: "health-event-text" }, event.text)))
      : [el("div", { class: "muted health-empty" }, "Nothing yet.")]));
  }

  $("#health-problems").onchange = renderLog;

  $("#health-reset").onclick = () => {
    modal("Start a new event?", el("div", {},
      el("p", {}, "The history so far is cleared: uptimes, drops, errors, the switch's port counters and the log start again from now."),
      el("p", { class: "muted" }, "Download the report first if you want to keep it.")), [
      el("button", { class: "btn ghost", onclick: closeModal }, "Cancel"),
      el("button", {
        class: "btn primary", onclick: async () => {
          closeModal();
          try {
            report = await api("/api/health/reset", { method: "POST" });
            open.clear();
            render();
            toast("A new event started");
          } catch (error) {
            toast(error.message, true);
          }
        },
      }, "Start a new event"),
    ]);
  };

  // The report as a spreadsheet: one table per section, in one CSV file.
  $("#health-download").onclick = () => {
    if (!report) return;
    const cell = (value) => {
      const text = String(value === undefined || value === null ? "" : value);
      return /[",\n]/.test(text) ? '"' + text.replace(/"/g, '""') + '"' : text;
    };
    const rows = [["Galaxia field health", "from " + new Date(report.started).toLocaleString(), "to " + new Date(report.now).toLocaleString()], [],
      ["Name", "Kind", "Address", "State now", "Uptime %", "Connected (min)", "Needed (min)", "Drops", "Errors", "Most common error"]];
    for (const item of report.items) {
      const uptime = report.uptime[item.id];
      const common = (item.errors || [])[0];
      rows.push([item.name, item.kind, item.target, item.state, uptime < 0 ? "" : (uptime * 100).toFixed(2),
        (item.upSeconds / 60).toFixed(1), (item.wantedSeconds / 60).toFixed(1), item.drops, item.failures,
        common ? `${common.text} (${common.count}×)` : ""]);
    }
    rows.push([], ["Switch port", "Link now", "Speed", "Cable link drops", "Errors in", "Errors out"]);
    for (const port of report.ports) rows.push([port.label, port.up ? "up" : "down", port.speed, port.flaps, port.inErrors, port.outErrors]);
    rows.push([], ["Time", "What", "Happened"]);
    for (const event of report.events) rows.push([new Date(event.time).toLocaleString(), event.name, event.text]);
    const blob = new Blob([rows.map((row) => row.map(cell).join(",")).join("\r\n")], { type: "text/csv" });
    const link = el("a", { href: URL.createObjectURL(blob), download: `field-health-${new Date().toISOString().slice(0, 10)}.csv` });
    document.body.append(link);
    link.click();
    link.remove();
    setTimeout(() => URL.revokeObjectURL(link.href), 1000);
  };

  if (location.hash === "#health") window.healthTab(true);
})();

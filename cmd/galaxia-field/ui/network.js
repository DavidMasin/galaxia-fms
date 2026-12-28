"use strict";
// The Network tab: a live map of the field network, drawn as an SVG, with the cables data travels along, and a
// panel for choosing what each port and device may reach and do. Uses $, el, api, toast and modal from app.js.

(() => {
  const SVG = "http://www.w3.org/2000/svg";
  const svgEl = (tag, attributes = {}, ...children) => {
    const node = document.createElementNS(SVG, tag);
    for (const [key, value] of Object.entries(attributes)) {
      if (value === undefined || value === null || value === false) continue;
      if (key.startsWith("on")) node.addEventListener(key.slice(2), value);
      else node.setAttribute(key, value);
    }
    for (const child of children.flat()) {
      if (child === null || child === undefined || child === false) continue;
      node.append(child instanceof Node ? child : document.createTextNode(String(child)));
    }
    return node;
  };

  const W = 1200;
  const SWITCH = { x0: 40, x1: 1160, top: 318, bottom: 432 };
  const nodeIcon = (kind, attributes) => icon(kind === "fms" ? "monitor" : iconDrawings[kind] ? kind : "computer", attributes);
  const badgeIcons = { "read-only": "look", referee: "referee", scorer: "scorer", admin: "admin" };
  const kindNames = { fms: "This computer", radio: "Field radio", robot: "Robot", ds: "Driver station",
    device: "Field device", phone: "Phone or tablet", router: "Wi-Fi access point", computer: "Computer",
    camera: "Computer with field cameras" };
  // The field's own things, which have no rules of their own.
  const fieldKinds = ["fms", "radio", "robot", "switch"];
  const flowKinds = {
    control: { name: "Driver station ↔ FMS", color: "#f2b233" },
    drive: { name: "Driver station ↔ robot", color: "#45c986" },
    device: { name: "Field devices", color: "#4fb9d8" },
    web: { name: "Galaxia pages", color: "#b79cf0" },
    config: { name: "FMS ↔ radio", color: "#edf3f5" },
    camera: { name: "Field cameras", color: "#f08bb4" },
  };
  const networkChoices = [
    ["", "As the mode sets it", "The port stays as the field modes leave it."],
    ["field", "Field network", "The FMS, Galaxia, field devices, phones and other computers on the field network."],
    ["station", "A station's robot", "Joins one station's network, like that station's driver station: it sees that robot, and the FMS through the field radio."],
    ["team", "A team's robot, wherever it plays", "Like a station's robot, but the app moves the port to the team's station whenever a match puts the team somewhere else."],
    ["isolated", "Isolated", "A network of its own: the computer has a link and nothing to talk to."],
    ["internet", "The venue's internet", "The internet VLAN (Setup → Internet): straight onto the venue's network, with nothing on the field to talk to."],
    ["off", "Switched off", "The switch turns the port off."],
  ];
  const galaxiaChoices = [
    ["", "Logs in as usual", "Nothing special: whoever uses it logs in, if Galaxia asks for logins."],
    ["blocked", "Kept out", "Galaxia answers nothing to it: no pages, no API."],
    ["read-only", "Audience (read only)", "Signed in to look: displays, reports, rankings, match review. It cannot change anything."],
    ["referee", "Referee", "Signed in to the referee panel and the field-element pages for phones."],
    ["scorer", "Scorer", "Signed in to the scoring panels and match review edits."],
    ["admin", "Admin", "Signed in to everything, starting matches included. Only for the field's own computers."],
  ];
  const fieldAppChoices = [
    ["", "Watch", "Can see the field and this map, as any computer on the network can."],
    ["blocked", "Kept out", "This app answers nothing to it, the driver station app included."],
    ["control", "Control the field", "Can change modes, put them back and run the practice timer without the field key."],
  ];
  const internetChoices = [
    ["", "As Setup says", "Follows Setup → Internet: phones and tablets on the Wi-Fi get it while it is on, if that is ticked."],
    ["allow", "Allowed", "Gets the internet whenever it is on."],
    ["block", "Kept off", "Never gets the internet: its name lookups are refused. Galaxia still works."],
  ];
  const shareChoices = [
    ["", "No access", "Cannot open the shared folder on this computer."],
    ["read", "Read", "Can open the shared folder and copy files from it, signed in as the read account."],
    ["write", "Read and write", "Can also add, change and delete files, signed in as the write account."],
  ];
  // A device can also be kept out where its port lets it in.
  const deviceShareChoices = [["", ""], ["none", "No access", "Cannot open the shared folder, whatever its port allows."],
    ...shareChoices.slice(1)];
  const presets = [
    { name: "Scoring table", rule: { network: "field", galaxia: "scorer", fieldApp: "" } },
    { name: "Referee", rule: { network: "field", galaxia: "referee", fieldApp: "" } },
    { name: "Audience or pit screen", rule: { network: "field", galaxia: "read-only", fieldApp: "" } },
    { name: "Field crew", rule: { network: "field", galaxia: "admin", fieldApp: "control" } },
    { name: "Team pit laptop", rule: { network: "team", galaxia: "read-only", fieldApp: "blocked" } },
    { name: "Guest", rule: { network: "isolated", galaxia: "blocked", fieldApp: "blocked" } },
  ];

  let map = null;
  let active = false;
  let timer = null;
  let selected = null; // {type: "port"|"node"|"share"|"robot", id}
  let dirty = false;
  const hiddenKinds = new Set();
  let applyWatch = null;

  window.networkTab = (show) => {
    active = show;
    clearInterval(timer);
    if (show) {
      load();
      timer = setInterval(load, 3000);
    }
  };

  async function load() {
    try {
      map = withLists(await api("/api/network"));
      render();
    } catch (error) {
      showNotice(error.message, true);
    }
  }

  // Every list the tab loops over, as a list even when the app sent null or left it out (an older app does that
  // when the field has nothing in it yet).
  function withLists(data) {
    const list = (value) => (Array.isArray(value) ? value : []);
    data.nodes = list(data.nodes);
    data.flows = list(data.flows).map((flow) => ({ ...flow, path: list(flow.path) }));
    data.commands = list(data.commands);
    data.problems = list(data.problems);
    data.stations = list(data.stations);
    data.apply = { ...(data.apply || {}), log: list(data.apply && data.apply.log) };
    data.switch = { ...(data.switch || {}) };
    data.switch.ports = list(data.switch.ports).map((port) => ({ ...port, nodes: list(port.nodes) }));
    return data;
  }

  function showNotice(text, bad = false) {
    const notice = $("#net-notice");
    if (!text) { notice.classList.add("hidden"); return; }
    notice.className = "notice " + (bad ? "error" : "info");
    notice.replaceChildren(...(Array.isArray(text) ? text : [text]));
  }

  // -------------------------------------------------------------- layout
  function portCount() { return map.switch.ports.length; }
  function portX(port) {
    const columns = Math.ceil(portCount() / 2);
    const step = (SWITCH.x1 - SWITCH.x0 - 255) / Math.max(1, columns - 1);
    return SWITCH.x0 + 230 + (Math.ceil(port / 2) - 1) * step;
  }
  function portY(port) { return port % 2 === 1 ? 353 : 397; }

  function clamp(value, low, high) { return Math.max(low, Math.min(high, value)); }
  function nodeById(id) { return map.nodes.find((node) => node.id === id); }
  function portByNumber(number) { return map.switch.ports.find((port) => port.port === number); }

  function layout() {
    const positions = {};
    const nodes = map.nodes;
    // Above the switch: this computer, the field radio and the robots it links; and anything not yet placed.
    const fmsNode = nodeById("fms"), radioNode = nodeById("radio");
    const fmsX = fmsNode && fmsNode.port ? portX(fmsNode.port) : 500;
    const radioX = radioNode && radioNode.port ? portX(radioNode.port) : 760;
    // Two ports in one column (7 and 8, say) would put both on one spot: spread them apart.
    const apart = Math.abs(fmsX - radioX) < 260 ? (260 - Math.abs(fmsX - radioX)) / 2 : 0;
    const fmsLeft = fmsX <= radioX;
    positions.fms = { x: clamp(fmsX + (fmsLeft ? -apart : apart), 120, 1080), y: 190 };
    if (radioNode) positions.radio = { x: clamp(radioX + (fmsLeft ? apart : -apart), 120, 1080), y: 190 };
    const robots = nodes.filter((node) => node.kind === "robot");
    const robotCenter = positions.radio ? positions.radio.x : 760;
    robots.forEach((robot, i) => {
      const spread = Math.min(130, 700 / Math.max(1, robots.length));
      positions[robot.id] = { x: clamp(robotCenter + (i - (robots.length - 1) / 2) * spread, 300, 1140), y: 62 };
    });
    const unplaced = nodes.filter((node) => !node.port && node.kind !== "robot" && node.kind !== "switch" &&
      node.kind !== "fms" && node.kind !== "radio");
    unplaced.forEach((node, i) => { positions[node.id] = { x: 70 + (i % 3) * 110, y: 80 + Math.floor(i / 3) * 105 }; });
    // Below: what is wired to a port, in port order, and what is on its Wi-Fi under it.
    const wired = nodes.filter((node) => node.port && node.parent === "switch" && !positions[node.id]);
    const count = wired.length;
    const left = 80, right = 1120;
    wired.forEach((node, i) => {
      let x = count === 1 ? portX(node.port) : left + (right - left) * (i / Math.max(1, count - 1));
      // Close to its port, when there is room.
      x = count < 8 ? (x + portX(node.port)) / 2 : x;
      positions[node.id] = { x, y: count > 9 && i % 2 ? 630 : 545 };
    });
    for (const parent of nodes.filter((node) => node.kind === "router")) {
      const children = nodes.filter((node) => node.parent === parent.id);
      const base = positions[parent.id] || { x: portX(parent.port), y: 545 };
      children.forEach((child, i) => {
        const spread = Math.min(150, 1000 / Math.max(1, children.length));
        let x = base.x + (i - (children.length - 1) / 2) * spread;
        x = Math.max(60, Math.min(W - 60, x));
        positions[child.id] = { x, y: 715 };
      });
    }
    return positions;
  }

  // -------------------------------------------------------------- drawing
  // Lighter than the alliance colours of buttons: thin lines on a dark ground.
  const cableColors = { field: "#8fa6b0", red: "#f0575c", blue: "#6f94ff", trunk: "#b79cf0", off: "#566a74", other: "#c9b38a" };

  function vlanColor(port) {
    if (!port) return cableColors.field;
    if (!port.enabled) return cableColors.off;
    if (port.trunk) return cableColors.trunk;
    const name = port.vlanName || "";
    if (name.startsWith("RED")) return cableColors.red;
    if (name.startsWith("BLUE")) return cableColors.blue;
    if (name === "FIELD") return cableColors.field;
    if (name === "ISOLATED") return cableColors.off;
    return cableColors.other;
  }

  function cablePath(from, to) {
    const middle = (from.y + to.y) / 2;
    return `M${from.x},${from.y} C${from.x},${middle} ${to.x},${middle} ${to.x},${to.y}`;
  }

  function render() {
    $("#net-updated").textContent = map.switch.read ? "Read from the switch just now" :
      (map.simulated ? "Simulated field" : "");
    const apply = $("#net-apply");
    apply.classList.toggle("hidden", !map.pending && !map.apply.running && !map.apply.manual);
    apply.textContent = map.apply.running ? "Applying…" : map.apply.manual ? "Set it by hand" : "Apply to switch";
    apply.disabled = map.apply.running;
    apply.onclick = applyToSwitch;
    const notes = [];
    for (const problem of map.problems || []) notes.push(el("div", {}, problem));
    if (map.apply.error) notes.push(el("div", {}, "The switch did not take the rules: " + map.apply.error));
    if (map.pending && !map.apply.running) {
      notes.push(el("div", {}, "Some port rules are saved but not on the switch yet. Galaxia and this app already use them; press Apply to switch for the network part."));
    }
    showNotice(notes.length ? notes : "", !!map.apply.error);
    renderLegend();
    renderSvg();
    if (!dirty && !$("#net-panel").contains(document.activeElement)) renderPanel();
  }

  function renderLegend() {
    const legend = $("#net-legend");
    const counts = {};
    for (const flow of map.flows) if (flow.active) counts[flow.kind] = (counts[flow.kind] || 0) + 1;
    legend.replaceChildren(
      ...Object.entries(flowKinds).map(([kind, info]) => el("button", {
        class: "net-chip" + (hiddenKinds.has(kind) ? " off" : ""), style: `--chip:${info.color}`,
        title: "Show or hide this traffic",
        onclick: () => { hiddenKinds.has(kind) ? hiddenKinds.delete(kind) : hiddenKinds.add(kind); render(); },
      }, el("span", { class: "dot" }), info.name, counts[kind] ? el("b", {}, counts[kind]) : null)),
      el("span", { class: "net-vlans" },
        ...[["Field network", cableColors.field], ["Red stations", cableColors.red], ["Blue stations", cableColors.blue],
          ["Trunk to the radio", cableColors.trunk], ["Isolated or off", cableColors.off]]
          .map(([name, color]) => el("span", { class: "vlan-key" }, el("i", { style: `background:${color}` }), name))),
    );
  }

  function renderSvg() {
    const svg = $("#net-svg");
    const positions = layout();
    const socket = (number) => ({ x: portX(number), y: portY(number) });
    const anchor = (id) => {
      const node = nodeById(id);
      if (id === "switch" || !node) return null;
      return positions[id];
    };

    // Cables and radio links.
    const cables = svgEl("g", { class: "cables" });
    for (const node of map.nodes) {
      const at = positions[node.id];
      if (!at || node.kind === "switch") continue;
      if (node.parent && node.parent !== "switch") {
        const parent = positions[node.parent];
        if (!parent) continue;
        cables.append(svgEl("line", { x1: at.x, y1: at.y, x2: parent.x, y2: parent.y,
          class: "wireless" + (reaching(node) ? " trying" : node.online ? "" : " offline") }));
        continue;
      }
      if (!node.port) continue;
      const port = portByNumber(node.port);
      const color = vlanColor(port);
      const thick = port && port.trunk;
      cables.append(svgEl("path", { d: cablePath(at, socket(node.port)), class: "cable" + (node.online ? "" : " offline"),
        stroke: color, "stroke-width": thick ? 7 : 4, "stroke-dasharray": port && !port.enabled ? "6 6" : null }));
    }

    // The switch, its ports and their links.
    const body = svgEl("g", { class: "switch" },
      svgEl("rect", { x: SWITCH.x0, y: SWITCH.top, width: SWITCH.x1 - SWITCH.x0, height: SWITCH.bottom - SWITCH.top,
        rx: 14, class: "switch-body" }),
      svgEl("text", { x: SWITCH.x0 + 20, y: SWITCH.top + 34, class: "switch-name" }, map.switch.model || "Switch"),
      svgEl("text", { x: SWITCH.x0 + 20, y: SWITCH.top + 56, class: "switch-sub" },
        map.switch.read ? "● live" : (map.switch.driver === "manual" ? "set by hand" : "not read")),
      svgEl("text", { x: SWITCH.x0 + 20, y: SWITCH.bottom - 20, class: "switch-sub" },
        map.mode ? "mode: " + map.mode : ""),
    );
    for (const port of map.switch.ports) {
      const at = socket(port.port);
      const color = vlanColor(port);
      const isSelected = selected && selected.type === "port" && selected.id === port.port;
      const title = `Port ${port.port}${port.label ? " · " + port.label : ""}\n` +
        (port.vlan ? `VLAN ${port.vlan} ${port.vlanName || ""}\n` : "") + (port.reach || "");
      body.append(svgEl("g", { class: "port" + (isSelected ? " selected" : "") + (port.rule ? " ruled" : ""),
        onclick: () => select({ type: "port", id: port.port }) },
        svgEl("title", {}, title),
        svgEl("rect", { x: at.x - 19, y: at.y - 16, width: 38, height: 32, rx: 6,
          class: "port-box", stroke: color }),
        svgEl("text", { x: at.x, y: at.y + 5, class: "port-num" }, port.port),
        svgEl("circle", { cx: at.x + 13, cy: port.port % 2 ? at.y - 10 : at.y + 10, r: 4, class: port.known && port.up ? "led on" : "led" }),
        port.rule ? svgEl("circle", { cx: at.x - 13, cy: port.port % 2 ? at.y - 10 : at.y + 10, r: 3.5, fill: "var(--amber)" }) : null,
        !port.enabled ? svgEl("path", { d: `M${at.x - 11},${at.y - 10} L${at.x + 11},${at.y + 10}`, stroke: "var(--red)",
          "stroke-width": 2 }) : null,
      ));
    }

    // Data travelling.
    const flows = svgEl("g", { class: "flows" });
    for (const flow of map.flows) {
      if (!flow.active || hiddenKinds.has(flow.kind)) continue;
      const d = flowPath(flow.path, anchor, socket);
      if (!d) continue;
      const color = flowKinds[flow.kind] ? flowKinds[flow.kind].color : "#fff";
      const involved = selected && selected.type === "node" && (flow.from === selected.id || flow.to === selected.id);
      const dimmed = selected && selected.type === "node" && !involved;
      flows.append(svgEl("g", { class: "flow" + (dimmed ? " dim" : "") + (involved ? " lit" : "") },
        svgEl("title", {}, flow.label),
        svgEl("path", { d, class: "flow-line", stroke: color }),
        svgEl("path", { d, class: "flow-dots", stroke: color }),
        svgEl("path", { d, class: "flow-dots back", stroke: color }),
      ));
    }

    // Things.
    const things = svgEl("g", { class: "nodes" });
    const unplaced = map.nodes.filter((node) => positions[node.id] && !node.port && node.kind !== "robot" &&
      node.kind !== "fms" && node.kind !== "radio");
    if (unplaced.length) {
      things.append(svgEl("text", { x: 40, y: 22, class: "zone-label" }, "On the field network, port not known"));
    }
    for (const node of map.nodes) {
      const at = positions[node.id];
      if (!at || node.kind === "switch") continue;
      const isSelected = selected && selected.type === "node" && selected.id === node.id;
      const ring = node.kind === "robot" ? (node.station && node.station.startsWith("red") ? cableColors.red : cableColors.blue) :
        node.kind === "fms" ? "var(--brand)" : node.port ? vlanColor(portByNumber(node.port)) : cableColors.field;
      const access = node.effective || {};
      const badge = access.galaxia === "blocked" || access.fieldApp === "blocked" ? "blocked" : badgeIcons[access.galaxia];
      const label = (node.name || kindNames[node.kind] || "").slice(0, 22);
      const big = node.kind === "fms" || node.kind === "radio";
      const trying = reaching(node);
      things.append(svgEl("g", {
        class: "node" + (trying ? " " + node.link.state : node.online ? "" : " offline") + (isSelected ? " selected" : ""),
        transform: `translate(${at.x},${at.y})`, onclick: () => select({ type: "node", id: node.id }),
      },
        svgEl("title", {}, [node.name, node.detail, node.ip, node.mac,
          node.cameras && "Cameras: " + node.cameras.join(", "), node.collectsCameras && "Collects the cameras' pictures"].filter(Boolean).join("\n")),
        trying ? svgEl("circle", { r: big ? 44 : 37, class: "link-ring" }) : null,
        svgEl("circle", { r: big ? 36 : 29, class: "node-disc", stroke: ring }),
        nodeIcon(node.kind, big ? { x: -16, y: -16, width: 32, height: 32 } : { x: -13, y: -13, width: 26, height: 26 }),
        svgEl("circle", { cx: big ? 26 : 21, cy: big ? -26 : -21, r: 6, class: node.online ? "led on" : "led" }),
        badge ? svgEl("g", { class: "node-badge", transform: big ? "translate(-26,-26)" : "translate(-21,-21)" },
          svgEl("circle", { r: 11 }), icon(badge, { x: -7, y: -7, width: 14, height: 14 })) : null,
        svgEl("text", { y: big ? 58 : 50, class: "node-name" }, label),
        svgEl("text", { y: big ? 76 : 67, class: "node-sub" + (trying ? " " + node.link.state : "") },
          trying ? reachingText(node.link) :
            node.kind === "robot" ? node.detail : node.ip || (node.port ? "port " + node.port : "")),
      ));
    }

    svg.replaceChildren(cables, body, flows, things);
  }

  // flowPath follows a flow's path along the cables: from a thing down its cable to its port, along the switch to
  // the next port, and up that cable; over the air between a thing and its access point.
  function flowPath(path, anchor, socket) {
    if (!path || path.length < 2) return "";
    let d = "";
    let previous = null; // {x, y, kind: "node"|"socket"}
    const go = (point, viaCable) => {
      if (!previous) d += `M${point.x},${point.y}`;
      else if (viaCable) d += " " + cablePath(previous, point).replace(/^M[^C]+/, "");
      else d += ` L${point.x},${point.y}`;
      previous = point;
    };
    const start = anchor(path[0]);
    if (!start) return "";
    go(start);
    for (let i = 1; i < path.length; i++) {
      const from = path[i - 1], to = path[i];
      if (to === "switch") {
        const node = nodeById(from);
        if (!node || !node.port) return "";
        go(socket(node.port), true);
      } else if (from === "switch") {
        const node = nodeById(to);
        if (!node || !node.port) return "";
        go(socket(node.port), false);
        go(anchor(to), true);
      } else {
        const point = anchor(to);
        if (!point) return "";
        go(point, false);
      }
    }
    return d;
  }

  // -------------------------------------------------------------- the panel
  function select(what) {
    selected = what;
    dirty = false;
    renderSvg();
    renderPanel();
    // The device's panel says whether it can reach the robot, which only the robot knows.
    const node = what && what.type === "node" ? nodeById(what.id) : null;
    if (node && node.mac && !fieldKinds.includes(node.kind) && map.mode === "normal" && Date.now() - robotAsked > 30000) askRobot();
  }

  function choiceSelect(choices, value, onchange, inheritLabel) {
    const select = el("select", { onchange: (event) => { dirty = true; onchange(event.target.value); } },
      ...choices.map(([id, name]) => el("option", { value: id, selected: id === value },
        id === "" && inheritLabel ? inheritLabel : name)));
    return select;
  }

  function hint(choices, value) {
    const found = choices.find(([id]) => id === value);
    return found && found[2] ? found[2] : "";
  }

  function row(label, input, help) {
    return el("label", { class: "net-field" }, el("span", { class: "net-label" }, label), input,
      help ? el("span", { class: "net-help" }, help) : null);
  }

  function renderPanel() {
    const panel = $("#net-panel");
    if (!map) return;
    let parts;
    if (selected && selected.type === "share") {
      parts = sharePanel();
    } else if (selected && selected.type === "robot") {
      parts = robotPanel();
    } else if (selected && selected.type === "port") {
      const port = portByNumber(selected.id);
      parts = port ? portPanel(port) : overview();
    } else if (selected) {
      const node = nodeById(selected.id);
      parts = node ? nodePanel(node) : overview();
    } else {
      parts = overview();
    }
    panel.replaceChildren(...parts.filter(Boolean));
  }

  function overview() {
    const count = (kind) => map.nodes.filter((node) => node.kind === kind).length;
    const ruled = map.switch.ports.filter((port) => port.rule).length +
      map.nodes.filter((node) => node.rule).length;
    return [
      el("div", { class: "net-panel-title" }, "The field network"),
      el("div", { class: "net-stats" },
        stat(count("ds"), "driver stations"), stat(count("robot"), "robots"),
        stat(count("device") + count("phone"), "field devices"), stat(count("computer"), "other computers"),
        stat(map.switch.ports.filter((port) => port.up).length, "ports linked"), stat(ruled, "rules")),
      el("p", { class: "muted" }, "Click a port on the switch, or anything on the map, to choose:"),
      el("ul", { class: "net-howto" },
        el("li", {}, el("b", {}, "What it can reach"), ": the field network, one station's robot, a team's robot wherever it plays, nothing, or the port off. The switch does this."),
        el("li", {}, el("b", {}, "What it may do in Galaxia"), ": kept out, or signed in as audience, referee, scorer or admin without typing a password."),
        el("li", {}, el("b", {}, "What it may do in this app"), ": watch, kept out, or control the field."),
        el("li", {}, el("b", {}, "The shared folder"), ": no access, read, or read and write. Set the folder up with Shared folder at the top."),
        el("li", {}, el("b", {}, "The robot"), ": which devices can reach it in normal mode. Open Who can reach the robot at the top.")),
      el("p", { class: "muted small" }, "Rules for a device (a phone on the field Wi-Fi, say) win over its port's. Galaxia and this app follow a rule as soon as it is saved; the network part reaches the switch when you press Apply to switch."),
    ];
  }

  function stat(value, label) {
    return el("div", { class: "net-stat" }, el("b", {}, value), el("span", {}, label));
  }

  function nodeLine(node) {
    return el("button", { class: "net-node-line", onclick: () => select({ type: "node", id: node.id }) },
      nodeIcon(node.kind), el("span", {}, node.name),
      el("span", { class: "muted" }, node.ip || node.mac || ""),
      el("i", { class: "led-dot" + (node.online ? " on" : "") }));
  }

  function portPanel(port) {
    const rule = Object.assign({ network: "", station: "red1", team: 0, galaxia: "", fieldApp: "", name: "" },
      port.rule || {});
    if (!rule.station) rule.station = "red1";
    const roleLocked = !!port.role;
    const children = map.nodes.filter((node) => node.port === port.port && node.kind !== "fms" && node.kind !== "radio");
    const networkHint = el("span", { class: "net-help" }, hint(networkChoices, rule.network));
    const stationRow = row("Station", choiceSelect(map.stations.map((id) => [id, stationName(id)]), rule.station,
      (value) => { rule.station = value; }));
    const teamInput = el("input", { type: "number", min: 1, max: 99999, value: rule.team || "", placeholder: "5987",
      oninput: (event) => { dirty = true; rule.team = parseInt(event.target.value, 10) || 0; } });
    const teamRow = row("Team number", teamInput);
    const showExtra = () => {
      stationRow.classList.toggle("hidden", rule.network !== "station");
      teamRow.classList.toggle("hidden", rule.network !== "team");
      networkHint.textContent = hint(networkChoices, rule.network);
    };
    // A 1700 cannot switch a port off, and a port cannot follow a team on a switch set by hand.
    const choices = map.switch.driver === "hp1700"
      ? networkChoices.filter(([id]) => id !== "off" && id !== "team") : networkChoices;
    const networkSelect = choiceSelect(choices, rule.network, (value) => { rule.network = value; showExtra(); });
    networkSelect.disabled = roleLocked;
    const galaxiaHint = el("span", { class: "net-help" }, hint(galaxiaChoices, rule.galaxia));
    const appHint = el("span", { class: "net-help" }, hint(fieldAppChoices, rule.fieldApp));
    const internetHint = el("span", { class: "net-help" }, hint(internetChoices, rule.internet || ""));
    const shareHint = el("span", { class: "net-help" }, hint(shareChoices, rule.share || ""));
    const nameInput = el("input", { value: rule.name, placeholder: port.label || "Scoring table",
      oninput: (event) => { dirty = true; rule.name = event.target.value; } });
    const form = el("div", { class: "net-form" },
      el("div", { class: "net-section" }, "Reaches"),
      el("label", { class: "net-field" }, el("span", { class: "net-label" }, "Network"), networkSelect,
        roleLocked ? el("span", { class: "net-help" }, `This is the ${port.label} port: the field modes decide its network.`) : networkHint),
      stationRow, teamRow,
      el("div", { class: "net-section" }, "May do"),
      el("label", { class: "net-field" }, el("span", { class: "net-label" }, "In Galaxia"),
        choiceSelect(galaxiaChoices, rule.galaxia, (value) => { rule.galaxia = value; galaxiaHint.textContent = hint(galaxiaChoices, value); }),
        galaxiaHint),
      el("label", { class: "net-field" }, el("span", { class: "net-label" }, "In this app"),
        choiceSelect(fieldAppChoices, rule.fieldApp, (value) => { rule.fieldApp = value; appHint.textContent = hint(fieldAppChoices, value); }),
        appHint),
      el("label", { class: "net-field" }, el("span", { class: "net-label" }, "Internet (Wi-Fi)"),
        choiceSelect(internetChoices, rule.internet || "", (value) => { rule.internet = value; internetHint.textContent = hint(internetChoices, value); }),
        internetHint),
      el("label", { class: "net-field" }, el("span", { class: "net-label" }, "Shared folder"),
        choiceSelect(shareChoices, rule.share || "", (value) => { rule.share = value; shareHint.textContent = hint(shareChoices, value); }),
        shareHint),
      row("Name", nameInput, "Shown on the map, and in Galaxia as who is logged in."),
    );
    showExtra();
    const presetBar = el("div", { class: "net-presets" }, ...presets
      .filter((preset) => !roleLocked || preset.rule.network === "field")
      .map((preset) => el("button", { class: "chip", onclick: () => {
        Object.assign(rule, preset.rule);
        if (roleLocked) rule.network = "";
        if (!rule.name) rule.name = preset.name;
        port.rule = Object.assign({}, rule);
        renderPanel();
        dirty = true;
      } }, preset.name)));
    return [
      el("div", { class: "net-panel-title" }, `Port ${port.port}`, port.label ? el("span", { class: "muted" }, " · " + port.label) : null),
      el("div", { class: "net-tags" },
        tag(port.known ? (port.up ? "Linked " + (port.speed || "") : "No link") : "Link not known", port.up ? "ok" : ""),
        port.vlan ? tag(`VLAN ${port.vlan} ${port.vlanName || ""}`, "", vlanColor(port)) : null,
        !port.enabled ? tag("Switched off", "bad") : null),
      port.reach ? el("p", { class: "net-reach" }, "Reaches: " + port.reach) : null,
      children.length ? el("div", { class: "net-children" }, ...children.map(nodeLine)) :
        el("p", { class: "muted small" }, port.venue ?
          "The venue's side of the internet. Its computers are not on the field, so the map leaves them out." :
          "Nothing seen on this port."),
      el("div", { class: "net-section" }, "Quick choices"),
      presetBar,
      form,
      el("div", { class: "net-buttons" },
        port.rule ? el("button", { class: "btn ghost", onclick: () => savePort(port.port, {}) }, "Remove the rule") : null,
        el("button", { class: "btn primary", onclick: () => {
          const toSend = { name: rule.name, galaxia: rule.galaxia, fieldApp: rule.fieldApp, network: rule.network,
            internet: rule.internet || "", share: rule.share || "" };
          if (rule.network === "station") toSend.station = rule.station;
          if (rule.network === "team") toSend.team = rule.team;
          savePort(port.port, toSend);
        } }, "Save")),
    ];
  }

  function nodePanel(node) {
    const port = node.port ? portByNumber(node.port) : null;
    const flows = map.flows.filter((flow) => flow.from === node.id || flow.to === node.id);
    const info = [
      ["Kind", kindNames[node.kind] || node.kind],
      ["Cameras", (node.cameras || []).join(", ")],
      ["Collects", node.collectsCameras ? "All cameras' pictures, and records the matches" : ""],
      ["Address", node.ip], ["MAC address", node.mac], ["Made by", node.vendor],
      ["Port", node.port ? `${node.port}${port && port.label ? " · " + port.label : ""}${node.wireless ? " (over Wi-Fi)" : ""}` : node.kind === "robot" ? "Over the air, through the field radio" : "Not known"],
      ["Team", node.team || ""], ["Station", node.station ? stationName(node.station) : ""],
      ["In Galaxia", node.page ? `${node.page}${node.who ? " as " + node.who : ""}` : ""],
    ].filter(([, value]) => value);
    const parts = [
      el("div", { class: "net-panel-title" }, nodeIcon(node.kind), node.name),
      el("div", { class: "net-tags" }, reaching(node) ? null : tag(node.online ? "Online" : "Not seen lately", node.online ? "ok" : ""),
        node.detail && node.detail !== node.ip ? tag(node.detail) : null),
      node.link && node.link.state !== "off" ? el("div", { class: "net-link " + linkLevel(node.link) },
        el("div", { class: "link-top" }, el("span", { class: "link-name" }, "Connection"),
          el("span", { class: "link-target muted" }, node.link.by), linkPill(node.link)),
        linkStages(node.link), el("div", { class: "link-line" }, linkLine(node.link))) : null,
      el("dl", { class: "net-info" }, ...info.flatMap(([key, value]) => [el("dt", {}, key), el("dd", {}, value)])),
    ];
    if (flows.length) {
      parts.push(el("div", { class: "net-section" }, "Data it sends and gets"),
        el("div", { class: "net-flows" }, ...flows.map((flow) => el("div", { class: "net-flow" + (flow.active ? "" : " idle") },
          el("i", { style: `background:${(flowKinds[flow.kind] || {}).color}` }), flow.label,
          el("span", { class: "muted" }, flow.active ? "" : " (idle)")))));
    }
    if (fieldKinds.includes(node.kind)) {
      if (node.kind === "robot") parts.push(el("p", { class: "muted small" }, "To let a computer see this robot, give its port the network of this robot's station, or of team " + node.team + "."),
        el("button", { class: "btn ghost wide", onclick: openRobot }, "Who can reach your robot"));
      return parts;
    }
    if (port) parts.push(el("button", { class: "btn ghost wide", onclick: () => select({ type: "port", id: port.port }) },
      `Port ${port.port}: what it can reach`));
    if (!node.mac) {
      parts.push(el("p", { class: "muted small" }, "Its MAC address is not known, so it can only get rules through its port."));
      return parts;
    }
    const portRule = (port && port.rule) || {};
    const rule = Object.assign({ name: "", galaxia: "", fieldApp: "", internet: "", share: "" }, node.rule || {});
    const shareHint = el("span", { class: "net-help" }, hint(deviceShareChoices, rule.share || portRule.share || ""));
    const internetHint = el("span", { class: "net-help" }, hint(internetChoices, rule.internet || portRule.internet || ""));
    const galaxiaHint = el("span", { class: "net-help" }, hint(galaxiaChoices, rule.galaxia || portRule.galaxia || ""));
    const appHint = el("span", { class: "net-help" }, hint(fieldAppChoices, rule.fieldApp || portRule.fieldApp || ""));
    const inherit = (choices, value) => "Same as its port (" + (choices.find(([id]) => id === (value || "")) || [, ""])[1] + ")";
    parts.push(
      el("div", { class: "net-section" }, "This device may do"),
      el("label", { class: "net-field" }, el("span", { class: "net-label" }, "In Galaxia"),
        choiceSelect(galaxiaChoices, rule.galaxia, (value) => { rule.galaxia = value; galaxiaHint.textContent = hint(galaxiaChoices, value || portRule.galaxia || ""); },
          inherit(galaxiaChoices, portRule.galaxia)), galaxiaHint),
      el("label", { class: "net-field" }, el("span", { class: "net-label" }, "In this app"),
        choiceSelect(fieldAppChoices, rule.fieldApp, (value) => { rule.fieldApp = value; appHint.textContent = hint(fieldAppChoices, value || portRule.fieldApp || ""); },
          inherit(fieldAppChoices, portRule.fieldApp)), appHint),
      el("label", { class: "net-field" }, el("span", { class: "net-label" }, "Internet"),
        choiceSelect(internetChoices, rule.internet, (value) => { rule.internet = value; internetHint.textContent = hint(internetChoices, value || portRule.internet || ""); },
          inherit(internetChoices, portRule.internet)), internetHint),
      el("label", { class: "net-field" }, el("span", { class: "net-label" }, "Shared folder"),
        choiceSelect(deviceShareChoices, rule.share, (value) => { rule.share = value; shareHint.textContent = hint(deviceShareChoices, value || portRule.share || "") || hint(shareChoices, ""); },
          inherit(shareChoices, portRule.share)), shareHint),
      shareSignIn(node),
      ["computer", "ds", "camera"].includes(node.kind) ? window.computersSection(node, rule,
        map.nodes.filter((other) => ["computer", "ds", "camera", "phone"].includes(other.kind)), () => { dirty = true; }) : null,
      row("Name", el("input", { value: rule.name, placeholder: node.name,
        oninput: (event) => { dirty = true; rule.name = event.target.value; } })),
      node.noAddress ? el("p", { class: "warn small" }, "Its address is not known yet, so Galaxia cannot tell it apart. The rule takes hold once it talks on the network.") : null,
      el("div", { class: "net-buttons" },
        node.rule ? el("button", { class: "btn ghost", onclick: () => saveDevice(node.mac, {}) }, "Remove the rule") : null,
        el("button", { class: "btn primary", onclick: () => saveDevice(node.mac, rule) }, "Save")),
      el("div", { id: "net-device-robot" }, ...robotSection(node)),
    );
    return parts;
  }

  // -------------------------------------------------------------- the shared folder
  let shareInfo = null; // the settings with the passwords, read when the panel opens

  async function openShare() {
    try {
      shareInfo = await api("/api/share");
    } catch (error) {
      toast(error.message, true);
      return;
    }
    select({ type: "share" });
  }

  // shareSignIn tells a device's panel how that device opens the shared folder, if it may.
  function shareSignIn(node) {
    const share = map.share || {};
    const level = (node.effective || {}).share;
    if (!share.on || (level !== "read" && level !== "write")) return null;
    const user = level === "write" ? "galaxia-write" : "galaxia-read";
    return el("p", { class: "muted small" }, `Opens ${share.path || "the shared folder"} signed in as ${user}` +
      (level === "write" ? " (read and write)." : " (read only).") + " The passwords are under Shared folder.");
  }

  function sharePanel() {
    const share = map.share || {};
    const info = shareInfo || { settings: {}, readUser: "galaxia-read", writeUser: "galaxia-write" };
    const form = { folder: info.settings.folder || "", name: info.settings.name || "" };
    const folderInput = el("input", { value: form.folder, placeholder: info.defaultFolder || "C:\\Galaxia shared",
      oninput: (event) => { dirty = true; form.folder = event.target.value; } });
    const nameInput = el("input", { value: form.name, placeholder: info.defaultName || "Galaxia",
      oninput: (event) => { dirty = true; form.name = event.target.value; } });
    const send = async (on, newPasswords = false) => {
      try {
        toast(on ? "Sharing the folder…" : "Stopping the share…");
        shareInfo = await api("/api/share", { method: "POST", body: { on, folder: form.folder, name: form.name, newPasswords } });
        dirty = false;
        toast(on ? "The folder is shared." : "The folder is no longer shared. Its files stay on this computer.");
        load();
      } catch (error) {
        toast(error.message, true);
      }
    };
    const memberList = (members) => members.length
      ? el("ul", { class: "net-howto" }, ...members.map((member) => el("li", {}, member.name.replace(" " + member.ip, ""), el("span", { class: "muted" }, " · " + member.ip))))
      : el("p", { class: "muted small" }, "Nobody yet.");
    const account = (label, user, password) => el("div", { class: "net-field" },
      el("span", { class: "net-label" }, label),
      el("code", {}, user), el("span", {}, " password "), el("code", {}, password || "made when it is first shared"));
    const parts = [
      el("div", { class: "net-panel-title" }, icon("folder"), "Shared folder"),
      el("div", { class: "net-tags" }, tag(share.on ? "Shared" : "Not shared", share.on ? "ok" : "")),
      el("p", { class: "muted" }, "A folder on this computer that other computers on the field network open as a network folder. " +
        "Choose who may open it on each port or device: no access, read, or read and write."),
    ];
    if (share.error) parts.push(el("p", { class: "warn small" }, share.error));
    if (share.on) {
      parts.push(
        el("div", { class: "net-section" }, "How to open it"),
        el("p", {}, "In File Explorer's address bar, or Map network drive: ", el("code", {}, share.path || "\\\\this computer\\" + share.name)),
        account("Read only", info.readUser, info.settings.readPassword),
        account("Read and write", info.writeUser, info.settings.writePassword),
        el("p", { class: "muted small" }, "Give each device the account for its level. The firewall lets in only the addresses below; " +
          "a device let in to read could write only if it were given the write account's password."),
        el("div", { class: "net-section" }, "Read and write"), memberList(share.writers || []),
        el("div", { class: "net-section" }, "Read only"), memberList(share.readers || []));
      if ((share.waiting || []).length) {
        parts.push(el("p", { class: "warn small" }, "Allowed, but their address is not known yet: " + share.waiting.join(", ") +
          ". They get in once they talk on the network."));
      }
    }
    parts.push(
      el("div", { class: "net-section" }, "Settings"),
      row("Folder", folderInput, "Made if it is not there. Its files stay when sharing stops."),
      row("Name", nameInput, "The name other computers open it by."),
      el("div", { class: "net-buttons" },
        share.on ? el("button", { class: "btn ghost", onclick: () => send(false) }, "Stop sharing") : null,
        share.on ? el("button", { class: "btn ghost", onclick: () => {
          if (confirmNewPasswords()) send(true, true);
        } }, "New passwords") : null,
        el("button", { class: "btn primary", onclick: () => send(true) }, share.on ? "Save" : "Share the folder")),
      el("p", { class: "muted small" }, "Sharing makes two Windows accounts on this computer, galaxia-read and galaxia-write, hidden from the sign-in screen, " +
        "and turns off Windows' own file-sharing firewall rules so that only the devices you allow get in."),
    );
    return parts;
  }

  // The panel never opens a browser dialog: a second press within a few seconds says yes.
  let newPasswordsAsked = 0;
  function confirmNewPasswords() {
    if (Date.now() - newPasswordsAsked < 5000) return true;
    newPasswordsAsked = Date.now();
    toast("Every device will have to sign in again with the new passwords. Press New passwords again to go ahead.");
    return false;
  }

  $("#net-share").addEventListener("click", openShare);

  // -------------------------------------------------------------- who can reach the robot
  let robotInfo = null; // what the robot last said; null while it is being asked
  let robotWorking = ""; // what it is being asked to do
  let robotAsked = 0; // when it last answered, or did not

  // drawRobot shows what is known of the robot now. In a device's panel only the robot's part is drawn again, so that
  // choices made there but not saved yet stay.
  function drawRobot() {
    if (!selected) return;
    if (selected.type === "robot") {
      renderPanel();
    } else if (selected.type === "node") {
      const node = nodeById(selected.id), section = $("#net-device-robot");
      if (node && section) section.replaceChildren(...robotSection(node));
    }
  }

  // robotSection is whether one device can reach the robot, in that device's panel. It does not wait for Save.
  function robotSection(node) {
    const heading = el("div", { class: "net-section" }, "The robot");
    const list = el("button", { class: "btn ghost", onclick: openRobot }, "The whole list");
    const say = (text, ...buttons) => [heading, el("p", { class: "net-reach" }, text), el("div", { class: "net-buttons" }, ...buttons, list)];
    if (map.mode !== "normal") return say("Which devices reach the robot is chosen in normal mode.");
    if (robotWorking) return say(robotWorking);
    if (!robotInfo) return say("Not asked yet.");
    if (robotInfo.state === "prepare") return say("Every device on the field can reach the robot. Set the robot up in the list first.");
    if (robotInfo.state !== "ready") return say(robotInfo.problem || "The robot did not answer.");
    const listed = robotInfo.devices.find((device) => device.mac === node.mac);
    if (listed) {
      return say(robotInfo.on ? `Allowed: it can drive the robot and deploy code to it. On the list as ${listed.name}.`
        : `On the list as ${listed.name}. The list is off, so every other device can reach the robot too.`,
      listed.this ? null : removeRobotDevice(listed));
    }
    if (!robotInfo.nearby.some((device) => device.mac === node.mac)) {
      return say("Part of the field or of the robot itself, so it does not need to be on the list.");
    }
    return say(robotInfo.on ? "Kept out: it cannot reach the robot." : "Not on the list. The list is off, so it can reach the robot now, like every device.",
      el("button", { class: "btn", onclick: () => allowRobotDevice(node.name, node.mac) }, "Allow"));
  }

  function allowRobotDevice(name, mac) {
    return askRobot({ action: "add", name, mac }, "Adding it…", "Added.");
  }

  function removeRobotDevice(device) {
    return el("button", { class: "btn ghost", disabled: !!robotWorking, onclick: () => {
      if (!robotInfo.on || pressedTwice("remove " + device.name, `${device.name} is cut off at once, also while it drives. Press Remove again to go ahead.`)) {
        askRobot({ action: "remove", name: device.name }, "Removing it…", "Removed.");
      }
    } }, "Remove");
  }

  function openRobot() {
    robotInfo = null;
    select({ type: "robot" });
    askRobot();
  }

  // askRobot reads who can reach the robot, after a change when there is one.
  async function askRobot(change = null, working = "Asking the robot…", done = "") {
    if (robotWorking) return;
    robotWorking = working;
    drawRobot();
    try {
      robotInfo = await api("/api/robot-access", change ? { method: "POST", body: change } : undefined);
      if (selected && selected.type === "robot") dirty = false;
      if (done && !robotInfo.problem) toast(done);
    } catch (error) {
      toast(error.message, true);
      robotInfo = robotInfo || { state: "unreachable", problem: error.message };
    }
    robotWorking = "";
    robotAsked = Date.now();
    drawRobot();
  }

  function robotPanel() {
    const info = robotInfo || { state: "" };
    const busy = !!robotWorking;
    const again = el("button", { class: "btn ghost", disabled: busy, onclick: () => askRobot() }, "Look again");
    const parts = [
      el("div", { class: "net-panel-title" }, nodeIcon("robot"), "Who can reach the robot"),
      el("div", { class: "net-tags" },
        info.team ? tag("Team " + info.team) : null,
        info.state === "ready" ? tag(info.on ? "Only the devices below" : "Every device on the field", info.on ? "ok" : "bad") : null),
    ];
    if (robotWorking) parts.push(el("p", { class: "muted" }, robotWorking));
    if (info.problem) parts.push(el("p", { class: "warn small" }, info.problem));
    if (info.state === "ready") return parts.concat(robotDevices(info, busy, again));
    if (info.state === "prepare") {
      parts.push(el("p", {}, "The robot answers. It needs a small program that keeps the list, or a newer one. Nothing is blocked until you switch the list on."),
        el("div", { class: "net-buttons" }, el("button", { class: "btn primary", disabled: busy,
          onclick: () => askRobot({ action: "prepare" }, "Setting the robot up…", "The robot is ready.") }, "Set the robot up")));
    } else if (info.state === "login") {
      const password = el("input", { type: "password", autocomplete: "off", oninput: () => { dirty = true; } });
      parts.push(row("The robot's password", password, "For the user systemcore. It is systemcore too, unless somebody changed it."),
        el("div", { class: "net-buttons" }, el("button", { class: "btn primary", disabled: busy,
          onclick: () => askRobot({ action: "login", password: password.value }) }, "Sign in")));
    } else if (info.state === "hostkey") {
      parts.push(el("p", {}, "If you wrote the robot's SD card again, or this is your other robot, go on. If not, find out what has the robot's address first."),
        el("div", { class: "net-buttons" }, again, el("button", { class: "btn primary", disabled: busy,
          onclick: () => askRobot({ action: "trust" }) }, "It is my robot")));
    } else if (info.state) {
      parts.push(el("div", { class: "net-buttons" }, again));
    }
    return parts;
  }

  function robotDevices(info, busy, again) {
    // Phones and new laptops can make up an address for each Wi-Fi; the second digit gives those away.
    const madeUp = (mac) => /^.[26ae]/.test(mac);
    const line = (device, name, button) => el("div", { class: "net-robot-line" },
      nodeIcon(device.kind || "computer"),
      el("div", {}, el("div", {}, name), el("div", { class: "muted small" }, [device.ip, device.mac].filter(Boolean).join(" · ")),
        madeUp(device.mac) ? el("div", { class: "warn small" }, "A private Wi-Fi address, which may change: turn that off on the device for this Wi-Fi.") : null),
      button);
    const others = info.devices.filter((device) => !device.this);
    const parts = [
      el("p", { class: "muted" }, info.on
        ? "Only these devices can drive the robot, deploy code to it or open its pages. A change works at once."
        : "The list is off, so every device on the field can drive the robot, deploy code to it and open its pages. Choose the devices first, then switch the list on."),
      el("div", { class: "net-section" }, "On the list"),
      ...info.devices.map((device) => line(device, device.name + (device.this ? " (this computer)" : ""),
        device.this ? null : removeRobotDevice(device))),
      info.devices.length ? null : el("p", { class: "muted small" }, "Nobody yet. This computer is added by itself when you switch the list on."),
      el("div", { class: "net-section" }, "Nearby, not on the list"),
      ...info.nearby.map((device) => {
        const name = el("input", { value: device.name, placeholder: "Name, such as Davids-laptop", "aria-label": "Name for " + device.mac,
          oninput: () => { dirty = true; } });
        return line(device, name, el("button", { class: "btn", disabled: busy, onclick: () => allowRobotDevice(name.value, device.mac) }, "Allow"));
      }),
      info.nearby.length ? null : el("p", { class: "muted small" }, "No other devices seen."),
    ];
    const name = el("input", { placeholder: "Name", "aria-label": "Name", oninput: () => { dirty = true; } });
    const mac = el("input", { placeholder: "MAC address, a4:5e:60:12:34:56", "aria-label": "MAC address", oninput: () => { dirty = true; } });
    parts.push(el("details", {}, el("summary", {}, "Add a device that is not here now"),
      el("div", { class: "net-field" }, name, mac),
      el("div", { class: "net-buttons" }, el("button", { class: "btn", disabled: busy, onclick: () => allowRobotDevice(name.value, mac.value) }, "Allow"))));
    if (info.blocked && !info.on) parts.push(el("p", { class: "warn small" }, info.blocked));
    parts.push(
      el("div", { class: "net-buttons" }, again, info.on
        ? el("button", { class: "btn", disabled: busy, onclick: () => askRobot({ action: "off" }, "Switching the list off…", "Every device can reach the robot again.") }, "Switch the list off")
        : el("button", { class: "btn primary", disabled: busy || !!info.blocked, onclick: () => {
          if (others.length || pressedTwice("on", "Only this computer is on the list, so no driver station could drive the robot. Press it again to go ahead.")) {
            askRobot({ action: "on" }, "Switching the list on and checking the way back in…", "Only the devices on the list can reach the robot.");
          }
        } }, "Switch the list on")),
      el("p", { class: "muted small" }, "Add every computer you drive from, with the network adapter it uses here: its Wi-Fi and its cable are two devices to the robot. " +
        "A USB cable to the robot always works. Driving from home has its own switch."),
    );
    return parts;
  }

  // Like confirmNewPasswords: the second press within a few seconds says yes.
  let pressed = { what: "", at: 0 };
  function pressedTwice(what, question) {
    if (pressed.what === what && Date.now() - pressed.at < 6000) return true;
    pressed = { what, at: Date.now() };
    toast(question);
    return false;
  }

  $("#net-robot").addEventListener("click", openRobot);

  // reaching says whether the field is still trying to reach the thing, or lost it and is trying again.
  function reaching(node) { return node.link && (node.link.state === "trying" || node.link.state === "lost"); }
  function reachingText(link) {
    const stage = (link.stages || []).find((s) => s.state === "trying");
    if (stage) return "waiting: " + stage.name.toLowerCase();
    return link.state === "lost" ? "lost, trying again" : "trying to connect…";
  }

  function tag(text, level = "", color = null) {
    return el("span", { class: "net-tag " + level, style: color ? `--tag:${color}` : null }, text);
  }

  function stationName(id) {
    return id.replace(/^(red|blue)(\d)$/, (_, color, number) => color[0].toUpperCase() + color.slice(1) + " " + number);
  }

  async function savePort(number, rule) {
    try {
      map = withLists(await api("/api/network/port/" + number, { method: "PUT", body: rule }));
      dirty = false;
      toast(map.pending ? "Saved. Press Apply to switch for the network part." : "Saved.");
      render();
      renderPanel();
    } catch (error) {
      toast(error.message, true);
    }
  }

  async function saveDevice(mac, rule) {
    try {
      map = withLists(await api("/api/network/device/" + encodeURIComponent(mac), { method: "PUT", body: rule }));
      dirty = false;
      toast("Saved.");
      render();
      renderPanel();
    } catch (error) {
      toast(error.message, true);
    }
  }

  function applyToSwitch() {
    if (map.apply.manual) {
      const steps = map.apply.log && map.apply.log.length ? map.apply.log : map.commands;
      modal("Set the switch by hand", el("div", {},
        map.switch.driver === "hp1700"
          ? el("p", {}, "The ProCurve 1700 only has a web page. Make these changes on it; the app reads the switch and marks them done by itself once it matches.")
          : el("p", {}, "The switch is set up by hand. Type these on its command line, or set the same VLANs on its web page:"),
        map.switch.driver === "hp1700"
          ? el("ol", { class: "net-steps" }, ...steps.map((line) => el("li", {}, line)))
          : el("pre", { class: "net-commands" }, steps.join("\n"))),
      [el("button", { class: "btn", onclick: closeModal }, "Later"),
        el("button", { class: "btn primary", onclick: async () => {
          closeModal();
          try {
            map = withLists(await api("/api/network/confirm", { method: "POST" }));
            render();
          } catch (error) {
            toast(error.message, true);
          }
        } }, "I've done it")]);
      return;
    }
    if (map.switch.driver === "hp1700") {
      api("/api/network/apply", { method: "POST" }).then(() => setTimeout(async () => {
        try {
          map = withLists(await api("/api/network"));
        } catch (error) {
          toast(error.message, true);
          return;
        }
        render();
        if (map.apply.manual) applyToSwitch();
        else toast("The switch already has these rules.");
      }, 800)).catch((error) => toast(error.message, true));
      return;
    }
    modal("Apply the rules to the switch", el("div", {},
      el("p", {}, `The app sets the ${(typeof modeById === "function" && modeById(map.mode) || {}).title || "current"} mode's VLANs again, with the ports' rules in them. Ports keep their link; a computer that moves to another network gets a new address from it within a few seconds.`),
      el("details", {}, el("summary", {}, `The ${map.commands.length} commands`),
        el("pre", { class: "net-commands" }, map.commands.join("\n")))),
    [el("button", { class: "btn", onclick: closeModal }, "Cancel"),
      el("button", { class: "btn primary", onclick: async () => {
        closeModal();
        try {
          await api("/api/network/apply", { method: "POST" });
          toast("Sending the rules to the switch…");
          load();
        } catch (error) {
          toast(error.message, true);
        }
      } }, "Apply now")]);
  }

  $("#net-svg").addEventListener("click", (event) => {
    if (event.target.id === "net-svg") select(null);
  });

  if (location.hash === "#network") window.networkTab(true);
})();

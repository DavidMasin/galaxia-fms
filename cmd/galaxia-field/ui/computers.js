// Which other computers may open a computer, in its panel on the Network tab: the choice, whether it holds, and
// letting in the computer's guard (galaxia-guard) the first time. See docs/computers.md.
(() => {
  const choices = [
    ["", "Every computer, as today", "Nothing is kept out."],
    ["none", "No other computer", "Covers everything on it: shared files, remote desktop, every program. The field computer, the robot, the radio and the router still come in."],
    ["chosen", "Only the ones I tick", "Covers everything on it: shared files, remote desktop, every program. The field computer, the robot, the radio and the router come in as well."],
  ];
  const states = { enforced: ["Holds", "ok"], waiting: ["Does not hold yet", ""], not_possible: ["Does not hold", "bad"] };
  let reaches = {};
  const tries = {};

  // The section for a computer. rule is its rule in the panel's form, which the panel saves; others are the computers
  // to tick; changed says that the form is no longer what is saved.
  window.computersSection = (node, rule, others, changed) => {
    const status = el("div", { class: "computers-status" });
    const list = el("div", { class: "computers-list" });
    const cameraList = el("div", { class: "computers-list" });
    const cameraStatus = el("p", { class: "small" });
    const help = el("span", { class: "net-help" });
    rule.computers = rule.computers || "";
    rule.computersFrom = rule.computersFrom || "";
    rule.camerasFrom = rule.camerasFrom || "";
    // A list of ticks for a field of the rule, which holds MAC addresses with commas between.
    function ticks(field, first) {
      const ticked = () => new Set(rule[field].split(",").filter(Boolean));
      const chosen = ticked();
      const known = new Map([...first, ...others.filter((other) => other.mac && other.mac !== node.mac).map((other) =>
        [other.mac, [other.name, other.ip || (other.port ? "port " + other.port : "")].filter(Boolean).join(", ")])]);
      // One that is off is not on the map, and must not be lost from the rule for that.
      chosen.forEach((mac) => { if (!known.has(mac)) known.set(mac, (reaches[mac] || {}).name || mac); });
      return [...known].map(([mac, name]) =>
        el("label", { class: "computers-choice" }, el("input", { type: "checkbox", checked: chosen.has(mac), onchange: (event) => {
          const now = ticked();
          if (event.target.checked) now.add(mac); else now.delete(mac);
          rule[field] = [...now].sort().join(",");
          changed();
        } }), name));
    }

    function drawChoice() {
      help.textContent = choices.find(([id]) => id === rule.computers)[2];
      list.replaceChildren(...(rule.computers === "chosen" ? ticks("computersFrom", []) : []));
      cameraList.replaceChildren(...ticks("camerasFrom", [["field", "This field computer, for the phone app's pictures"]]));
    }

    function drawStatus() {
      const reach = reaches[node.mac];
      cameraStatus.textContent = (reach || {}).camerasWhy || "";
      if (!reach) { status.replaceChildren(); return; }
      const parts = [];
      if (reach.computers || reach.asking) {
        const [text, level] = reach.asking ? ["Asks to be let in", ""] : states[reach.state];
        parts.push(el("span", { class: "net-tag " + level }, text));
      }
      if (reach.computers || reach.asking || reach.guarded) parts.push(el("p", { class: "small" }, reach.why));
      if (reach.setup && (reach.computers || reach.asking)) parts.push(el("p", { class: "small" }, reach.setup));
      if (reach.asking) {
        parts.push(el("div", { class: "net-buttons" },
          el("button", { class: "btn", onclick: () => change("accept", reach.key) }, `Let it in: ${reach.code}`)));
      } else if (reach.guarded) {
        (reach.tried || []).forEach((tried) => parts.push(el("p", { class: "small " + (tried.in === tried.should ? "muted" : "warn") },
          `${tried.name} tried: ${tried.in ? "it got in" : "it was kept out"}${tried.in === tried.should ? "." : ", and should not have been."}`)));
        parts.push(el("div", { class: "net-buttons" },
          el("button", { class: "btn ghost", onclick: () => change("remove", reach.key) }, "Stop guarding it")));
      }
      status.replaceChildren(...parts);
    }

    async function load(options) {
      reaches = await api(options ? "/api/computers/guard" : "/api/computers", options);
      drawStatus();
    }
    async function change(action, key) {
      try {
        await load({ method: "POST", body: { action, key } });
        toast(action === "accept" ? "Let in." : "Taken off the list. The computer opens up within seconds.");
      } catch (error) {
        toast(error.message, true);
      }
    }

    // Whether one can open it now: really tried where that computer has a guard, and worked out where not. The map draws
    // the panel again every few seconds, so what was chosen and answered is kept outside it.
    const trying = tries[node.mac] = tries[node.mac] || { from: "", busy: false, level: "", word: "", text: "" };
    const from = el("select", { "aria-label": "Which computer tries", onchange: (event) => {
      Object.assign(trying, { from: event.target.value, level: "", word: "", text: "" });
      trying.show();
    } }, el("option", { value: "" }, "This field computer"),
    ...others.filter((other) => other.mac && other.mac !== node.mac).map((other) =>
      el("option", { value: other.mac, selected: other.mac === trying.from }, other.name)));
    const answer = el("p", { class: "small", role: "status" });
    const button = el("button", { class: "btn", onclick: async () => {
      Object.assign(trying, { busy: true, level: "muted", word: "", text: "Trying. This takes up to half a minute…" });
      trying.show();
      try {
        const result = await api("/api/computers/test", { method: "POST", body: { from: trying.from, to: node.mac } });
        const word = { yes: "Yes. ", no: "No. ", unknown: "Not known. " }[result.answer];
        Object.assign(trying, { level: result.asChosen ? "" : "warn", word: result.tried ? word : "Not tried. ", text: result.text });
      } catch (error) {
        Object.assign(trying, { level: "warn", word: "", text: error.message });
      }
      trying.busy = false;
      trying.show();
    } }, "Try it now");
    trying.show = () => {
      from.disabled = button.disabled = trying.busy;
      answer.className = "small " + trying.level;
      answer.replaceChildren(el("b", {}, trying.word), trying.text);
    };
    trying.show();

    drawChoice();
    drawStatus();
    load().then(drawChoice).catch(() => {});
    return el("div", {},
      el("div", { class: "net-section" }, "Who can open this computer"),
      el("label", { class: "net-field" }, el("span", { class: "net-label" }, "Other computers"),
        el("select", { onchange: (event) => {
          rule.computers = event.target.value;
          if (rule.computers !== "chosen") rule.computersFrom = "";
          changed();
          drawChoice();
        } }, ...choices.map(([id, name]) => el("option", { value: id, selected: id === rule.computers }, name))), help),
      list, status,
      el("label", { class: "net-field" }, el("span", { class: "net-label" }, "Can this one open it now?"), from),
      el("div", { class: "net-buttons" }, button), answer,
      ...(node.collectsCameras || rule.camerasFrom ? [
        el("div", { class: "net-section" }, "Who may look at the cameras"),
        el("p", { class: "net-help" }, "They see the live pictures at " +
          (node.ip ? `http://${node.ip}:8791/view/all` : "that computer's address") +
          ", and no recordings. They cannot change anything. This computer itself always may. They are known by address: a device that takes over the address of one sees the cameras too."),
        cameraList, cameraStatus] : []));
  };
})();

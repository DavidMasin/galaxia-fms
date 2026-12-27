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

  // The section for a computer. rule is its rule in the panel's form, which the panel saves; others are the computers
  // to tick; changed says that the form is no longer what is saved.
  window.computersSection = (node, rule, others, changed) => {
    const status = el("div", { class: "computers-status" });
    const list = el("div", { class: "computers-list" });
    const help = el("span", { class: "net-help" });
    rule.computers = rule.computers || "";
    rule.computersFrom = rule.computersFrom || "";
    const ticked = () => new Set(rule.computersFrom.split(",").filter(Boolean));

    function drawChoice() {
      help.textContent = choices.find(([id]) => id === rule.computers)[2];
      const chosen = ticked();
      const known = new Map(others.filter((other) => other.mac && other.mac !== node.mac).map((other) =>
        [other.mac, [other.name, other.ip || (other.port ? "port " + other.port : "")].filter(Boolean).join(", ")]));
      // One that is off is not on the map, and must not be lost from the rule for that.
      chosen.forEach((mac) => { if (!known.has(mac)) known.set(mac, (reaches[mac] || {}).name || mac); });
      list.replaceChildren(...(rule.computers !== "chosen" ? [] : [...known].map(([mac, name]) =>
        el("label", { class: "computers-choice" }, el("input", { type: "checkbox", checked: chosen.has(mac), onchange: (event) => {
          const now = ticked();
          if (event.target.checked) now.add(mac); else now.delete(mac);
          rule.computersFrom = [...now].sort().join(",");
          changed();
        } }), name))));
    }

    function drawStatus() {
      const reach = reaches[node.mac];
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

    // Whether one can open it now: really tried where that computer has a guard, and worked out where not.
    const trying = others.filter((other) => other.mac && other.mac !== node.mac);
    const from = el("select", { "aria-label": "Which computer tries" }, el("option", { value: "" }, "This field computer"),
      ...trying.map((other) => el("option", { value: other.mac }, other.name)));
    const answer = el("p", { class: "small", role: "status" });
    const button = el("button", { class: "btn", onclick: async () => {
      button.disabled = true;
      answer.className = "small muted";
      answer.textContent = "Trying. This takes up to half a minute…";
      try {
        const result = await api("/api/computers/test", { method: "POST", body: { from: from.value, to: node.mac } });
        const word = { yes: "Yes. ", no: "No. ", unknown: "Not known. " }[result.answer];
        answer.className = "small" + (result.asChosen ? "" : " warn");
        answer.replaceChildren(el("b", {}, result.tried ? word : "Not tried. "), result.text);
      } catch (error) {
        answer.className = "small warn";
        answer.textContent = error.message;
      }
      button.disabled = false;
    } }, "Try it now");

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
      el("div", { class: "net-buttons" }, button), answer);
  };
})();

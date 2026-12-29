"use strict";
// The Update card of Galaxia Field and Galaxia Driver Station. It uses el, api and toast of the page it is on.
const updateCard = (() => {
  let root = null, status = null, timer = null, away = false, goingBack = false;

  const post = (path) => fetch("/api/update/" + path, { method: "POST" }).then(async (response) => {
    const data = await response.json().catch(() => ({}));
    if (!response.ok) throw new Error(data.error || response.statusText);
    return data;
  });
  const megabytes = (bytes) => (bytes / 1e6).toFixed(0) + " MB";
  const day = (text) => new Date(text).toLocaleDateString([], { day: "numeric", month: "long", year: "numeric" });

  // Every computer of the field that is known, with its version, and whether they are the same.
  const ago = (text) => {
    const minutes = Math.round((Date.now() - new Date(text)) / 60000);
    return minutes < 60 ? minutes + " min ago" : minutes < 2880 ? Math.round(minutes / 60) + " hours ago" : Math.round(minutes / 1440) + " days ago";
  };
  const label = (one) => one.title + (one.name || one.id ? " " + (one.name || one.id) : "");
  const fits = (one) => one.order === 0 && one.version;
  const here = (one) => !one.address; // Galaxia FMS runs on this same computer.
  function advice(one) {
    if (one.order > 0 && one.version) return "newer than here. Update this computer.";
    if (here(one)) return "not the installed one. When no match is running, close it and start Galaxia FMS from the desktop.";
    return "older than here. " + (status.kind === "driver station computer" ? "Update the field computer." : "Update it at that computer, or run its setup program there once.");
  }
  function others() {
    const known = status.others || [];
    if (!known.length) return [el("p", { class: "muted", style: "margin-top:12px" }, status.kind === "driver station computer" ? "The field computer is not found, so its version is not known."
      : "No driver station computer has been heard from yet. Each shows here once its Galaxia Driver Station has found the field.")];
    const wrong = known.filter((one) => !fits(one)).length;
    return [
      el("h4", { style: "margin:16px 0 8px" }, "Computers of the field"),
      el("div", { class: "notice " + (wrong ? "error" : "ok"), id: "update-fit" }, wrong
        ? "Not all have the same version. Old and new work together, but give them the same one before an event."
        : "All have version " + status.version + "."),
      el("table", { id: "update-computers", style: "width:100%;border-collapse:collapse" }, ...known.map((one) => el("tr", {},
        el("td", { style: "padding:6px 12px 6px 0;vertical-align:top" }, el("strong", {}, label(one)),
          el("div", { class: "muted" }, [one.address, one.away ? "last seen " + ago(one.seen) : ""].filter(Boolean).join(", "))),
        el("td", { style: "padding:6px 12px 6px 0;vertical-align:top" }, one.version ? "Version " + one.version : "Does not say its version",
          fits(one) ? null : el("div", { class: "muted" }, one.version ? capital(advice(one)) : "So it is " + advice(one))),
        el("td", { style: "padding:6px 0;text-align:right;vertical-align:top" }, one.away && one.address
          ? el("button", { class: "btn small ghost", title: "It is no computer of this field any more", onclick: () => press("forget?address=" + encodeURIComponent(one.address)) }, "Forget") : null)))),
    ];
  }

  // On the first page of each program: a line when a computer that runs now has another version.
  function watch(node, open) {
    const look = async () => {
      try {
        const response = await fetch("/api/update");
        if (response.status === 403) return; // Only this computer's own page can do something about it.
        const fresh = await response.json();
        const wrong = fresh.installed && !fresh.phase ? (fresh.others || []).filter((one) => !one.away && !fits(one)) : [];
        node.replaceChildren(...(wrong.length ? [el("div", { class: "notice info", id: "versions-differ", style: "margin-bottom:16px" },
          "Different versions of Galaxia: this computer has " + fresh.version + ", " + wrong.map((one) => label(one) + " has " + (one.version || "an older one")).join(", ") + ". ",
          el("button", { class: "btn small", onclick: open }, "Show"))] : []));
      } catch { /* The program is away; its page says so. */ }
      setTimeout(look, 60000);
    };
    look();
  }

  async function press(path) {
    try { status = await post(path); }
    catch (error) { toast(error.message, true); }
    refresh();
  }

  const moment = (text) => new Date(text).toLocaleString([], { day: "numeric", month: "long", hour: "2-digit", minute: "2-digit" });

  async function refresh() {
    clearTimeout(timer);
    try {
      const response = await fetch("/api/update");
      if (response.status === 403) { root.replaceChildren(el("p", { class: "muted" }, "Updates are made on the computer itself.")); return; }
      const fresh = await response.json();
      // Back after the change: the page itself may be another version's too.
      if (away) { location.reload(); return; }
      status = fresh;
    } catch {
      if (status && status.phase === "switching") away = true;
    }
    render();
    if (away || (status && status.phase)) timer = setTimeout(refresh, 700);
  }

  // What a change of version means, asked before each one.
  function sure(title, what) {
    const ds = status.kind === "driver station computer";
    const text = title + "\n\n" + what + "\n\n" + (ds
      ? "Disable the robot first. This program and its stop panel close and come back by themselves in about half a minute; until then only the Driver Station's own keys stop the robot."
      : "Galaxia Field and Galaxia FMS close and come back by themselves in about half a minute. Tablets, displays and driver stations connect again after that. It is refused while a match is running or not committed.")
      + (status.warning ? "\n\n" + status.warning : "");
    return confirm(text);
  }

  function render() {
    if (!root || !status) return;
    const parts = [];
    if (!status.installed) {
      root.replaceChildren(el("p", { class: "muted" },
        "This program runs from a folder it was copied to, so it cannot update itself. Run Galaxia's setup program once: it takes your settings along."));
      return;
    }
    const busy = away || status.phase !== "", ds = status.kind === "driver station computer";
    parts.push(el("p", {}, "Version ", el("strong", {}, status.version), " is in use.",
      status.previous ? el("span", { class: "muted" }, " Before it: " + status.previous + ".") : null));
    if (status.last && !status.last.ok) parts.push(el("div", { class: "notice error" }, status.last.message));
    if (status.problem) parts.push(el("div", { class: "notice error" }, capital(status.problem)));
    const found = status.available;
    if (found && !busy) {
      if (!status.newer) parts.push(el("div", { class: "notice ok" }, "This is the newest version."));
      else {
        parts.push(el("div", { class: "notice info" }, "Version ", el("strong", {}, found.version), " of " + day(found.published) + " is out.",
          found.problem ? " " + found.problem : ""));
        if (found.notes) parts.push(el("details", { style: "margin-bottom:12px" }, el("summary", { class: "muted" }, "What is new"),
          el("div", { class: "update-notes", style: "white-space:pre-wrap;max-height:260px;overflow:auto;padding:8px 0" }, found.notes)));
      }
    }
    if (status.phase === "downloading") {
      const share = status.total > 0 ? Math.round(100 * status.done / status.total) : 0;
      const text = status.total > 0 && status.done >= status.total ? "Checking and unpacking"
        : "Downloading: " + megabytes(status.done) + (status.total > 0 ? " of " + megabytes(status.total) : "");
      parts.push(el("p", {}, text), el("div", { class: "bar", style: "margin-bottom:12px" },
        el("div", { style: "width:" + share + "%" })));
    } else if (status.phase === "checking") parts.push(el("p", { class: "muted" }, "Asking GitHub…"));
    else if (busy) parts.push(el("p", {}, "Changing the version. The programs come back by themselves."));

    const buttons = [];
    if (found && status.newer && !found.problem) buttons.push(el("button", { class: "btn primary", disabled: busy, id: "update-install",
      onclick: () => sure("Update to version " + found.version + "?", "It is downloaded and checked first (" + megabytes(found.size) + "). Settings and data stay as they are, and a copy of them is made.") && press("install") }, "Update to " + found.version));
    buttons.push(el("button", { class: "btn", disabled: busy, id: "update-check", onclick: () => press("check") }, "Look for a new version"));
    if (status.previous) buttons.push(el("button", { class: "btn ghost", disabled: busy, id: "update-back",
      onclick: () => { goingBack = !goingBack; render(); } }, "Go back to " + status.previous));
    parts.push(el("div", { style: "display:flex;gap:8px;flex-wrap:wrap" }, ...buttons));
    if (goingBack && status.previous && !busy) parts.push(el("div", { class: "notice info", style: "margin-top:12px" },
      el("p", {}, "Which settings and data should version " + status.previous + " have? A copy of today's is made either way, in \"before updates\"."),
      el("div", { style: "display:flex;gap:8px;flex-wrap:wrap" },
        el("button", { class: "btn", id: "update-back-keep", onclick: () => sure("Go back to version " + status.previous + "?",
          "Everything stays as it is now. What only version " + status.version + " knows, such as a setting that is new in it, can be lost once version "
          + status.previous + " saves.") && press("back") }, "Today's"),
        status.copied ? el("button", { class: "btn", id: "update-back-before", onclick: () => sure("Go back to version " + status.previous + " and to the data of "
          + moment(status.copied) + "?", "Everything done since then goes: " + (ds ? "settings of this program." : "matches, results, teams and settings.") + " A copy of it stays in \"before updates\", in " + status.data + ".") && press("back?data=before") },
          "Those from before the update, " + moment(status.copied)) : null)));
    parts.push(...others());
    parts.push(el("p", { class: "hint" }, "Programs: " + status.folder + ". Settings and data: " + status.data + "."));
    root.replaceChildren(...parts);
  }

  const capital = (text) => { text = text.charAt(0).toUpperCase() + text.slice(1); return /[.!?]$/.test(text) ? text : text + "."; };

  return { watch, show(node) { root = node; refresh(); } };
})();

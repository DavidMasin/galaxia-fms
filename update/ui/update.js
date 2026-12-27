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

  // Whether the field's computers have versions that fit together.
  function others() {
    const ds = status.kind === "driver station computer";
    return (status.others || []).map((one) => {
      let words;
      if (one.order === 0 && one.version) words = "version " + one.version + ", the same as here.";
      else if (one.order > 0) words = el("strong", {}, "version " + one.version + ", newer than here. Update this computer.");
      else words = el("strong", {}, (one.version ? "version " + one.version + ", older than here. " : "a copy that does not say its version. ")
        + (ds ? "Update the field computer." : "Update it there, or run its setup program once."));
      return el("p", { class: "muted" }, one.title + (one.address ? " (" + one.address + ")" : "") + ": ", words);
    });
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

  return { show(node) { root = node; refresh(); } };
})();

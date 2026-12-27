"use strict";
// The Update card of Galaxia Field and Galaxia Driver Station. It uses el, api and toast of the page it is on.
const updateCard = (() => {
  let root = null, status = null, timer = null, away = false;

  const post = (path) => fetch("/api/update/" + path, { method: "POST" }).then(async (response) => {
    const data = await response.json().catch(() => ({}));
    if (!response.ok) throw new Error(data.error || response.statusText);
    return data;
  });
  const megabytes = (bytes) => (bytes / 1e6).toFixed(0) + " MB";
  const day = (text) => new Date(text).toLocaleDateString([], { day: "numeric", month: "long", year: "numeric" });

  async function press(path) {
    try { status = await post(path); }
    catch (error) { toast(error.message, true); }
    refresh();
  }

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
      + "\n\nSettings and data stay as they are.";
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
    const busy = away || status.phase !== "";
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
      parts.push(el("p", {}, text), el("div", { style: "height:8px;border-radius:9px;background:rgba(128,128,128,.25);overflow:hidden;margin-bottom:12px" },
        el("div", { style: "height:100%;background:var(--blue, #4f8cff);width:" + share + "%" })));
    } else if (status.phase === "checking") parts.push(el("p", { class: "muted" }, "Asking GitHub…"));
    else if (busy) parts.push(el("p", {}, "Changing the version. The programs come back by themselves."));

    const buttons = [];
    if (found && status.newer && !found.problem) buttons.push(el("button", { class: "btn primary", disabled: busy, id: "update-install",
      onclick: () => sure("Update to version " + found.version + "?", "It is downloaded and checked first (" + megabytes(found.size) + ").") && press("install") }, "Update to " + found.version));
    buttons.push(el("button", { class: "btn", disabled: busy, id: "update-check", onclick: () => press("check") }, "Look for a new version"));
    if (status.previous) buttons.push(el("button", { class: "btn ghost", disabled: busy, id: "update-back",
      onclick: () => sure("Go back to version " + status.previous + "?", "What was saved since the update is kept.") && press("back") }, "Go back to " + status.previous));
    parts.push(el("div", { style: "display:flex;gap:8px;flex-wrap:wrap" }, ...buttons));
    parts.push(el("p", { class: "hint" }, "Programs: " + status.folder + ". Settings and data: " + status.data + "."));
    root.replaceChildren(...parts);
  }

  const capital = (text) => { text = text.charAt(0).toUpperCase() + text.slice(1); return /[.!?]$/.test(text) ? text : text + "."; };

  return { show(node) { root = node; refresh(); } };
})();

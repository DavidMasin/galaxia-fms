// The top bar of the pages that show recordings: the list, all cameras, the graphs, autonomous runs side by side, a log
// file, the field in 3D, and the cameras live.
// A page has it with two lines:
//
//   <script src="/static/viewer_bar.js" defer></script>
//   <viewer-bar page="grid"></viewer-bar>      page: library, grid, review, compare, open, field or live
//
// recording="<id>" on it, set again when another one is opened, takes the recording along to the other pages. Without it
// the bar goes by the ?id= in the page's address, when somebody goes to another page. A function
// in its property "at" that gives the second in the recording takes the moment along too. What a page puts inside the
// element stands between the links and "Live cameras". Its property "keys", such as [["K", "Play or pause"]], is what the
// button "Keys" shows.
//
// Space and Enter are no page's keys: the Driver Station hears them from every window, Space as the emergency stop while
// the robot is enabled and Enter to disable it. So on every page with this bar, what was pressed with the mouse lets go of
// the keyboard again: else the emergency stop would press it once more. Who goes to a button with Tab can press it by key.
(() => {
  if (customElements.get("viewer-bar")) return;

  const written = 'textarea, [contenteditable], input:not([type=button], [type=checkbox], [type=radio], [type=range], [type=submit], [type=reset], [type=color], [type=file])';
  const letGo = () => {
    let active = document.activeElement;
    while (active?.shadowRoot?.activeElement) active = active.shadowRoot.activeElement;
    if (!active || active === document.body || active.matches(written)) return;
    const rest = active.closest("dialog")?.querySelector("[autofocus]");  // The keyboard stays in a dialog, at its heading.
    if (rest) rest.focus(); else active.blur();
  };
  // A press by key has no detail. A list to choose from closes when it loses the keyboard, so it lets go once chosen.
  // What the page does with the press comes first.
  let byMouse = false;
  addEventListener("pointerdown", () => { byMouse = true; }, true);
  addEventListener("keydown", () => { byMouse = false; }, true);
  addEventListener("click", event => {
    if (event.detail > 0 && event.composedPath()[0].localName !== "select") setTimeout(letGo);
  }, true);
  addEventListener("change", () => { if (byMouse) setTimeout(letGo); }, true);

  const pages = [
    { id: "library", name: "Recordings", path: "/recordings/library" },
    { id: "grid", name: "All cameras", path: "/recordings/grid", takes: true },
    { id: "review", name: "Graphs", path: "/recordings/review", takes: true },
    { id: "compare", name: "Compare", path: "/recordings/compare", takes: true },
    { id: "open", name: "Open a log file", path: "/recordings/open" },
    { id: "field", name: "3D field", path: "/field3d", takes: true },
    { id: "live", name: "Live cameras", path: "/recordings/grid?live=1" },
  ];

  const style = `
    :host { display: block; flex: none; background: var(--bg-2, #10171b); border-bottom: 1px solid var(--line, #29363d);
      font: 15px/1.3 var(--font, "Segoe UI", system-ui, sans-serif); }
    nav { display: flex; flex-wrap: wrap; align-items: center; gap: 2px 4px; padding: 0 12px; }
    a { padding: 11px 12px; color: var(--text, #edf3f5); text-decoration: none; white-space: nowrap; border-bottom: 3px solid transparent; }
    a[href]:hover { background: var(--panel-2, #1d282e); }
    a[aria-current] { border-color: var(--brand, #2999ba); font-weight: 600; }
    a:not([href]) { color: var(--faint, #80939c); cursor: default; }
    a:focus-visible { outline: 3px solid var(--brand, #2999ba); outline-offset: -3px; }
    button { font: inherit; font-size: 13px; padding: 5px 10px; color: var(--muted, #a3b4bc); background: none; cursor: pointer;
      border: 1px solid var(--line-2, #637983); border-radius: 6px; }
    button:hover { color: var(--text, #edf3f5); } button:focus-visible { outline: 3px solid var(--brand, #2999ba); }
    dl { display: flex; flex-wrap: wrap; gap: 6px 22px; margin: 0; padding: 8px 24px 12px; color: var(--muted, #a3b4bc); font-size: 14px; }
    dl > div { display: flex; flex: none; padding: 0; gap: 8px; } dt { color: var(--text, #edf3f5); font-weight: 600; } dd { margin: 0; }
    p { margin: 0; flex-basis: 100%; } [hidden] { display: none; }
    nav > div { flex: 1 1 0; min-width: 0; display: flex; flex-wrap: wrap; align-items: center; gap: 8px 12px; padding: 4px 8px; }`;

  // The pages came one by one. One that this camera program does not have is said to be missing, and not a dead link.
  const missing = new Set();
  const looked = Promise.all(pages.map(async page => {
    const answer = await fetch(page.path, { method: "HEAD", cache: "no-store" }).catch(() => null);
    if (answer?.status === 404) missing.add(page.id);
  }));

  customElements.define("viewer-bar", class extends HTMLElement {
    static observedAttributes = ["page", "recording"];

    connectedCallback() {
      if (this.shadowRoot) return;
      if (Object.hasOwn(this, "keys")) { // Set before this script had run.
        const { keys } = this;
        delete this.keys;
        this.keys = keys;
      }
      const root = this.attachShadow({ mode: "open" });
      const sheet = document.createElement("style"), list = document.createElement("nav"), middle = document.createElement("div");
      sheet.textContent = style;
      list.setAttribute("aria-label", "Recordings");
      middle.append(document.createElement("slot"));
      this.links = pages.map(page => {
        const link = document.createElement("a");
        link.textContent = page.name;
        // The moment is only known when somebody goes there.
        for (const event of ["pointerdown", "focus"]) link.addEventListener(event, () => this.point(page, link));
        link.addEventListener("click", () => this.point(page, link));
        return link;
      });
      this.help = document.createElement("dl");
      this.help.hidden = true;
      this.button = document.createElement("button");
      this.button.textContent = "Keys";
      this.button.addEventListener("click", () => { this.help.hidden = !this.help.hidden; this.tell(); });
      list.append(...this.links.slice(0, -1), middle, this.links.at(-1), this.button);
      root.append(sheet, list, this.help);
      this.tell();
      this.show();
      looked.then(() => this.show());
    }

    get keys() { return this.told || []; }
    set keys(keys) { this.told = keys; if (this.help) this.tell(); }

    tell() {
      this.button.hidden = !this.keys.length;
      this.button.setAttribute("aria-expanded", !this.help.hidden);
      const warning = document.createElement("p");
      warning.textContent = "Space and Enter belong to the Driver Station. It hears them from this window too: Space stops an enabled robot at once.";
      this.help.replaceChildren(...this.keys.map(([key, does]) => {
        const row = document.createElement("div"), name = document.createElement("dt"), what = document.createElement("dd");
        name.textContent = key;
        what.textContent = does;
        row.append(name, what);
        return row;
      }), warning);
    }

    attributeChangedCallback() { if (this.links) this.show(); }

    show() {
      pages.forEach((page, i) => {
        const link = this.links[i], here = page.id === this.getAttribute("page");
        link.toggleAttribute("aria-current", here);
        if (here) link.setAttribute("aria-current", "page");
        link.title = missing.has(page.id) && !here ? "Not in this version of the camera program" : "";
        this.point(page, link);
      });
    }

    point(page, link) {
      if (missing.has(page.id)) return link.removeAttribute("href");
      const id = this.getAttribute("recording") || new URLSearchParams(location.search).get("id"), at = typeof this.at === "function" ? this.at() : null;
      const more = new URLSearchParams(page.takes && id ? { id } : {});
      if (page.takes && id && Number.isFinite(at) && at > 0) more.set("at", at.toFixed(2));
      link.href = page.path + (more.size ? "?" + more : "");
    }
  });
})();

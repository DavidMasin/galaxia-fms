// The top bar of the pages that show recordings: the list, all cameras, the graphs, a log file, and the cameras live.
// A page has it with two lines:
//
//   <script src="/static/viewer_bar.js" defer></script>
//   <viewer-bar page="grid"></viewer-bar>      page: library, grid, review, open or live
//
// recording="<id>" on it, set again when another one is opened, takes the recording along to the other pages. A function
// in its property "at" that gives the second in the recording takes the moment along too. What a page puts inside the
// element stands between the links and "Live cameras".
(() => {
  if (customElements.get("viewer-bar")) return;

  const pages = [
    { id: "library", name: "Recordings", path: "/recordings/library" },
    { id: "grid", name: "All cameras", path: "/recordings/grid", takes: true },
    { id: "review", name: "Graphs", path: "/recordings/review", takes: true },
    { id: "open", name: "Open a log file", path: "/recordings/open" },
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
    div { flex: 1 1 0; min-width: 0; display: flex; flex-wrap: wrap; align-items: center; gap: 8px 12px; padding: 4px 8px; }`;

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
      list.append(...this.links.slice(0, -1), middle, this.links.at(-1));
      root.append(sheet, list);
      this.show();
      looked.then(() => this.show());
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
      const id = this.getAttribute("recording"), at = typeof this.at === "function" ? this.at() : null;
      const more = new URLSearchParams(page.takes && id ? { id } : {});
      if (page.takes && id && Number.isFinite(at) && at > 0) more.set("at", at.toFixed(2));
      link.href = page.path + (more.size ? "?" + more : "");
    }
  });
})();

// The bar that joins the pages of the camera programs: where to go, and which of them run. Any page of theirs on the
// same computer has it with one line, <script src="http://localhost:8791/static/bar.js" defer></script>. It goes to the
// top of the page, or where the page has a <galaxia-bar>. Without the camera program there is no bar, and no harm.
(() => {
  if (!["localhost", "127.0.0.1"].includes(location.hostname) || customElements.get("galaxia-bar")) return;

  const pages = [
    { name: "Cameras", address: "http://localhost:8791/", start: "Run start-receiver.bat in galaxia-cameras." },
    { name: "Live stream", address: "http://localhost:8792/", start: "Run galaxia-stream.exe in galaxia-cameras. Only needed to stream, and it does not go live by itself." },
    { name: "Robot follow", address: "http://localhost:8794/", start: "Run start-looking.bat in galaxia-follow. It shows people and the robot on the map, and does not drive." },
    { name: "Measure places", address: "http://localhost:8795/", start: "Run measure.bat in galaxia-cameras\\positions. Only needed after a camera was moved." },
    { name: "Camera setup", address: "http://localhost:8793/", start: "Run start-receiver.bat in galaxia-cameras." },
    { name: "FMS", address: "http://10.0.100.5:8080/", start: "It runs on the field PC, and only while the field is in FMS mode." },
  ];

  const style = `
    :host { display: block; background: #05070b; color: #9aa4ba; font: 13px/1.4 "Segoe UI Variable", "Segoe UI", Inter, system-ui, sans-serif; }
    nav { display: flex; align-items: center; gap: 2px; padding: 0 10px; overflow-x: auto; scrollbar-width: none; }
    a, button { display: flex; align-items: center; gap: 7px; flex: none; padding: 6px 10px; font: inherit; color: inherit;
      background: none; border: 0; text-decoration: none; cursor: pointer; }
    a { color: #e8ecf5; }
    a:hover, button:hover { background: #1e2637; }
    :focus-visible { outline: 2px solid #4f8cff; outline-offset: -2px; }
    [aria-current] { background: #1e2637; font-weight: 650; }
    i { width: 8px; height: 8px; border-radius: 50%; box-sizing: border-box; border: 1.5px solid #667089; }
    .runs i { background: #22c55e; border-color: #22c55e; }
    p { margin: 0; padding: 4px 20px 8px; color: #e8ecf5; }
    p[hidden] { display: none; }`;

  class Bar extends HTMLElement {
    connectedCallback() {
      if (this.shadowRoot) return;
      const root = this.attachShadow({ mode: "open" });
      const sheet = document.createElement("style");
      sheet.textContent = style;
      this.list = document.createElement("nav");
      this.list.setAttribute("aria-label", "Pages of the camera programs");
      this.help = document.createElement("p");
      this.help.setAttribute("role", "status");
      this.help.hidden = true;
      root.append(sheet, this.list, this.help);
      this.items = pages.map(page => ({ page, runs: undefined, element: null }));
      for (const item of this.items) this.show(item, new URL(item.page.address).port === location.port);
      const look = () => { if (!document.hidden) for (const item of this.items) this.look(item); };
      look();
      setInterval(look, 10000);
      document.addEventListener("visibilitychange", look);
    }

    async look(item) {
      if (new URL(item.page.address).port === location.port) return;
      // Another program's answer cannot be read from here, but that there is one is enough.
      const runs = await fetch(item.page.address, { method: "HEAD", mode: "no-cors", cache: "no-store", signal: AbortSignal.timeout(4000) })
        .then(() => true, () => false);
      if (runs !== item.runs) this.show(item, runs);
    }

    // A page that runs is a link. One that does not is a button that says how to start it.
    show(item, runs) {
      const { page } = item, element = document.createElement(runs ? "a" : "button");
      item.runs = runs;
      element.append(document.createElement("i"), page.name);
      element.className = runs ? "runs" : "";
      element.title = runs ? "Running" : "Not running";
      if (runs) {
        element.href = page.address;
        if (new URL(page.address).port === location.port) element.setAttribute("aria-current", "page");
        else element.target = "galaxia-" + new URL(page.address).port;  // One tab for each, however often it is clicked.
      } else {
        element.onclick = () => {
          const text = `${page.name} is not running. ${page.start}`;
          this.help.hidden = this.help.textContent === text && !this.help.hidden;
          this.help.textContent = text;
        };
      }
      if (runs && this.help.textContent.startsWith(page.name)) this.help.hidden = true;
      const focused = item.element && this.shadowRoot.activeElement === item.element;
      if (item.element) item.element.replaceWith(element); else this.list.append(element);
      item.element = element;
      if (focused) element.focus();
    }
  }

  customElements.define("galaxia-bar", Bar);
  if (!document.querySelector("galaxia-bar")) {
    const bar = document.createElement("galaxia-bar"), body = getComputedStyle(document.body);
    // Up to the edges, whatever room the page leaves around itself.
    bar.style.margin = `-${body.paddingTop} -${body.paddingRight} ${body.paddingTop} -${body.paddingLeft}`;
    document.body.prepend(bar);
  }
})();

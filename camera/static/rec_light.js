// The recording light: whether a film is being made now, in one line that people learn to glance at. A page of the camera
// program has it with <script src="/static/rec_light.js" defer></script> and <rec-light></rec-light>.
//
// It only shows. It makes no sound, opens nothing by itself and never takes the keyboard, which belongs to the Driver
// Station. What it says comes ready from /rec-light.json (camera/watch.go). Red is only for a film that grows on the disk.
(() => {
  if (customElements.get("rec-light")) return;

  const style = `
    :host { display: inline-block; position: relative; font: 500 15px/1.4 var(--font, system-ui, sans-serif); }
    :host([hidden]) { display: none; }
    button { display: flex; align-items: center; gap: 8px; max-width: min(560px, 80vw); padding: 5px 2px; font: inherit; text-align: left;
      color: var(--text, #edf3f5); background: none; border: 0; cursor: default; }
    button.more { cursor: pointer; }
    button.more:hover span { text-decoration: underline; }
    :focus-visible { outline: 3px solid var(--brand, #2999ba); outline-offset: 2px; }
    i { flex: none; box-sizing: border-box; width: 12px; height: 12px; border-radius: 50%; border: 2px solid var(--faint, #80939c); }
    .rec i { background: var(--red, #ff6b66); border-color: var(--red, #ff6b66); }
    .warn i { background: var(--amber, #f2b233); border-color: var(--amber, #f2b233); }
    .warn { color: var(--amber, #f2b233); }
    ul { position: absolute; z-index: 20; top: 100%; left: 0; width: min(420px, 90vw); margin: 4px 0 0; padding: 12px 16px; list-style: none;
      color: var(--text, #edf3f5); background: var(--panel-2, #1d282e); border: 1px solid var(--line-2, #637983);
      border-radius: var(--radius, 10px); box-shadow: var(--shadow, none); font-weight: 400; }
    ul[hidden] { display: none; }
    li + li { margin-top: 10px; }
    b { display: block; font-weight: 600; }`;

  class RecLight extends HTMLElement {
    connectedCallback() {
      if (this.shadowRoot) return;
      const root = this.attachShadow({ mode: "open" });
      const make = (tag, text = "") => Object.assign(document.createElement(tag), { textContent: text });
      this.make = make;
      this.button = Object.assign(make("button"), { type: "button" });
      this.says = make("span");
      this.says.setAttribute("role", "status");
      this.button.append(make("i"), this.says);
      this.list = make("ul");
      this.list.hidden = this.hidden = true;
      root.append(make("style", style), this.button, this.list);
      // A press must not take the keyboard from where it is.
      this.button.addEventListener("pointerdown", event => event.preventDefault());
      this.button.addEventListener("mousedown", event => event.preventDefault());
      this.button.onclick = () => this.open(this.list.hidden && this.list.childElementCount > 0);
      document.addEventListener("click", event => { if (!event.composedPath().includes(this)) this.open(false); });
      document.addEventListener("keydown", event => { if (event.key === "Escape") this.open(false); });
      const again = async () => {
        await this.look();
        setTimeout(again, 1000);
      };
      again();
      // A page in the background is slowed down by the browser; it must not come back with what was so before.
      document.addEventListener("visibilitychange", () => { if (!document.hidden) this.look(); });
    }

    open(yes) {
      this.list.hidden = !yes;
      this.button.setAttribute("aria-expanded", yes);
    }

    async look() {
      let light;
      try {
        const response = await fetch("/rec-light.json", { cache: "no-store", signal: AbortSignal.timeout(3000) });
        if (response.status === 404) { this.hidden = true; return; } // A camera program from before the light.
        if (!response.ok) throw new Error();
        light = await response.json();
      } catch {
        light = { state: "wrong", level: "warn", text: "Not recording. The camera program does not answer", problems: [] };
      }
      this.show(light);
    }

    show({ state, level, text, title = "", problems = [] }) {
      this.hidden = state === "none";
      const key = JSON.stringify([state, level, text, title, problems]);
      if (key === this.shown) return;
      this.shown = key;
      if (this.says.textContent !== text) this.says.textContent = text;
      this.button.className = `${level} ${problems.length ? "more" : ""}`;
      this.button.title = title || "Whether the cameras are being recorded. It says nothing about the robot.";
      this.list.replaceChildren(...problems.map(problem => {
        const item = this.make("li");
        item.append(this.make("b", problem.short), `${problem.text} ${problem.do}`);
        return item;
      }));
      if (!problems.length) this.open(false);
    }
  }

  customElements.define("rec-light", RecLight);
})();

// <mark-button>: marks this moment in what is being recorded, with one press or the key X. On a page that plays a finished
// recording, give it `where = () => ({ id, at })`: then it adds a mark at that moment, with a note.
//
// It never takes the keyboard's place: the Driver Station hears Space and Enter from every window, as emergency stop and
// disable, so this must not be a button that somebody would press with them. Hence no focus after a click, and the key X.
const style = `
  :host { display: inline-flex; align-items: center; gap: 8px; position: relative; }
  :host([hidden]) { display: none; }
  button, input { font: inherit; color: var(--text); background: var(--panel-2); border: 1px solid var(--line-2);
    border-radius: var(--radius-s); padding: 6px 12px; }
  button { cursor: pointer; }
  input { width: 14em; }
  span { font-size: 13px; color: var(--muted); }
  span:empty, [hidden] { display: none; }`;

export async function send(path, body) {
  const response = await fetch(path, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body),
    signal: AbortSignal.timeout(5000) }).catch(() => null);
  const answer = await response?.json().catch(() => null);
  if (!response) throw new Error("The camera program does not answer.");
  if (!response.ok) throw new Error(answer?.error || "The camera program did not take it.");
  return answer;
}

class MarkButton extends HTMLElement {
  #where = null;

  set where(where) { this.#where = where; this.draw(); }

  connectedCallback() {
    if (!this.shadowRoot) {
      const sheet = document.createElement("style");
      sheet.textContent = style;
      this.button = document.createElement("button");
      this.button.tabIndex = -1;
      this.button.onmousedown = event => event.preventDefault();
      this.button.onclick = event => { if (event.detail) this.press(); }; // Not from a key.
      this.note = document.createElement("input");
      this.note.placeholder = "What happened? (optional)";
      this.note.maxLength = 200;
      this.note.setAttribute("aria-label", "Note for the mark");
      this.note.onkeydown = event => event.stopPropagation(); // The page has keys of its own.
      this.says = document.createElement("span");
      this.says.setAttribute("role", "status");
      this.attachShadow({ mode: "open" }).append(sheet, this.note, this.button, this.says);
      this.key = event => {
        if (event.repeat || event.ctrlKey || event.altKey || event.metaKey || this.hidden || document.querySelector("dialog[open]")) return;
        if (event.key.toLowerCase() !== "x" || event.composedPath()[0].matches?.("input:not([type=range]):not([type=checkbox]), textarea, select")) return;
        event.preventDefault();
        this.press();
      };
      this.draw();
    }
    document.addEventListener("keydown", this.key);
    this.look();
  }

  disconnectedCallback() { document.removeEventListener("keydown", this.key); }

  draw() {
    if (!this.button) return;
    this.note.hidden = !this.#where;
    this.button.textContent = this.#where ? "Add a mark here" : "Mark this moment";
    this.button.title = this.#where ? "Key X" : "Key X. The film shows it from 3 seconds before.";
  }

  // An older camera program knows no marks, and other computers may not make any.
  async look() {
    this.hidden = true;
    const response = await fetch("/recordings/mark", { signal: AbortSignal.timeout(5000) }).catch(() => null);
    this.hidden = !response?.ok;
  }

  async press() {
    const pressed = performance.now(), place = this.#where?.();
    if (this.#where && !place) return;
    try {
      if (place) {
        await send(`/recordings/${encodeURIComponent(place.id)}/marks`, { at: place.at, text: this.note.value });
        this.note.value = "";
        this.note.blur(); // So that the next X is a mark again.
        this.tell("Marked");
        this.dispatchEvent(new CustomEvent("marked", { detail: place }));
      } else {
        await send("/recordings/mark", { ago: (performance.now() - pressed) / 1000 });
        this.tell(`Marked at ${new Date().toLocaleTimeString([], { hour12: false })}`);
      }
    } catch (error) {
      this.tell(`Not marked: ${error.message}`, 8000);
    }
  }

  tell(text, wait = 3000) {
    clearTimeout(this.timer);
    this.says.textContent = text;
    this.timer = setTimeout(() => { this.says.textContent = ""; }, wait);
  }
}

if (!customElements.get("mark-button")) customElements.define("mark-button", MarkButton);

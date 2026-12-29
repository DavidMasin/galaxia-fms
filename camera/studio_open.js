// <studio-button> opens a recording in DogLog Studio at the second one is looking at; <studio-follow> lets a page's
// films follow Studio's cursor. Both bring their own look and show nothing where the camera program does not know them.
//
//   <studio-button recording="..."></studio-button>    button.at = () => seconds since the recording's start
//   <studio-follow></studio-follow>                    strip.viewer = { id, at, playing, open(id, { at, play }), seek(at), play(), pause() }

const look = `
  :host { display: inline-flex; align-items: center; flex-wrap: wrap; gap: 4px 10px; font: 500 15px/1.45 var(--font); color: var(--text); }
  :host([hidden]) { display: none; }
  button { font: inherit; color: inherit; background: var(--panel-2); border: 1px solid var(--line-2); border-radius: var(--radius); padding: 6px 13px; cursor: pointer; white-space: nowrap; }
  button:hover { border-color: var(--muted); }
  button:disabled { background: none; border-color: var(--line); color: var(--faint); cursor: default; }
  button[aria-pressed=true] { background: var(--brand-soft); border-color: var(--brand); }
  :focus-visible { outline: 3px solid var(--brand); outline-offset: 2px; }
  span { font-weight: 400; font-size: 13px; color: var(--muted); max-width: 46ch; overflow-wrap: anywhere; }
  a { color: var(--brand-text); font-size: 13px; }`;

const clock = seconds => `${Math.floor(Math.max(seconds, 0) / 60)}:${String(Math.floor(Math.max(seconds, 0) % 60)).padStart(2, "0")}`;

async function ask(address, what) {
  const response = await fetch(address, what && {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(what),
  });
  const answer = await response.json().catch(() => null);
  if (!response.ok || !answer) throw new Error(answer?.error || "The camera program did not answer.");
  return answer;
}

const command = () => ask("/recordings/studio.json").then(answer => answer.command, () => null);

class Small extends HTMLElement {
  constructor() {
    super();
    const root = this.attachShadow({ mode: "open" }), style = document.createElement("style");
    style.textContent = look;
    this.button = document.createElement("button");
    this.button.type = "button";
    this.says = document.createElement("span");
    this.says.setAttribute("role", "status");
    root.append(style, this.button, this.says);
    // The Driver Station hears Space and Enter from every window. They must not press this as well, so it does not keep
    // the focus of a click, and leaves both alone.
    this.button.addEventListener("mousedown", event => event.preventDefault());
    this.button.addEventListener("keydown", event => { if (event.key === " " || event.key === "Enter") event.preventDefault(); });
    this.button.addEventListener("keyup", event => { if (event.key === " ") event.preventDefault(); });
    this.button.addEventListener("click", () => this.press());
    this.hidden = true;
  }
}

class StudioButton extends Small {
  static observedAttributes = ["recording"];

  async connectedCallback() {
    this.button.textContent = "Open in DogLog Studio";
    this.here = await command();
    this.hidden = this.here === null;
    this.attributeChangedCallback();
  }

  attributeChangedCallback() {
    this.button.disabled = this.busy || !this.getAttribute("recording");
    if (!this.busy) this.tell("");
  }

  tell(text, link) {
    this.says.textContent = text;
    this.link?.remove();
    if (!link) return;
    this.link = document.createElement("a");
    Object.assign(this.link, { href: link, target: "_blank", rel: "noopener noreferrer", textContent: "Open it in the browser" });
    this.shadowRoot.append(this.link);
  }

  async press() {
    const recording = this.getAttribute("recording"), at = Number(this.at?.()) || 0;
    if (this.busy || !recording) return;
    this.busy = this.button.disabled = true;
    this.tell("Opening. This can take a minute when Studio is closed.");
    let text, link;
    try {
      const answer = await ask("/recordings/studio", { recording, at });
      link = answer.opened ? "" : answer.link;
      text = answer.moved ? `Open in Studio at ${answer.about ? "about " : ""}${clock(at)}. Look at its window.` : answer.why;
      if (link && !this.here) window.open(link, "_blank", "noopener,noreferrer");
    } catch (problem) {
      text = problem.message;
    }
    this.busy = false;
    this.button.disabled = !this.getAttribute("recording");
    // Another recording was opened on the page meanwhile: these words are not about that one.
    if (this.getAttribute("recording") === recording) this.tell(text, link); else this.tell("");
  }
}

const quickly = 1000, slowly = 3000, stillFor = 10000, giveUp = 60000;

class StudioFollow extends Small {
  async connectedCallback() {
    this.button.textContent = "Follow Studio";
    this.button.setAttribute("aria-pressed", "false");
    this.hidden = !await command();
  }

  disconnectedCallback() { this.stop(); }

  press() {
    if (this.on) { this.stop(); return; }
    this.on = {};
    this.button.setAttribute("aria-pressed", "true");
    this.says.textContent = "The films go where Studio's cursor is.";
    this.round(this.on);
  }

  stop(why = "") {
    clearTimeout(this.timer);
    this.on = null;
    this.button.setAttribute("aria-pressed", "false");
    this.says.textContent = why;
  }

  // One question after another, never two at a time, and none while nobody sees the page.
  async round(on) {
    let pause = quickly;
    if (!document.hidden && this.viewer) {
      const asked = performance.now();
      const now = await ask("/recordings/studio/cursor").catch(problem => ({ why: problem.message }));
      if (this.on !== on) return;
      try { pause = await this.follow(on, now, (asked + performance.now()) / 2); } catch (problem) { console.error(problem); }
      if (this.on !== on) return;
    }
    this.timer = setTimeout(() => this.round(on), pause);
  }

  async follow(on, now, when) {
    const viewer = this.viewer;
    if (now.why) {
      on.lost ??= when;
      if (viewer.playing) viewer.pause();
      on.last = null;
      if (when - on.lost > giveUp) this.stop(`${now.why}. Following has stopped.`); else this.says.textContent = `${now.why}.`;
      return slowly;
    }
    if (on.lost !== undefined && on.lost !== null) this.says.textContent = "The films go where Studio's cursor is.";
    on.lost = null;
    if (viewer.id !== now.recording) await viewer.open(now.recording, { at: now.at, play: false });
    const last = on.last;
    on.last = { at: now.at, when };
    const speed = last ? (now.at - last.at) / ((when - last.when) / 1000) : 0;
    // Studio plays at a tenth to a few times the speed. Anything else is somebody who jumped.
    if (speed > .05 && speed < 5) {
      on.moved = when;
      const there = now.at + speed * (performance.now() - when) / 1000;
      if (Math.abs(viewer.at - there) > .4) viewer.seek(there);
      if (!viewer.playing) viewer.play();
      return quickly;
    }
    if (viewer.playing) viewer.pause();
    if (Math.abs(viewer.at - now.at) > .02) viewer.seek(now.at);
    if (!last || now.at !== last.at) on.moved = when;
    return when - on.moved > stillFor ? slowly : quickly;
  }
}

customElements.define("studio-button", StudioButton);
customElements.define("studio-follow", StudioFollow);

// The part of the DogLog page about the room in the cloud: how full it is, how many evenings fit, what it costs, what is
// sent, and which recordings have their film only on this computer. It draws itself into <div id="doglog-room">.
import { make } from "/static/common.js";

const GB = 1e9;
const size = bytes => bytes >= 10 * GB ? `${Math.round(bytes / GB)} GB` : bytes >= GB / 10 ? `${(bytes / GB).toFixed(1)} GB` : `${Math.ceil(bytes / 1e6)} MB`;
const count = (number, one, many = one + "s") => `${number} ${number === 1 ? one : many}`;
const dollars = amount => amount ? `$${amount.toFixed(2)}` : "nothing";
const cost = (bytes, price) => Math.max(0, Math.ceil(bytes / GB) - price.free_gb) * price.per_gb;

const SIZES = {
  smaller: ["Smaller", "720p, at most 1.5 Mbit/s. An arm's joints and the pieces it holds are still clear."],
  smallest: ["Smallest", "540p, at most 0.7 Mbit/s. Shows where the robot went, but small things blur."],
  whole: ["As recorded", "Nearly three times the room and upload of Smaller."],
};
const KINDS = { match: "Matches and practice runs", enable: "Every enable", hand: "Recordings by hand with a robot in them", clip: "Clips" };

const STYLE = `
#doglog-room { display: grid; gap: var(--s4, 16px); }
#doglog-room h3, #doglog-room p, #doglog-room ul { margin: 0; }
#doglog-room h3 { font-size: var(--t-lead); font-weight: 600; }
#doglog-room .how-full { height: 12px; border-radius: 6px; background: var(--panel-2); border: 1px solid var(--line-2); overflow: hidden; display: flex; }
#doglog-room .how-full i { display: block; height: 100%; }
#doglog-room .stays { background: var(--brand-fill); } #doglog-room .may-leave { background: var(--brand); } #doglog-room .other { background: var(--faint); }
#doglog-room .facts { display: flex; flex-wrap: wrap; gap: 12px 32px; }
#doglog-room .facts b { display: block; font-size: var(--t-title); font-weight: 600; }
#doglog-room small, #doglog-room .quiet { color: var(--muted); font-size: var(--t-small); }
#doglog-room fieldset { border: 0; margin: 0; padding: 0; display: grid; gap: 8px; }
#doglog-room legend { font-weight: 600; padding: 0; margin-bottom: 6px; }
#doglog-room label { display: flex; gap: 10px; align-items: baseline; }
#doglog-room input:is([type=checkbox], [type=radio]) { width: auto; flex: none; }
#doglog-room label small { display: block; }
#doglog-room input[type=number] { width: 7em; }
#doglog-room .problem { border-left: 3px solid var(--amber); padding-left: 12px; }
#doglog-room .buttons { display: flex; flex-wrap: wrap; gap: 10px; align-items: center; }
#doglog-room ul { padding: 0; list-style: none; } #doglog-room li { padding: 7px 0; border-top: 1px solid var(--line); }
#doglog-room li span { display: block; color: var(--muted); font-size: var(--t-small); }`;

class Room {
  constructor(place) {
    document.head.append(make("style", {}, STYLE));
    this.full = make("div", { style: "display: grid; gap: 12px" });
    this.form = make("form", { style: "display: grid; gap: 16px" });
    this.here = make("div", { style: "display: grid; gap: 8px" });
    this.form.onsubmit = event => { event.preventDefault(); this.save(false); };
    this.form.oninput = () => { this.touched = true; this.answer.replaceChildren(); this.foresee(); };
    place.append(make("h3", {}, "Room in the cloud"), this.full, this.form, this.here);
    this.ask();
    setInterval(() => { if (!document.hidden) this.ask(); }, 30000);
  }

  async ask() {
    try {
      const response = await fetch("/doglog/room.json", { signal: AbortSignal.timeout(30000) });
      if (!response.ok) throw new Error();
      this.told = await response.json();
    } catch {
      this.full.replaceChildren(make("p", { className: "problem" }, "The camera program does not answer. What is below may be old."));
      return;
    }
    this.tellFull();
    if (!this.touched) this.draw(); // What somebody is choosing stays as it is.
    else this.foresee();
    this.tellHere();
  }

  tellFull() {
    const told = this.told, parts = [];
    if (told.problem) parts.push(make("p", { className: "problem" }, told.problem));
    if (!told.connected) {
      parts.push(make("p", { className: "quiet" }, "No storage is connected yet, so every film is only on this computer. You can choose already what is to be sent."));
    } else if (!told.problem) {
      const share = bytes => `width: ${Math.min(100, 100 * bytes / Math.max(told.limit, told.used))}%`;
      const mayLeave = Math.max(0, told.used - told.kept - told.logs - told.other);
      parts.push(
        make("div", { className: "how-full", role: "img", "aria-label": `${size(told.used)} of ${size(told.limit)} used` },
          make("i", { className: "stays", style: share(told.kept) }), make("i", { className: "may-leave", style: share(mayLeave) }), make("i", { className: "other", style: share(told.logs + told.other) })),
        make("div", { className: "facts" },
          make("div", {}, make("b", {}, `${size(told.used)} of ${size(told.limit)}`), make("small", {}, `films of ${count(told.recordings, "recording")} in the cloud`)),
          ...(told.price ? [make("div", {}, make("b", {}, told.price.now ? `${dollars(told.price.now)} a month` : "Free"), make("small", {}, "for what is there now"))] : [])));
      const words = [];
      if (told.kept) words.push(`${size(told.kept)} is marked Keep and never leaves by itself.`);
      if (told.logs) words.push(`${size(told.logs)} is logs, which stay for good.`);
      if (told.other) words.push(`${size(told.other)} is not from Galaxia. It counts, and Galaxia never touches it.`);
      if (told.used > told.limit) words.push("That is more than was chosen. What is left cannot leave by itself: take Keep off some recordings, or choose more room.");
      else words.push("When it is full, the oldest films that nobody marked Keep leave the cloud first. Their logs stay in DogLog, and the films on this computer stay too.");
      if (told.only_there) words.push(`The films of ${count(told.only_there, "recording")} are only in the cloud, as this computer had to make room. Mark the ones you want to keep.`);
      parts.push(make("p", {}, words.join(" ")));
      if (told.old_blur) parts.push(this.oldBlur(told));
    }
    this.full.replaceChildren(...parts);
  }

  oldBlur({ old_blur: old, old_blur_lost: lost }) {
    const words = [`The films of ${count(old, "recording")} in the cloud do not have the blur that is chosen now. Your DogLog team can see them as they were sent.`];
    if (lost) words.push(`${lost === old ? "They are" : `The films of ${lost} are`} not on this computer any more and cannot be sent again: delete them in the cloud if they must not be seen.`);
    const button = make("button", { type: "button", onclick: async () => {
      button.disabled = true;
      try {
        const response = await fetch("/doglog/room/blur", { method: "POST", headers: { "Content-Type": "application/json" }, body: "{}", signal: AbortSignal.timeout(30000) });
        const answer = await response.json().catch(() => ({}));
        if (!response.ok) throw new Error(answer.error || `It was refused (${response.status}).`);
        button.replaceWith(`${count(answer.again, "recording")} will be sent again. The old films are seen until then.`);
      } catch (problem) { button.disabled = false; button.after(` ${problem.message}`); }
    } }, "Send them again with the blur");
    return make("div", { className: "problem", style: "display: grid; gap: 10px" }, make("p", {}, words.join(" ")), make("div", {}, ...(lost < old ? [button] : [])));
  }

  draw() {
    const told = this.told;
    const choice = (type, name, value, checked, text, more) => {
      const input = make("input", { type, name, value });
      input.checked = checked;
      return make("label", {}, input, make("span", {}, text, ...(more ? [make("small", {}, more)] : [])));
    };
    this.outlook = make("p", { "aria-live": "polite" });
    this.answer = make("div", { "aria-live": "polite" });
    this.form.replaceChildren(
      make("fieldset", {}, make("legend", {}, "What goes to DogLog"),
        ...Object.entries(KINDS).map(([kind, text]) => choice("checkbox", "kind", kind, told.kinds.includes(kind), text)),
        choice("checkbox", "only_kept", "yes", told.only_kept, "Only what I marked Keep")),
      make("fieldset", {}, make("legend", {}, "Size of the films in the cloud"),
        ...Object.entries(SIZES).map(([value, [text, more]]) => choice("radio", "size", value, told.size === value, text, more)),
        make("small", {}, "The film on this computer always stays as it was recorded. Smaller ones are made while nothing is recorded or streamed.")),
      make("fieldset", {}, make("legend", {}, "Most room to use"),
        make("label", {}, make("input", { type: "number", name: "budget_gb", min: 1, max: 100000, step: 1, required: true, value: told.budget_gb, "aria-label": "Most room to use, in GB" }), "GB"),
        this.outlook),
      make("div", { className: "buttons" }, make("button", { type: "submit", className: "main" }, "Save")), this.answer);
    this.foresee();
  }

  // What the numbers that stand there mean. How many evenings fit depends on the size, which only the program knows.
  foresee() {
    const told = this.told, fields = new FormData(this.form), limit = Number(fields.get("budget_gb")) * GB;
    if (!limit) { this.outlook.textContent = ""; return; }
    const same = fields.get("size") === told.size && this.kinds().join() === told.kinds.join() && fields.has("only_kept") === told.only_kept;
    const words = [];
    if (same && told.evening_bytes) {
      const fit = Math.floor(Math.max(0, limit - told.kept - told.logs - told.other) / told.evening_bytes);
      words.push(`About ${count(fit, "evening")} ${fit === 1 ? "fits" : "fit"} at a time: ${told.measured ? "your last evenings took" : "one with three cameras and 45 minutes of film takes"} up to ${size(told.evening_bytes)} each.`);
    } else words.push("Save to see how many evenings fit.");
    if (told.price) {
      const { free_gb: free, per_gb: per, read, page } = told.price, full = cost(limit, told.price);
      words.push(full ? `Full, it costs ${dollars(full)} a month at Cloudflare.` : "Cloudflare asks nothing for that.");
      this.outlook.replaceChildren(words.join(" "), make("br"), make("small", {}, `${free} GB are free, then $${per} for each GB a month from 1 January 2027 (`,
        make("a", { href: page, target: "_blank", rel: "noopener noreferrer" }, "Cloudflare's prices"), `, read on ${read}).`));
    } else this.outlook.textContent = words.join(" ");
  }

  kinds() {
    const chosen = new FormData(this.form).getAll("kind");
    return this.told.kinds.filter(kind => chosen.includes(kind)).concat(chosen.filter(kind => !this.told.kinds.includes(kind)));
  }

  async save(sure) {
    const fields = new FormData(this.form);
    const what = { size: fields.get("size"), budget_gb: Number(fields.get("budget_gb")), only_kept: fields.has("only_kept"), kinds: this.kinds(), sure };
    const button = this.form.querySelector("button.main");
    button.disabled = true;
    try {
      const response = await fetch("/doglog/room", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(what), signal: AbortSignal.timeout(30000) });
      const answer = await response.json().catch(() => ({}));
      if (response.status === 409 && answer.leaving) { this.warn(answer); return; }
      if (!response.ok) throw new Error(answer.error || `It was refused (${response.status}).`);
      this.touched = false;
      await this.ask();
      this.answer.textContent = sure ? "Saved. The films are leaving now." : "Saved. It holds for what is sent from now on.";
    } catch (problem) {
      this.answer.replaceChildren(make("p", { className: "problem" }, `Not saved: ${problem.message}`));
    } finally { button.disabled = false; }
  }

  warn({ leaving, only_there: onlyThere }) {
    const words = `The films of ${count(leaving, "recording")} would leave the cloud, the oldest first. ` +
      (onlyThere ? `${onlyThere === leaving ? "They are not" : `Those of ${onlyThere} are not`} on this computer any more, so they would be gone for good.` : "They stay on this computer.");
    this.answer.replaceChildren(make("p", { className: "problem" }, words), make("div", { className: "buttons", style: "margin-top: 10px" },
      make("button", { type: "button", className: "danger", onclick: () => this.save(true) }, "Let them leave"),
      make("button", { type: "button", onclick: () => { this.touched = false; this.draw(); } }, "Leave it as it was")));
  }

  tellHere() {
    const { here, more, connected } = this.told;
    if (!connected) { this.here.replaceChildren(); return; }
    if (!here.length) { this.here.replaceChildren(make("h3", {}, "Films only on this computer"), make("p", { className: "quiet" }, "None: every film is in the cloud too.")); return; }
    this.here.replaceChildren(make("h3", {}, "Films only on this computer"),
      make("ul", {}, ...here.map(recording => make("li", {}, `${new Date(recording.started).toLocaleString("en-GB", { dateStyle: "medium", timeStyle: "short" })}, ${recording.title || "Recording"}`, make("span", {}, recording.why)))),
      ...(more ? [make("p", { className: "quiet" }, `And ${more} older.`)] : []));
  }
}

const place = document.getElementById("doglog-room");
if (place) new Room(place);

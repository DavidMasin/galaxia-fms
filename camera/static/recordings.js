// The recorded matches: every camera's film side by side, kept together on one clock.
import { ask, clock, gaps, gapWords, make, minutes, noFilm, notice, send } from "/static/common.js";

const gigabytes = bytes => `${(bytes / 2 ** 30).toFixed(bytes < 10 * 2 ** 30 ? 1 : 0)} GB`;
const hours = seconds => seconds < 5400 ? `${Math.max(Math.round(seconds / 60), 0)} minutes` : `${Math.round(seconds / 3600)} hours`;
const automatic = recording => (recording.kind === "match" || recording.kind === "enable") && !recording.kept && !recording.going_on;
const sizeOf = recording => recording.cameras.reduce((sum, camera) => sum + camera.bytes, 0);

const time = at => clock(at).slice(0, 5);
const NEWEST = 200; // So many are asked for and shown until somebody wants more: there can be thousands.
const SHOWN = {
  all: ["All recordings", () => true],
  enable: ["Robot enabled", recording => recording.kind === "enable"],
  match: ["Matches and practice", recording => recording.kind === "match"],
  own: ["By hand, clips and kept", recording => recording.kept || recording.kind === "hand" || recording.kind === "clip"],
};
// What is told once about recording every enable, until somebody answers.
const TOLD_ONCE = {
  new_on: "Every time the robot is enabled is now recorded by itself. The people at the field have to know that they are filmed.",
  old_off: "Times when the robot is enabled are not recorded: this computer's settings are from when that was off unless somebody turned it on.",
  unreadable: "The settings of the recordings could not be read. Until somebody chooses, no enable of the robot is recorded and nothing is deleted.",
};

const KINDS = { phase: "phase", foul: "foul", score: "score", end: "phase" };

export class Recordings {
  constructor(place) {
    this.list = make("div", { className: "list" });
    this.room = make("div", { className: "room" });
    this.stage = make("div", { className: "player" });
    this.filter = make("select", { ariaLabel: "Which recordings", onchange: () => this.tell(this.last_told) },
      ...Object.entries(SHOWN).map(([value, [name]]) => make("option", { value }, name)));
    this.every = false; // Whether all are asked for.
    place.append(make("div", { className: "shelf" }, this.room, this.filter, this.list), this.stage);
    this.chosen = null;
    this.all = [];
    this.at = 0;
    this.playing = false;
    this.speed = 1;
    this.films = [];
    this.places = [];
    // This list is the short way. All of them, with pictures and search, are on a page of their own.
    const all = make("div", { className: "all" });
    this.list.replaceWith(all);
    all.append(make("a", { className: "button", href: "/recordings/library", title: "With pictures, search, and two to compare" }, "Open the recordings page"), this.list);
    this.hasGrid = fetch("/recordings/grid", { method: "HEAD" }).then(answer => answer.ok, () => false);
    setInterval(() => this.tick(), 100);
  }

  query() { return this.every ? "" : `?newest=${NEWEST}`; }

  shown(yes) {
    if (!yes) this.pause();
    else if (!this.chosen && this.all.length) this.open(this.all[0]);
  }

  tell(told) {
    const { recordings, problem, total = recordings.length } = told;
    this.all = recordings;
    this.last_told = told;
    const picked = recordings.filter(SHOWN[this.filter.value][1]);
    this.problem = problem;
    this.tellRoom(told);
    // Built again only when it changed, so that a click on it is not lost.
    const now = JSON.stringify([problem, this.chosen?.id, this.filter.value, total, picked.map(r => [r.id, r.match, r.going_on, r.going_on ? 0 : r.seconds, r.kept, r.run?.id, r.cameras.map(c => c.blur?.state)])]);
    if (now === this.told) return;
    this.told = now;
    this.list.replaceChildren(...(problem ? [make("p", {}, problem)] : []), ...picked.map(recording => {
      const names = [...new Set(recording.cameras.map(camera => camera.name))];
      const broken = recording.going_on ? [] : names.filter(name => gaps(recording, name).length || !recording.cameras.some(camera => camera.name === name && camera.file));
      const button = make("button", { onclick: () => this.open(recording) }, make("b", {}, (recording.kept ? "★ " : "") + ([recording.match, recording.run?.part, recording.run?.driver].filter(Boolean).join(", ") || "Recording")),
        make("small", {}, `${new Date(recording.started).toLocaleDateString()} ${recording.kind === "enable" ? clock(recording.started) : time(recording.started)}, ` +
          (recording.going_on ? "recording now" : recording.no_film ? "no film" : `${minutes(recording.seconds)}, ${names.length} ${names.length === 1 ? "camera" : "cameras"}`)),
        ...(broken.length ? [make("small", { className: "broken" }, `Not whole: ${broken.join(", ")}`)] : []),
        ...(recording.short ? [make("small", {}, "Enabled for less than a second")] : []),
        ...(recording.cut_off ? [make("small", { className: "broken" }, "The camera program was ended in the middle")] : []));
      button.classList.toggle("short", !!recording.short);
      button.setAttribute("aria-pressed", recording.id === this.chosen?.id);
      return button;
    }));
    if (total > recordings.length) this.list.append(make("button", { onclick: () => this.askForAll() }, make("b", {}, `Show ${total - recordings.length} older ones`)));
    if (!recordings.length && !problem) this.list.append(make("p", {}, "No recordings yet. Matches, practice and every time the robot is enabled are recorded by themselves; Record starts one by hand."));
    else if (!picked.length && !problem) this.list.append(make("p", {}, "None of these."));
    if (this.chosen && !recordings.some(r => r.id === this.chosen.id)) this.close();
  }

  // How full it is, what goes when, and the button to change that.
  tellRoom({ recordings, used_bytes: used, keep_bytes: most, kept_bytes: kept, room_seconds: room, choices, enables_problem: problem, enables_waits: waits, enables_ask: asks, touches, missed = [], evenings }) {
    if (!choices) return;
    const lines = [most ? `${gigabytes(used)} of ${gigabytes(most)} used. The oldest go first.` : `${gigabytes(used)} used. Nothing is deleted to make room.`];
    if (choices.keep_days) lines.push(`Nothing is kept longer than ${choices.keep_days} days, but what is marked ★, clips and recordings by hand.`);
    if (kept >= 5e7) lines.push(`${gigabytes(kept)} of it is never deleted by itself.`);
    if (room != null) lines.push(`The disk has room for about ${hours(room)} more.`);
    if (evenings) lines.push(evenings.fit < 1 ? "That is not enough for one evening like the last ones." :
      `That holds about ${Math.floor(evenings.fit)} ${evenings.fit < 2 ? "evening" : "evenings"} like the last ones, at ${gigabytes(evenings.bytes)} each.`);
    lines.push(choices.enables ? "Every time the robot is enabled is recorded." : "Matches and practice runs are recorded, and other times when the robot is enabled are not.");
    if (choices.enables && waits) lines.push(`Now: ${waits}`);
    if (touches) lines.push(`${touches === 1 ? "One enable" : touches + " enables"} of under a second today ${touches === 1 ? "is" : "are"} on no film.`);
    // Before driving somebody has to see it, so it has a colour of its own.
    const wrong = choices.enables && problem ? "The robot is not recorded when it is enabled. " + problem : "";
    const text = JSON.stringify([lines.join(" "), wrong, asks, missed]);
    if (this.room.dataset.text === text) return;
    this.room.dataset.text = text;
    const answer = enables => () => send("/recordings/choices", { enables }).catch(problem => notice("This was not saved: " + problem.message));
    this.room.replaceChildren(
      ...(TOLD_ONCE[asks] ? [make("p", {}, TOLD_ONCE[asks]), make("div", { className: "answers" },
        make("button", { className: "main", onclick: answer(true) }, asks === "new_on" ? "All right" : "Record them"),
        make("button", { onclick: answer(false) }, asks === "new_on" ? "Turn it off" : "Leave it off"))] : []),
      ...(wrong ? [make("p", { className: "problem" }, wrong)] : []),
      make("small", {}, lines.join(" ")),
      ...(missed.length ? [make("details", { open: this.room.querySelector("details")?.open || false },
        make("summary", {}, `${missed.length === 1 ? "One enable has" : missed.length + " enables have"} no film`),
        ...missed.map(({ started, seconds, why }) => make("p", {}, `${new Date(started).toLocaleDateString()} ${time(started)}, ${minutes(seconds)}: ${why}.`)))] : []),
      make("button", { onclick: () => this.choose(choices, most) }, "Change"));
  }

  async choose(choices, most) {
    // What would be deleted is among the oldest.
    const all = await fetch("/recordings.json").then(answer => answer.json()).then(told => told.recordings).catch(() => this.all);
    const enables = make("input", { type: "checkbox", name: "enables", checked: choices.enables });
    const gb = make("input", { type: "number", name: "gb", min: 0, max: 100000, step: 1, value: Math.round(most / 2 ** 30), required: true });
    const days = make("input", { type: "number", name: "days", min: 0, max: 3650, step: 1, value: choices.keep_days, required: true });
    const effect = make("p", { className: "problem" });
    // As the program does it (tooOld in choices.go).
    const look = () => {
      let used = all.reduce((sum, one) => sum + sizeOf(one), 0), count = 0;
      const may = all.filter(automatic).reverse().slice(0, -1), limit = Number(gb.value) * 2 ** 30;
      const old = one => Number(days.value) > 0 && Date.now() - new Date(one.started).getTime() - one.seconds * 1000 > Number(days.value) * 864e5;
      const go = one => { used -= sizeOf(one); count++; };
      may.filter(old).forEach(go);
      const rest = may.filter(one => !old(one)), enabled = one => one.kind === "enable";
      for (const one of [...rest.filter(enabled), ...rest.filter(one => !enabled(one))]) if (limit > 0 && used > limit) go(one);
      effect.textContent = count ? `This deletes ${count === 1 ? "one recording" : count + " recordings"} now. It cannot be undone.` : "";
    };
    gb.oninput = days.oninput = look;
    look();
    ask("Recordings", [
      make("label", { className: "tick" }, enables, "Record every time the robot is enabled, also without a match or practice"),
      make("p", {}, make("small", {}, "It ends 5 seconds after the robot is disabled. One that lasts longer than 20 minutes goes on in a new film. The people at the field have to know that they are filmed.")),
      make("label", {}, "Room for recordings, in GB (0: until the disk is nearly full, then nothing more is recorded)", gb),
      make("label", {}, "Days to keep them (0: no limit)", days),
      make("p", {}, make("small", {}, "The oldest are deleted first, and films of enables before those of matches and practice runs. When the disk has less than 10 GB free, films of enables from earlier days go too. What is marked with Keep, clips and recordings by hand always stay.")),
      effect,
    ], { check: () => send("/recordings/choices", { enables: enables.checked, keep_gb: Number(gb.value), keep_days: Number(days.value) }) });
  }

  // Asks for the older ones too, and says whether there are any that this does not know.
  askForAll() {
    const more = !this.every && (this.last_told?.total || 0) > this.all.length;
    this.every = this.every || more;
    return more;
  }

  openById(id) {
    const recording = this.all.find(r => r.id === id);
    if (recording) this.open(recording);
    return !!recording;
  }

  close() {
    this.pause();
    for (const { video } of this.films) { video.removeAttribute("src"); video.load(); }
    this.films = [];
    this.places = [];
    this.chosen = null;
    this.stage.replaceChildren();
  }

  open(recording) {
    this.close();
    if (recording.going_on) {
      this.stage.replaceChildren(make("p", {}, "This one is still being recorded. It can be played when it has ended."));
      return;
    }
    this.chosen = recording;
    this.at = 0;
    const films = make("div", { className: "films" }, ...(recording.no_film ? [make("p", {}, `No film: ${recording.no_film}.`)] : []));
    this.films = [];
    this.places = [];  // One for each camera. One that dropped and came back has several films, one after the other.
    for (const name of new Set(recording.cameras.map(camera => camera.name))) {
      const own = recording.cameras.filter(camera => camera.name === name), withFile = own.filter(camera => camera.file);
      const gap = make("p", { className: "gap" });
      const label = make("figcaption", {}, name), figure = make("figure", {}, gap), its = [];
      withFile.forEach(({ file, starts_at = 0, seconds }, i) => {
        const video = make("video", { muted: true, playsInline: true, preload: "auto", src: new URL(file, location.origin + "/").href });
        its.push({ video, starts: starts_at, seconds });
        figure.append(video);
        label.append(" ", make("a", {
          href: video.src, download: `${recording.match || "Recording"} ${name}${i ? " " + (i + 1) : ""}.mp4`,
          onclick: event => event.stopPropagation(),
        }, withFile.length > 1 ? `Save film ${i + 1}` : "Save film"));
      });
      const blurs = withFile.map(camera => camera.blur).filter(Boolean), bare = blurs.find(blur => blur.state !== "ready");
      if (blurs.length) label.append(" ", make("small", { title: bare?.why || "" }, bare ? { waiting: "Not blurred yet", problem: "Could not be blurred" }[bare.state] || "Not blurred" : "Blurred"));
      figure.append(label);
      figure.onclick = () => {
        const alone = films.dataset.alone !== name;
        films.dataset.alone = alone ? name : "";
        for (const other of films.children) other.hidden = alone && other !== figure;
        columns();
      };
      films.append(figure);
      this.films.push(...its);
      this.places.push({ gap, its, name });
    }
    const columns = () => {
      const shown = [...films.children].filter(figure => !figure.hidden).length;
      films.style.gridTemplateColumns = `repeat(${Math.ceil(Math.sqrt(shown)) || 1}, minmax(0, 1fr))`;
    };
    columns();
    this.button = make("button", { className: "main", title: "Play or pause (K)", onclick: () => this.toggle() }, "Play");
    this.slider = make("input", { type: "range", min: 0, max: recording.seconds, step: 0.05, value: 0, ariaLabel: "Time in the recording",
                                  oninput: () => this.seek(Number(this.slider.value)) });
    this.time = make("span", {}, "");
    const speed = make("select", { ariaLabel: "Speed", onchange: () => { this.speed = Number(speed.value); this.settle(); } },
      ...[0.25, 0.5, 1, 2].map(x => make("option", { value: x, selected: x === 1 }, `${x}×`)));
    this.speed = 1;
    const replay = make("a", { className: "button", href: "/recordings/review?id=" + encodeURIComponent(recording.id),
      title: "The film and what the robot said on one time line, beside another run, and clips of it" }, "Replay with data");
    const keep = make("button", { className: "quiet", title: "A kept recording is never deleted by itself", onclick: async () => {
      try {
        await send(`/recordings/${encodeURIComponent(recording.id)}/keep`, { kept: !recording.kept });
        recording.kept = !recording.kept;
        keep.textContent = recording.kept ? "★ Kept" : "Keep";
      } catch (problem) { notice("This was not saved: " + problem.message); }
    } }, recording.kept ? "★ Kept" : "Keep");
    keep.hidden = recording.kind === "clip" || recording.kind === "hand"; // These stay anyway.
    // By what is chosen today: for films from before, and after a change.
    const blur = make("button", { className: "quiet", title: "Blurs its films by what is chosen now on the Blur page, or shows them whole where nothing is", onclick: async () => {
      try {
        await send(`/recordings/${encodeURIComponent(recording.id)}/blur`);
        notice("It is blurred by today's choices as soon as this computer has time.");
      } catch (problem) { notice(problem.message); }
    } }, "Blur as chosen now");
    blur.hidden = !recording.cameras.some(camera => camera.blur);
    const remove = make("button", { className: "quiet", onclick: () => ask(`Delete ${recording.match || "this recording"}?`,
      [make("p", {}, "Its films are deleted from this computer. This cannot be undone." +
        (this.last_told?.doglog?.connected ? " Its films and their pictures are also taken out of DogLog and the team's storage." : ""))],
      { yes: "Delete", danger: true, check: () => send(`/recordings/${encodeURIComponent(recording.id)}/delete`) }) }, "Delete");
    this.stage.replaceChildren(
      make("div", { className: "top" }, make("h2", {}, recording.match || "Recording"), replay, blur, keep, remove), films,
      make("div", { className: "controls" }, this.button, this.slider, this.time, speed),
      make("div", { className: "marks" }, ...this.places.flatMap(({ name }) => gaps(recording, name).map(gap =>
        make("button", { className: "broken", onclick: () => this.seek(Math.max(gap[0] - 2, 0)) }, `${name}: ${gapWords(recording, gap)}`))),
      ...(recording.marks || []).map(({ at, kind, text }) =>
        // A little before it, to see how it came to it.
        make("button", { className: KINDS[kind] || "", onclick: () => this.seek(Math.max(at - (kind === "phase" ? 0 : 2), 0)) }, `${minutes(at)} ${text}`))));
    const grid = make("a", { className: "button", href: "/recordings/grid?id=" + encodeURIComponent(recording.id), hidden: true,
      title: "Every camera at once, on one time line" }, "All cameras");
    this.stage.querySelector(".top h2").after(grid);
    this.hasGrid.then(has => { grid.hidden = !has || !this.places.length; });
    this.told = null;
    // The cameras' films can begin later than the recording, each at its first whole picture: begin where all have one. A
    // camera that joined much later does not hold up the others.
    const firsts = this.places.filter(({ its }) => its.length).map(({ its }) => Math.min(...its.map(film => film.starts)));
    const soon = Math.min(...firsts) + 3;
    this.begins = Math.max(0, ...firsts.filter(starts => starts <= soon));
    this.seek(this.begins);
  }

  toggle() {
    if (this.playing) return this.pause();
    if (!this.chosen) return;
    if (this.at >= this.chosen.seconds - 0.05) this.seek(this.begins);
    this.playing = true;
    this.last = performance.now();
    this.button.textContent = "Pause";
    this.settle();
  }

  pause() {
    this.playing = false;
    if (this.button) this.button.textContent = "Play";
    for (const { video } of this.films) video.pause();
  }

  seek(at) {
    this.at = Math.min(Math.max(at, 0), this.chosen.seconds);
    this.last = performance.now();
    for (const { video, starts } of this.films) video.currentTime = Math.max(this.at - starts, 0);
    this.settle();
  }

  tick() {
    if (!this.playing) return;
    const now = performance.now();
    // Where one film has to load, all wait for it.
    if (!this.films.some(film => this.covers(film) && !film.video.ended && !film.video.error && film.video.readyState < 3)) {
      this.at = Math.min(this.at + (now - this.last) / 1000 * this.speed, this.chosen.seconds);
    }
    this.last = now;
    if (this.at >= this.chosen.seconds) this.pause();
    this.settle();
  }

  // Whether a film has something to show now.
  covers({ video, starts, seconds }) {
    return this.at >= starts && this.at <= starts + (video.duration || seconds || Infinity) && !video.error;
  }

  // Brings every film to the clock: its speed, whether it runs, and its place when it has drifted.
  settle() {
    for (const { gap, its, name } of this.places) {
      gap.hidden = its.some(film => this.covers(film));
      if (!gap.hidden) gap.textContent = noFilm(this.chosen, name, this.at);
    }
    for (const film of this.films) {
      const { video, starts } = film, mine = this.at - starts, over = !this.covers(film);
      video.style.visibility = over ? "hidden" : "";
      video.playbackRate = this.speed;
      if (!over && !video.seeking && Math.abs(video.currentTime - mine) > (this.playing ? 0.25 : 0.04)) video.currentTime = mine;
      if (this.playing && !over) { if (video.paused) video.play().catch(() => {}); } else if (!video.paused) video.pause();
    }
    if (!this.slider) return;
    this.slider.value = this.at;
    this.time.textContent = `${minutes(this.at)} of ${minutes(this.chosen.seconds)}`;
  }

  key(event) {
    if (!this.chosen || event.target.matches("select")) return false;
    // Not the space bar: the Driver Station hears it from every window, and stops an enabled robot.
    if (event.key.toLowerCase() === "k") this.toggle();
    else if (event.key === "ArrowLeft") this.seek(this.at - 1);
    else if (event.key === "ArrowRight") this.seek(this.at + 1);
    else return false;
    return true;
  }
}

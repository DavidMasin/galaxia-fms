// The recorded matches: every camera's film side by side, kept together on one clock.
import { ask, clock, gaps, gapWords, make, minutes, noFilm, notice, send } from "/static/common.js";

const KINDS = { phase: "phase", foul: "foul", score: "score", end: "phase" };

export class Recordings {
  constructor(place) {
    this.list = make("div", { className: "list" });
    this.stage = make("div", { className: "player" });
    place.append(this.list, this.stage);
    this.chosen = null;
    this.all = [];
    this.at = 0;
    this.playing = false;
    this.speed = 1;
    this.films = [];
    this.places = [];
    setInterval(() => this.tick(), 100);
  }

  shown(yes) {
    if (!yes) this.pause();
    else if (!this.chosen && this.all.length) this.open(this.all[0]);
  }

  tell({ recordings, problem }) {
    this.all = recordings;
    this.problem = problem;
    // Built again only when it changed, so that a click on it is not lost.
    const now = JSON.stringify([problem, this.chosen?.id, recordings.map(r => [r.id, r.match, r.going_on, r.going_on ? 0 : r.seconds])]);
    if (now === this.told) return;
    this.told = now;
    this.list.replaceChildren(...(problem ? [make("p", {}, problem)] : []), ...recordings.map(recording => {
      const names = [...new Set(recording.cameras.map(camera => camera.name))];
      const broken = recording.going_on ? [] : names.filter(name => gaps(recording, name).length || !recording.cameras.some(camera => camera.name === name && camera.file));
      const button = make("button", { onclick: () => this.open(recording) }, make("b", {}, recording.match || "Recording"),
        make("small", {}, `${new Date(recording.started).toLocaleDateString()} ${clock(recording.started).slice(0, 5)}, ` +
          (recording.going_on ? "recording now" : `${minutes(recording.seconds)}, ${names.length} ${names.length === 1 ? "camera" : "cameras"}`)),
        ...(broken.length ? [make("small", { className: "broken" }, `Not whole: ${broken.join(", ")}`)] : []));
      button.setAttribute("aria-pressed", recording.id === this.chosen?.id);
      return button;
    }));
    if (!recordings.length && !problem) this.list.append(make("p", {}, "No recordings yet. Matches are recorded by themselves; Record starts one by hand."));
    if (this.chosen && !recordings.some(r => r.id === this.chosen.id)) this.close();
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
    const films = make("div", { className: "films" });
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
    this.button = make("button", { className: "main", onclick: () => this.toggle() }, "Play");
    this.slider = make("input", { type: "range", min: 0, max: recording.seconds, step: 0.05, value: 0, ariaLabel: "Time in the recording",
                                  oninput: () => this.seek(Number(this.slider.value)) });
    this.time = make("span", {}, "");
    const speed = make("select", { ariaLabel: "Speed", onchange: () => { this.speed = Number(speed.value); this.settle(); } },
      ...[0.25, 0.5, 1, 2].map(x => make("option", { value: x, selected: x === 1 }, `${x}×`)));
    this.speed = 1;
    const remove = make("button", { className: "quiet", onclick: () => ask(`Delete ${recording.match || "this recording"}?`,
      [make("p", {}, "Its films are deleted from this computer. This cannot be undone.")],
      { yes: "Delete", danger: true, check: () => send(`/recordings/${encodeURIComponent(recording.id)}/delete`) }) }, "Delete");
    this.stage.replaceChildren(
      make("div", { className: "top" }, make("h2", {}, recording.match || "Recording"), remove), films,
      make("div", { className: "controls" }, this.button, this.slider, this.time, speed),
      make("div", { className: "marks" }, ...this.places.flatMap(({ name }) => gaps(recording, name).map(gap =>
        make("button", { className: "broken", onclick: () => this.seek(Math.max(gap[0] - 2, 0)) }, `${name}: ${gapWords(recording, gap)}`))),
      ...(recording.marks || []).map(({ at, kind, text }) =>
        // A little before it, to see how it came to it.
        make("button", { className: KINDS[kind] || "", onclick: () => this.seek(Math.max(at - (kind === "phase" ? 0 : 2), 0)) }, `${minutes(at)} ${text}`))));
    this.told = null;
    // The cameras' films can begin later than the recording, as in a clip from just after a camera's start.
    this.seek(Math.max(this.films.length ? Math.min(...this.films.map(film => film.starts)) : 0, 0) || 0);
  }

  toggle() {
    if (this.playing) return this.pause();
    if (!this.chosen) return;
    if (this.at >= this.chosen.seconds - 0.05) this.seek(0);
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
    if (event.key === " " && !event.target.matches("button")) this.toggle();
    else if (event.key === "ArrowLeft") this.seek(this.at - 1);
    else if (event.key === "ArrowRight") this.seek(this.at + 1);
    else return false;
    return true;
  }
}

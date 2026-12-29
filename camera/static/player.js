// Player plays one camera in an element: its live video, or its pictures, one a second, whenever there is no video.
// FilmClock plays several films together on one clock, and tapeFilm gets a camera's last minute as such a film.

const wait = ms => new Promise(done => setTimeout(done, ms));

// The video's exact kind stands in its start: four bytes after the name "avcC".
function codecOf(start) {
  for (let i = 0; i + 8 < start.length; i++) {
    if (start[i] === 0x61 && start[i + 1] === 0x76 && start[i + 2] === 0x63 && start[i + 3] === 0x43) {
      return "avc1." + [5, 6, 7].map(k => start[i + k].toString(16).padStart(2, "0")).join("");
    }
  }
  return "avc1.42E01F";
}

export class Player {
  // The element gets a video and a picture in it. onshow(what) hears "video", "picture" or "nothing".
  constructor(place, name, { onshow = () => {} } = {}) {
    this.name = name;
    this.onshow = onshow;
    this.video = document.createElement("video");
    this.video.muted = true;
    this.video.playsInline = true;
    this.image = document.createElement("img");
    this.image.alt = "";
    this.video.hidden = this.image.hidden = true;
    place.append(this.video, this.image);
    this.hasVideo = true;  // false saves asking for it.
    this.showing = "nothing";
    this.rate = 0;
    this.run = 0;
  }

  start() {
    if (this.running) return;
    this.running = true;
    this.count();
    this.loop(++this.run);
  }

  stop() {
    this.running = false;
    this.stopCounting?.();
    this.run++;
    this.socket?.close();
    this.show("nothing");
  }

  // What is on the screen now, to draw or save.
  get media() {
    return this.showing === "video" ? this.video : this.showing === "picture" ? this.image : null;
  }

  show(what) {
    if (what === this.showing) return;
    this.showing = what;
    this.video.hidden = what !== "video";
    this.image.hidden = what !== "picture";
    this.onshow(what);
  }

  count() {
    if (!this.video.requestVideoFrameCallback) return;
    let frames = 0, since = performance.now(), asked;
    const next = () => {
      frames++;
      asked = this.video.requestVideoFrameCallback(next);
    };
    next();
    const timer = setInterval(() => {
      const now = performance.now();
      this.rate = Math.round(frames * 1000 / (now - since));
      frames = 0;
      since = now;
    }, 2000);
    // A timer that goes on would keep the player of a removed camera forever.
    this.stopCounting = () => {
      clearInterval(timer);
      this.video.cancelVideoFrameCallback(asked);
      this.rate = 0;
    };
  }

  async loop(run) {
    while (run === this.run) {
      try {
        if (this.hasVideo) await this.playVideo(run);
      } catch { }
      if (run !== this.run) return;
      await this.loadPicture(run);
      await wait(1000);
    }
  }

  async loadPicture(run) {
    const next = new Image();
    next.src = `/picture/${encodeURIComponent(this.name)}?${Date.now()}`;
    try {
      await next.decode();
    } catch {
      if (run === this.run) this.show("nothing");
      return;
    }
    if (run !== this.run) return;
    this.image.src = next.src;
    await this.image.decode().catch(() => {});
    if (run === this.run) this.show("picture");
  }

  async playVideo(run) {
    const video = this.video, source = new MediaSource(), address = URL.createObjectURL(source);
    const socket = this.socket = new WebSocket(`ws://${location.host}/live/${encodeURIComponent(this.name)}`);
    socket.binaryType = "arraybuffer";
    const pieces = [];
    let wake = () => {}, ended = false;
    const end = () => { ended = true; wake(); };
    socket.onmessage = event => { pieces.push(new Uint8Array(event.data)); wake(); };
    socket.onclose = socket.onerror = video.onerror = end;
    // A connection can stay open with nothing coming through it.
    const next = async () => {
      if (!pieces.length && !ended) {
        await Promise.race([new Promise(done => { wake = done; }), wait(6000)]);
      }
      return ended || run !== this.run ? undefined : pieces.shift();
    };
    try {
      let piece = await next();
      if (!piece) return;
      const opened = new Promise(done => source.addEventListener("sourceopen", done, { once: true }));
      video.src = address;
      await Promise.race([opened, wait(5000)]);
      const buffer = source.addSourceBuffer(`video/mp4; codecs="${codecOf(piece)}"`);
      const done = () => new Promise(resolve => {
        if (!buffer.updating) return resolve();
        buffer.addEventListener("updateend", resolve, { once: true });
      });
      while (piece) {
        buffer.appendBuffer(piece);
        await done();
        if (buffer.buffered.length) {
          const from = buffer.buffered.start(0), to = buffer.buffered.end(buffer.buffered.length - 1);
          const behind = to - video.currentTime;
          // Stay close to now: a view of the field, not a film to see all of. A little behind is caught up by playing
          // faster, which nobody sees, where a jump would.
          if (video.currentTime < from || behind > 1.5 || behind < 0) video.currentTime = Math.max(from, to - 0.15);
          video.playbackRate = behind > 0.35 ? 1.1 : 1;
          if (video.paused) video.play().catch(() => {});
          if (video.readyState >= 2) this.show("video");
          if (to - from > 20) {
            buffer.remove(0, to - 10);
            await done();
          }
        }
        piece = await next();
      }
    } finally {
      socket.close();
      video.removeAttribute("src");
      video.load();
      URL.revokeObjectURL(address);
    }
  }
}

// How a FilmClock keeps its films together, in seconds.
const TICK = 0.05;
const JUMP = 0.3;         // Further off than this a film jumps to its place; nearer it runs faster or slower.
const NEAR = 0.003;       // Nearer than this it is where it belongs.
const HURRY = 0.2;        // The most that a film runs faster or slower, as a share of the speed.
const PATIENCE = 3;       // So long all wait for a film that has to load. Then they go on without it.

// Films on one clock. A film is { video, starts, first, last, wanted }: it shows from first to last, in its own seconds,
// and its second 0 is at starts on the clock. Each video runs by itself in a browser, a little faster or slower than the
// others, and stops when it has to load. So the clock is the page's own, and every film is held to it.
export class FilmClock {
  // ontick(at) hears where the clock is, about twenty times a second while it runs; onend that it came to its end.
  constructor({ ontick = () => {}, onend = () => {} } = {}) {
    Object.assign(this, { ontick, onend, films: [], from: 0, to: 0, base: 0, since: 0, speed: 1, playing: false, held: false });
    this.timer = setInterval(() => this.tick(), TICK * 1000);
  }

  // Other films, and the clock's first and last moment. Films that are not among the new ones let go of theirs.
  load(films, from, to, at = from) {
    this.pause();
    for (const film of this.films) if (!films.includes(film)) release(film);
    this.films = films;
    [this.from, this.to] = [from, to];
    for (const film of films) this.count(film);
    this.seek(at);
  }

  get at() {
    const gone = this.playing && !this.held ? (performance.now() - this.since) / 1000 * this.speed : 0;
    return Math.min(this.base + gone, this.to);
  }

  // Goes on from a moment, with everything that is counted from it.
  mark(at) {
    this.base = at;
    this.since = performance.now();
  }

  seek(at) {
    this.mark(Math.min(Math.max(at, this.from), this.to));
    for (const film of this.films) Object.assign(film, { slow: false, waits: 0, asked: null });
    this.tick();
  }

  play() {
    if (this.playing) return;
    if (this.base >= this.to - 0.02) this.seek(this.from);
    this.playing = true;
    this.mark(this.base);
    this.tick();
  }

  pause() {
    this.mark(this.at);
    this.playing = this.held = false;
    for (const film of this.films) film.asked = null;
    this.tick();
  }

  run(speed) {
    this.mark(this.at);
    this.speed = speed;
    this.tick();
  }

  // One picture on or back, by the pictures of one film. It goes to the middle of a picture's time, as a moment between
  // two pictures can show either.
  step(count, film) {
    this.pause();
    const picture = film?.picture || 1 / 30;
    const settled = film && covers(film, this.base) && !film.video.seeking && film.shown != null &&
      Math.abs(film.shown + film.starts - this.base) < 2 * picture;
    this.seek(settled ? film.starts + film.shown + (count + 0.5) * picture : this.base + count * picture);
  }

  // Learns which picture of a film is on the screen, and for how long each one is.
  count(film) {
    const { video } = film;
    if (film.counts || !video.requestVideoFrameCallback) return;
    film.counts = true;
    let before = null;
    const next = (_, { mediaTime, presentedFrames }) => {
      const gone = before && presentedFrames === before.presentedFrames + 1 ? mediaTime - before.mediaTime : 0;
      if (gone > 0.004 && gone < 0.2 && !(gone > film.picture)) film.picture = gone;
      before = { mediaTime, presentedFrames };
      film.shown = mediaTime;
      video.requestVideoFrameCallback(next);
    };
    video.requestVideoFrameCallback(next);
  }

  tick() {
    const time = performance.now();
    if (this.playing) {
      // One that takes very long is left behind, and one that jumps to catch up is no reason for the others to stop.
      let hold = false;
      for (const film of this.films) {
        const waiting = film.wanted !== false && covers(film, this.at) && !film.video.ended && !film.jumps && !ready(film);
        film.waits = waiting ? film.waits || time : 0;
        if (waiting && time - film.waits > PATIENCE * 1000) film.slow = true;
        hold ||= waiting && !film.slow;
      }
      if (hold !== this.held) {
        this.mark(this.at);
        this.held = hold;
      }
    }
    const runs = this.playing && !this.held;
    for (const film of this.films) this.settle(film, runs);
    this.ontick(this.at);
    if (runs && this.at >= this.to) {
      this.pause();
      this.onend();
    }
  }

  // Brings a film to the clock.
  settle(film, runs) {
    const { video, starts } = film, at = this.at, shows = film.wanted !== false && covers(film, at);
    if (ready(film)) film.jumps = false;
    if (!shows) {
      if (!video.paused) video.pause();
      return;
    }
    const place = at - starts, off = video.currentTime - place;
    if (!runs) {
      if (!video.paused) video.pause();
      // The end is not a picture. asked: some films cannot go exactly where they were sent, and are not sent again.
      const wanted = Math.min(place, film.last - 0.001);
      if (!video.seeking && film.asked !== wanted && Math.abs(video.currentTime - wanted) > 0.001) {
        film.asked = wanted;
        video.currentTime = wanted;
      }
      return;
    }
    if (video.paused && !video.ended) video.play().catch(() => {});
    if (video.seeking) return;
    if (Math.abs(off) > JUMP * Math.max(this.speed, 0.4)) {
      film.jumps = true;
      video.currentTime = Math.min(place, film.last - 0.001);
      return;
    }
    // Gone in about half a second, which nobody sees, where a jump would be seen.
    const change = Math.abs(off) < NEAR ? 0 : Math.min(Math.max(-2 * off, -HURRY * this.speed), HURRY * this.speed);
    const rate = Math.max(Math.round((this.speed + change) * 1000) / 1000, 0.0625);
    if (video.playbackRate !== rate) video.playbackRate = rate;
  }
}

const ready = ({ video }) => video.readyState >= 3 && !video.seeking;

// Whether a film has a picture at a moment of the clock.
export function covers({ video, starts, first = 0, last }, at) {
  return !video.error && at - starts >= first && at - starts < last;
}

function release(film) {
  film.close?.();
  film.video.removeAttribute("src");
  film.video.load();
}

// The last minute of a camera, as the recorder keeps it in its memory. zero is where the clock's 0 is, in milliseconds
// since 1970. Throws when there is nothing.
export async function tapeFilm(name, zero, seconds = 60) {
  const response = await fetch(`/recordings/grid/tape/${encodeURIComponent(name)}?seconds=${seconds}`, { signal: AbortSignal.timeout(15000) });
  if (!response.ok) throw new Error((await response.text()).trim());
  const data = new Uint8Array(await response.arrayBuffer()), starts = (Number(response.headers.get("X-Video-Zero")) - zero) / 1000;
  const video = document.createElement("video"), source = new MediaSource(), address = URL.createObjectURL(source);
  video.muted = video.playsInline = true;
  const opened = new Promise(done => source.addEventListener("sourceopen", done, { once: true }));
  video.src = address;
  await opened;
  URL.revokeObjectURL(address);
  const buffer = source.addSourceBuffer(`video/mp4; codecs="${codecOf(data.subarray(0, 65536))}"`);
  for (let from = 0; from < data.length; from += 1 << 22) {
    const added = new Promise((done, failed) => { buffer.onupdateend = done; buffer.onerror = () => failed(new Error("the video could not be read")); });
    buffer.appendBuffer(data.subarray(from, from + (1 << 22)));
    await added;
  }
  if (!buffer.buffered.length) throw new Error("nothing came from this camera in that time");
  source.endOfStream();
  return { video, starts, first: buffer.buffered.start(0), last: buffer.buffered.end(buffer.buffered.length - 1) };
}

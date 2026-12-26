// Plays one camera in an element: its live video, or its pictures, one a second, whenever there is no video.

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

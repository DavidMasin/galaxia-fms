// The live map: the drawn field, the cameras and what they look at, the people and the robot.
import { $, kept } from "/static/common.js";

const COLOURS = { robot: "#ff7a3c", person: "#ffe45c", leader: "#8fe3a4", water: "#0f3d4c", doubt: "#ffb020" };

// The turn and shift from the cameras' measured places to the drawing, by the cameras that are in both.
export function fitToDrawing(cameras, field) {
  const on = field ? cameras.filter(x => field.cameras[x.name]) : [];
  if (on.length < 2) return null;
  const q = on.map(x => x.place), p = on.map(x => [field.cameras[x.name].x, field.cameras[x.name].y]);
  const mean = list => [0, 1].map(k => list.reduce((sum, a) => sum + a[k], 0) / list.length);
  const a = mean(q), b = mean(p);
  let cos = 0, sin = 0;
  q.forEach((m, i) => {
    const u = [m[0] - a[0], m[1] - a[1]], v = [p[i][0] - b[0], p[i][1] - b[1]];
    cos += u[0] * v[0] + u[1] * v[1];
    sin += u[0] * v[1] - u[1] * v[0];
  });
  const turn = Math.atan2(sin, cos), C = Math.cos(turn), S = Math.sin(turn);
  return { turn, put: m => [b[0] + (m[0] - a[0]) * C - (m[1] - a[1]) * S, b[1] + (m[0] - a[0]) * S + (m[1] - a[1]) * C] };
}

export function inside([x, y], corners) {
  let yes = false;
  for (let i = 0, j = corners.length - 1; i < corners.length; j = i++) {
    const a = corners[i], b = corners[j];
    if ((a.y > y) !== (b.y > y) && x < (b.x - a.x) * (y - a.y) / (b.y - a.y) + a.x) yes = !yes;
  }
  return yes;
}

export class FieldMap {
  constructor(canvas, onpick) {
    this.canvas = canvas;
    this.field = kept.get("drawing", null);  // Kept, so that the map is there without the follow program too.
    this.status = null;
    this.live = {};  // Camera -> whether its pictures come, as the receiver says.
    this.labels = {};
    this.doubt = {};  // Camera -> whether it may have been moved, so that it is not where the map has it.
    this.dots = new Map();  // Person's number -> where the dot is, where it goes, when they were last seen, the way.
    this.robot = null;
    this.places = [];  // Of the cameras on the screen, to click.
    canvas.onclick = event => {
      const near = this.places.find(p => Math.hypot(p.x - event.offsetX, p.y - event.offsetY) < 24);
      if (near) onpick(near.name);
    };
    canvas.onmousemove = event => {
      const near = this.places.some(p => Math.hypot(p.x - event.offsetX, p.y - event.offsetY) < 24);
      canvas.style.cursor = near ? "pointer" : "";
    };
    const draw = () => { requestAnimationFrame(draw); this.draw(); };
    draw();
  }

  setField(field) {
    this.field = field;
    this.dots.clear();
    kept.set("drawing", field);
  }

  // What the follow program says, now or as it was at some moment that is looked back at. null when it is not running.
  tell(status, jump = false) {
    const now = performance.now();
    this.status = status;
    if (jump) this.dots.clear();
    if (!status) { this.robot = null; return; }
    this.fit = fitToDrawing(status.cameras, this.field) || { turn: 0, put: m => [m[0], m[1]], loose: true };
    for (const person of status.people) {
      const to = this.fit.put(person.place), old = this.dots.get(person.number);
      if (old) Object.assign(old, { to, seen: now, leader: person.leader });
      else this.dots.set(person.number, { at: to, to, seen: now, drawn: now, leader: person.leader, way: [] });
    }
    if (status.robot) {
      const [x, y] = this.fit.put(status.robot), turn = status.robot[2] + this.fit.turn;
      if (!this.robot || jump) this.robot = { x, y, turn };
      this.robot.to = { x, y, turn };
    } else this.robot = null;
  }

  says(followRuns) {
    if (!followRuns) return "People are shown when the follow program runs";
    const cameras = this.status?.cameras || [];
    if (!cameras.some(x => x.live)) return "The follow program gets no video";
    if (!this.dots.size) return "Nobody in view";
    const on = this.field && !this.fit.loose ? [...this.dots.values()].filter(d => inside(d.to, this.field.perimeter)).length : null;
    if (on === null) return this.dots.size === 1 ? "1 person" : `${this.dots.size} people`;
    const off = this.dots.size - on;
    return `${on} on the field` + (off ? `, ${off} beside it` : "");
  }

  draw() {
    const { canvas, field, status } = this, W = canvas.clientWidth, H = canvas.clientHeight, now = performance.now();
    if (!W || !H) return;
    const c = canvas.getContext("2d"), ratio = devicePixelRatio || 1;
    if (canvas.width !== Math.round(W * ratio) || canvas.height !== Math.round(H * ratio)) {
      canvas.width = Math.round(W * ratio);
      canvas.height = Math.round(H * ratio);
    }
    c.setTransform(ratio, 0, 0, ratio, 0, 0);
    c.clearRect(0, 0, W, H);

    // Which cameras, and where: as drawn, or as measured when there is no drawing that fits.
    const fit = status && this.fit, drawn = field && !(fit && fit.loose);
    const measured = Object.fromEntries((status?.cameras || []).map(x => [x.name, x]));
    const cameras = [];
    if (drawn) for (const [name, p] of Object.entries(field.cameras)) cameras.push({ name, x: p.x, y: p.y });
    for (const x of Object.values(measured)) {
      if (cameras.some(k => k.name === x.name)) continue;
      const [px, py] = fit.put(x.place);
      cameras.push({ name: x.name, x: px, y: py });
    }
    const spots = [...(drawn ? field.perimeter : []), ...cameras];
    if (!drawn) for (const p of status?.area || []) spots.push({ x: p[0], y: p[1] });
    this.places = [];
    if (!spots.length) return;
    const xs = spots.map(p => p.x), ys = spots.map(p => p.y);
    const left = Math.min(...xs), right = Math.max(...xs), low = Math.min(...ys), high = Math.max(...ys);
    const k = Math.min((W - Math.min(90, W * .25)) / Math.max(right - left, 3), (H - Math.min(120, H * .35)) / Math.max(high - low, 3));
    const X = x => W / 2 + (x - (left + right) / 2) * k, Y = y => H / 2 + 8 - (y - (low + high) / 2) * k;
    const words = (text, x, y, size = 13) => {
      c.font = `500 ${size}px Rubik, "Segoe UI", system-ui, sans-serif`;
      c.textAlign = "center";
      const half = c.measureText(text).width / 2 + 6;
      x = Math.min(Math.max(x, half), W - half);
      c.lineWidth = 4; c.lineJoin = "round"; c.strokeStyle = COLOURS.water; c.strokeText(text, x, y);
      c.fillStyle = "#fff"; c.fillText(text, x, y);
    };
    const shape = points => { c.beginPath(); points.forEach(([x, y]) => c.lineTo(X(x), Y(y))); c.closePath(); };

    // A line every metre.
    c.beginPath();
    for (let x = Math.ceil((left + right) / 2 - W / 2 / k); x < (left + right) / 2 + W / 2 / k; x++) { c.moveTo(X(x), 0); c.lineTo(X(x), H); }
    for (let y = Math.ceil((low + high) / 2 - H / k); y < (low + high) / 2 + H / k; y++) { c.moveTo(0, Y(y)); c.lineTo(W, Y(y)); }
    c.lineWidth = 1; c.strokeStyle = "rgba(255,255,255,.12)"; c.stroke();
    if (drawn) {
      shape(field.perimeter.map(p => [p.x, p.y]));
      c.fillStyle = "rgba(255,255,255,.12)"; c.fill();
      c.lineWidth = 4; c.lineJoin = "round"; c.strokeStyle = "#fff"; c.stroke();
    }
    if (status?.area) {
      shape(status.area.map(fit.put));
      c.setLineDash([8, 6]); c.lineWidth = 2; c.strokeStyle = "#9fd3e4"; c.stroke(); c.setLineDash([]);
    }
    for (const camera of cameras) {
      const x = X(camera.x), y = Y(camera.y), live = this.live[camera.name], doubt = this.doubt[camera.name];
      const { heading, fov } = measured[camera.name] || {};
      if (live && heading !== undefined) {
        const turn = -(heading + fit.turn), far = 5 * k, glow = c.createRadialGradient(x, y, 0, x, y, far);
        glow.addColorStop(0, doubt ? "rgba(255,176,32,.4)" : "rgba(255,255,255,.3)");
        glow.addColorStop(1, doubt ? "rgba(255,176,32,0)" : "rgba(255,255,255,0)");
        c.beginPath(); c.moveTo(x, y); c.arc(x, y, far, turn - fov / 2, turn + fov / 2); c.closePath();
        c.fillStyle = glow; c.fill();
      }
      c.beginPath(); c.arc(x, y, 8, 0, 7);
      c.fillStyle = live ? "#fff" : "#80939c"; c.fill();
      c.lineWidth = 2; c.strokeStyle = "#0b1013"; c.stroke();
      if (doubt) { c.beginPath(); c.arc(x, y, 14, 0, 7); c.lineWidth = 4; c.strokeStyle = COLOURS.doubt; c.stroke(); }
      words((this.labels[camera.name] || camera.name) + (live ? "" : " (off)") + (doubt ? ": moved?" : ""), x, y + (doubt ? 32 : 26));
      this.places.push({ name: camera.name, x, y });
    }
    for (const [x, y, width] of status?.things || []) {
      const [px, py] = fit.put([x, y]);
      c.beginPath(); c.arc(X(px), Y(py), Math.max(width / 2 * k, 3), 0, 7);
      c.fillStyle = "rgba(11,16,19,.75)"; c.fill(); c.lineWidth = 1.5; c.strokeStyle = "#9fd3e4"; c.stroke();
    }
    if (status?.goal) {
      const [px, py] = fit.put(status.goal);
      for (const r of [5, 13]) { c.beginPath(); c.arc(X(px), Y(py), r, 0, 7); c.lineWidth = 3; c.strokeStyle = COLOURS.leader; c.stroke(); }
    }
    const step = 1 - Math.exp(-(now - (this.drawnAt || now)) / 60);
    this.drawnAt = now;
    if (this.robot) {
      const r = this.robot, bend = Math.atan2(Math.sin(r.to.turn - r.turn), Math.cos(r.to.turn - r.turn));
      r.x += (r.to.x - r.x) * step; r.y += (r.to.y - r.y) * step; r.turn += bend * step;
      const half = Math.max(.38 * k, 9);
      c.save(); c.translate(X(r.x), Y(r.y)); c.rotate(-r.turn);
      c.fillStyle = COLOURS.robot; c.fillRect(-half, -half, half * 2, half * 2);
      c.beginPath(); c.moveTo(half * .75, 0); c.lineTo(half * .1, -half * .55); c.lineTo(half * .1, half * .55);
      c.fillStyle = "#fff"; c.fill();
      c.restore();
      words("robot", X(r.x), Y(r.y) + half * 1.3 + 16);
    }
    for (const [number, dot] of this.dots) {
      const age = now - dot.seen;
      if (age > 1500) { this.dots.delete(number); continue; }
      // Glides to the newest place: pictures come a few times a second, the screen draws 60.
      dot.at = dot.at.map((v, i) => v + (dot.to[i] - v) * step);
      if (!dot.way.length || Math.hypot(dot.at[0] - dot.way.at(-1).x, dot.at[1] - dot.way.at(-1).y) > .08) {
        dot.way.push({ x: dot.at[0], y: dot.at[1], when: now });
      }
      dot.way = dot.way.filter(p => now - p.when < 12000);
      c.globalAlpha = Math.min(1, (1500 - age) / 700);
      if (dot.way.length > 1) {
        c.beginPath(); dot.way.forEach(p => c.lineTo(X(p.x), Y(p.y)));
        c.lineWidth = 3; c.strokeStyle = "rgba(255,228,92,.5)"; c.stroke();
      }
      const size = Math.max(9, .24 * k);
      c.beginPath(); c.arc(X(dot.at[0]), Y(dot.at[1]), size, 0, 7);
      c.fillStyle = dot.leader ? COLOURS.leader : COLOURS.person; c.fill();
      c.lineWidth = 3; c.strokeStyle = "#fff"; c.stroke();
      words(dot.leader ? "leads the robot" : this.dots.size === 1 ? "person" : `person ${number}`, X(dot.at[0]), Y(dot.at[1]) - size - 8);
      c.globalAlpha = 1;
    }
  }
}

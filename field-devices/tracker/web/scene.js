// The field, the robots and the balls in 3D. What they are comes from the game, where they are from the state: see
// field_tracker.py. Metres; x and y as in the drawing of the field, z up from the floor.
import * as T from "./three.js";

const material = (color, more = {}) => new T.MeshStandardMaterial({ color, roughness: .8, ...more });
const BALLS = 1200;

export class Scene {
  // onPick gets the id of a robot that was clicked.
  constructor(box, onPick) {
    this.box = box;
    this.onPick = onPick;
    this.renderer = new T.WebGLRenderer({ antialias: true });
    this.renderer.setPixelRatio(Math.min(devicePixelRatio, 1.5));
    box.prepend(this.renderer.domElement);
    this.camera = new T.PerspectiveCamera(45, 1, .05, 200);
    this.camera.up.set(0, 0, 1);
    this.look = { around: -Math.PI / 2, down: .8, far: 12, x: 0, y: 0 };
    this.robots = new Map();
    this.watchPointer();
    const size = () => {
      const { clientWidth: width, clientHeight: height } = box;
      if (!width || !height) return;
      this.renderer.setSize(width, height);
      this.camera.aspect = width / height;
      this.camera.fov = width < height ? 70 : 45;
      this.camera.updateProjectionMatrix();
    };
    new ResizeObserver(size).observe(box);
    size();
  }

  // Builds the field anew. drawRobot gives what a robot looks like, if the team has a drawing of its own.
  setGame(game, drawRobot) {
    for (const robot of this.robots.values()) robot.tag.remove();
    for (const tag of this.cameraTags || []) tag.element.remove();
    this.world?.traverse(part => { part.geometry?.dispose(); part.material?.dispose(); });
    this.robots.clear();
    this.cameraTags = null;
    this.game = game;
    this.drawRobot = drawRobot;
    this.world = new T.Scene();
    this.world.background = new T.Color(0x0b1013);
    this.world.add(new T.HemisphereLight(0xffffff, 0x39424e, 2.2));
    const { corners, elements = [] } = game.field, xs = corners.map(p => p[0]), ys = corners.map(p => p[1]);
    const left = Math.min(...xs), right = Math.max(...xs), low = Math.min(...ys), high = Math.max(...ys);
    this.home = { around: -Math.PI / 2, down: .8, x: (left + right) / 2, y: (low + high) / 2, far: Math.max(right - left, (high - low) * 1.6) * .95 };
    Object.assign(this.look, this.home);
    const sun = new T.DirectionalLight(0xffffff, 2);
    sun.position.set(this.home.x - 4, this.home.y - 6, 9);
    this.world.add(sun);
    const floor = new T.Mesh(new T.ShapeGeometry(new T.Shape(corners.map(p => new T.Vector2(...p)))), material(0x39444b, { side: T.DoubleSide }));
    this.world.add(floor);
    corners.forEach((p, i) => {
      const q = corners[(i + 1) % corners.length], wall = game.field.drawn ? .5 : .04;
      const side = new T.Mesh(new T.BoxGeometry(Math.hypot(q[0] - p[0], q[1] - p[1]), .05, wall), material(0x9fb0c3, { transparent: true, opacity: .35 }));
      side.position.set((p[0] + q[0]) / 2, (p[1] + q[1]) / 2, wall / 2);
      side.rotation.z = Math.atan2(q[1] - p[1], q[0] - p[0]);
      this.world.add(side);
    });
    for (const element of elements) this.world.add(this.element(element));
    this.balls = null;
    if (game.piece) {
      this.balls = new T.InstancedMesh(new T.SphereGeometry(game.piece.diameter / 2, 14, 10), material(game.piece.colour, { roughness: .6 }), BALLS);
      this.balls.frustumCulled = false;
      this.balls.count = 0;
      this.world.add(this.balls);
    }
  }

  // A box, or a ramp up and down along its width.
  element({ x, y, z = 0, w, d, h, turn = 0, colour = "#5f7ea8", ramp, clear }) {
    let shape;
    if (ramp) {
      shape = new T.ExtrudeGeometry(new T.Shape([[-w / 2, 0], [0, h], [w / 2, 0]].map(p => new T.Vector2(...p))), { depth: d, bevelEnabled: false });
      shape.rotateX(Math.PI / 2);
      shape.translate(0, d / 2, 0);
    } else {
      shape = new T.BoxGeometry(w, d, h);
      shape.translate(0, 0, h / 2);
    }
    const mesh = new T.Mesh(shape, material(colour, clear ? { transparent: true, opacity: .5 } : {}));
    mesh.position.set(x, y, z);
    mesh.rotation.z = turn * Math.PI / 180;
    return mesh;
  }

  // Round where nobody knows which way the robot looks, so that the page does not claim to.
  plainRobot(turned) {
    const { radius, height } = this.game.robot, group = new T.Group();
    const part = (shape, colour, z) => {
      const mesh = new T.Mesh(shape, material(colour));
      mesh.position.z = z;
      group.add(mesh);
      return mesh;
    };
    if (turned) {
      part(new T.BoxGeometry(radius * 1.8, radius * 1.8, .13), 0x2999ba, .11);
      part(new T.BoxGeometry(radius * 1.4, radius * 1.4, height - .15), 0xc3ced4, .15 + (height - .15) / 2);
      const nose = part(new T.ConeGeometry(.1, .25, 12), 0xffffff, height + .06);
      nose.rotation.z = -Math.PI / 2;
    } else {
      for (const [r, h, colour, z] of [[radius, .13, 0x2999ba, .11], [radius * .75, height - .15, 0xc3ced4, .15 + (height - .15) / 2]]) {
        part(new T.CylinderGeometry(r, r, h, 40).rotateX(Math.PI / 2), colour, z);
      }
    }
    return group;
  }

  tag(kind) {
    const element = document.createElement("div");
    element.className = kind;
    this.box.append(element);
    return element;
  }

  put(element, place) {
    const at = place.clone().project(this.camera), { clientWidth: width, clientHeight: height } = this.box;
    element.hidden = at.z >= 1;
    element.style.transform = `translate(${(at.x + 1) / 2 * width}px, ${(1 - at.y) / 2 * height}px) translate(-50%, -100%)`;
  }

  // Draws the state, seconds after the last time.
  draw(state, seconds) {
    if (!this.world) return;
    const soft = 1 - Math.exp(-seconds * 12), { look, camera } = this;
    camera.position.set(look.x + look.far * Math.cos(look.down) * Math.cos(look.around), look.y + look.far * Math.cos(look.down) * Math.sin(look.around), look.far * Math.sin(look.down));
    camera.lookAt(look.x, look.y, .3);
    camera.updateMatrixWorld();
    if (!this.cameraTags && state?.cameras.length) {
      this.cameraTags = state.cameras.map(({ name, at }) => {
        const mesh = new T.Mesh(new T.BoxGeometry(.16, .16, .1), material(0xffffff));
        mesh.position.set(...at);
        this.world.add(mesh);
        const element = this.tag("tag camera");
        element.textContent = name;
        return { element, mesh };
      });
    }
    for (const { element, mesh } of this.cameraTags || []) this.put(element, mesh.position);
    const here = new Set();
    for (const robot of state?.robots || []) {
      here.add(robot.id);
      const turned = robot.turn != null;
      let shown = this.robots.get(robot.id);
      if (!shown) {
        shown = { group: this.drawRobot?.() || this.plainRobot(turned), tag: this.tag("tag"), turn: robot.turn ?? 0,
          trail: new T.Line(new T.BufferGeometry(), new T.LineBasicMaterial({ color: 0x4fb9d8 })) };
        shown.trail.frustumCulled = false;
        shown.group.position.set(robot.x, robot.y, 0);
        this.world.add(shown.group, shown.trail);
        this.robots.set(robot.id, shown);
      }
      const { group, tag } = shown;
      group.position.x += (robot.x - group.position.x) * soft;
      group.position.y += (robot.y - group.position.y) * soft;
      if (turned) shown.turn += Math.atan2(Math.sin(robot.turn - shown.turn), Math.cos(robot.turn - shown.turn)) * soft;
      group.rotation.z = shown.turn;
      if (robot.trail && robot.trail !== shown.trailFrom) {
        shown.trailFrom = robot.trail;
        shown.trail.geometry.dispose();
        shown.trail.geometry = new T.BufferGeometry().setFromPoints(robot.trail.map(([x, y]) => new T.Vector3(x, y, .02)));
      }
      tag.classList.toggle("lost", !robot.seen);
      const name = robot.name || (state.teams.length ? "Which team?" : "Robot");
      tag.textContent = `${name}${robot.name && !robot.sure ? "?" : ""}  ${robot.speed.toFixed(1)} m/s${robot.seen ? "" : ", out of sight"}`;
      this.put(tag, group.position.clone().setZ(this.game.robot.height + .2));
    }
    for (const [id, { group, tag, trail }] of this.robots) {
      if (here.has(id)) continue;
      this.world.remove(group, trail);
      trail.geometry.dispose();
      tag.remove();
      this.robots.delete(id);
    }
    if (this.balls) {
      const balls = state?.balls || [], matrix = new T.Matrix4();
      this.balls.count = Math.min(BALLS, balls.length);
      for (let i = 0; i < this.balls.count; i++) {
        const [x, y, z = this.game.piece.diameter / 2] = balls[i];
        this.balls.setMatrixAt(i, matrix.makeTranslation(x, y, z));
      }
      this.balls.instanceMatrix.needsUpdate = true;
    }
    this.renderer.render(this.world, camera);
  }

  fromAbove() { Object.assign(this.look, this.home, { down: Math.abs(this.look.down - 1.55) < .01 ? this.home.down : 1.55 }); }

  // Drag turns, a second finger or the wheel comes nearer, Shift or the right button moves.
  watchPointer() {
    const canvas = this.renderer.domElement, held = new Map(), { look } = this;
    const nearer = by => { look.far = Math.min(60, Math.max(2, look.far * by)); };
    let moved = 0;
    canvas.addEventListener("pointerdown", event => {
      canvas.setPointerCapture(event.pointerId);
      held.set(event.pointerId, [event.clientX, event.clientY]);
      moved = 0;
    });
    canvas.addEventListener("pointermove", event => {
      const before = held.get(event.pointerId);
      if (!before) return;
      const dx = event.clientX - before[0], dy = event.clientY - before[1];
      moved += Math.abs(dx) + Math.abs(dy);
      if (held.size === 2) {
        const [, other] = [...held].find(([id]) => id !== event.pointerId);
        nearer(Math.hypot(before[0] - other[0], before[1] - other[1]) / Math.max(Math.hypot(event.clientX - other[0], event.clientY - other[1]), 1));
      } else if (event.buttons === 2 || event.shiftKey) {
        const step = look.far / 900, sin = Math.sin(look.around), cos = Math.cos(look.around);
        look.x += (dx * sin - dy * cos) * step;
        look.y += (-dx * cos - dy * sin) * step;
      } else {
        look.around -= dx * .006;
        look.down = Math.min(1.55, Math.max(.08, look.down + dy * .005));
      }
      held.set(event.pointerId, [event.clientX, event.clientY]);
    });
    const end = event => {
      held.delete(event.pointerId);
      if (event.type === "pointerup" && moved < 6) this.pick(event);
    };
    canvas.addEventListener("pointerup", end);
    canvas.addEventListener("pointercancel", end);
    canvas.addEventListener("contextmenu", event => event.preventDefault());
    canvas.addEventListener("wheel", event => { event.preventDefault(); nearer(Math.exp(event.deltaY * .001)); }, { passive: false });
  }

  pick(event) {
    const box = this.box.getBoundingClientRect();
    let best = null;
    for (const [id, { group }] of this.robots) {
      const at = group.position.clone().project(this.camera);
      const off = Math.hypot((at.x + 1) / 2 * box.width - (event.clientX - box.left), (1 - at.y) / 2 * box.height - (event.clientY - box.top));
      if (off < 120 && (!best || off < best.off)) best = { off, id };
    }
    if (best) this.onPick(best.id);
  }
}

// Reads a drawing of the team's own robot: <name>.json says what is where in <name>.bin. Gives a function that makes one.
export async function ownRobot(address) {
  const [said, data] = await Promise.all([fetch(`${address}.json`), fetch(`${address}.bin`)]);
  if (!said.ok || !data.ok) throw new Error("there is no such drawing");
  const { scale, groups } = await said.json(), bytes = await data.arrayBuffer(), robot = new T.Group();
  for (const { name, at, nv, ni, mid } of groups) {
    const places = new Int16Array(bytes, at, nv * 4), colours = new Uint8Array(bytes, at + nv * 8, nv * 4);
    const place = new Float32Array(nv * 3), colour = new Float32Array(nv * 3);
    for (let i = 0; i < nv; i++) {
      for (let axis = 0; axis < 3; axis++) {
        place[3 * i + axis] = places[4 * i + axis] * scale + mid[axis];
        colour[3 * i + axis] = (colours[4 * i + axis] / 255) ** 2.2;
      }
    }
    const shape = new T.BufferGeometry();
    shape.setAttribute("position", new T.BufferAttribute(place, 3));
    shape.setAttribute("color", new T.BufferAttribute(colour, 3));
    shape.setIndex(new T.BufferAttribute(new Uint32Array(bytes.slice(at + nv * 12, at + nv * 12 + ni * 4)), 1));
    const clear = name.includes("clear") ? { transparent: true, opacity: .25, depthWrite: false } : {};
    robot.add(new T.Mesh(shape, new T.MeshStandardMaterial({ vertexColors: true, flatShading: true, side: T.DoubleSide, roughness: .7, ...clear })));
  }
  return () => robot.clone();
}

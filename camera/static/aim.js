// Which way each camera should be tilted to see the most of the field's floor, from its measured place, how far it has been
// turned since (camera/aim.go), and the drawn field.
import { fitToDrawing, inside } from "/static/map.js";

const GRID = .2;     // Metres between the spots of the floor that are counted.
const PERSON = 1.9;  // How high above a spot the picture has to reach for a whole person.
const STEP = .5, MOST = 45;  // Degrees that are tried, up and down.
const NEARLY = .995;  // Tilts that see this part of the most are as good as the best one.
const ENOUGH = .98;   // From this part of the most on, a camera can stay as it is.

const radians = degrees => degrees * Math.PI / 180;

function spots(field) {
  const xs = field.perimeter.map(p => p.x), ys = field.perimeter.map(p => p.y), result = [];
  for (let x = Math.min(...xs) + GRID / 2; x < Math.max(...xs); x += GRID) {
    for (let y = Math.min(...ys) + GRID / 2; y < Math.max(...ys); y += GRID) if (inside([x, y], field.perimeter)) result.push([x, y]);
  }
  return result;
}

// The part of the spots that the camera sees when it is turned by these degrees, down and right, from how it was measured.
function share(camera, places, tilt, pan, people) {
  const st = Math.sin(radians(tilt)), ct = Math.cos(radians(tilt)), sp = Math.sin(radians(pan)), cp = Math.cos(radians(pan));
  const R = camera.rotation, wide = camera.size[0] / 2 / camera.focal, high = camera.size[1] / 2 / camera.focal;
  const sees = (x, y, z) => {
    const w = [x - camera.position[0], y - camera.position[1], z - camera.position[2]];
    const [a, b, c] = [0, 1, 2].map(k => R[0][k] * w[0] + R[1][k] * w[1] + R[2][k] * w[2]);
    const down = b * ct - c * st, ahead = b * st + c * ct;
    const right = a * cp - ahead * sp, far = a * sp + ahead * cp;
    return far > .1 && Math.abs(right) < wide * far && Math.abs(down) < high * far;
  };
  return places.filter(([x, y]) => sees(x, y, 0) && (!people || sees(x, y, PERSON))).length / places.length;
}

// For each camera {now, best, turn}: the parts of the field that it sees and could see, and the degrees to tilt it, down
// positive, 0 when it can stay. Or {problem} in words.
export function advise(aim, field, people) {
  const result = {}, names = Object.keys(aim.cameras);
  const fit = fitToDrawing(names.map(name => ({ name, place: aim.cameras[name].position })), field);
  if (!fit) return Object.fromEntries(names.map(name => [name, { problem: "The drawing does not have two of the measured cameras" }]));
  const floor = spots(field), C = Math.cos(-fit.turn), S = Math.sin(-fit.turn), [x0, y0] = fit.put([0, 0]);
  // The floor as the cameras were measured, rather than the cameras on the drawing.
  const places = floor.map(([x, y]) => [(x - x0) * C - (y - y0) * S, (x - x0) * S + (y - y0) * C]);
  for (const name of names) {
    const camera = aim.cameras[name];
    if (!camera.known) { result[name] = { problem: "I cannot tell how it is turned now" }; continue; }
    const now = share(camera, places, camera.tilt, camera.pan, people);
    const tried = [];
    for (let turn = -MOST; turn <= MOST; turn += STEP) tried.push([turn, share(camera, places, camera.tilt + turn, camera.pan, people)]);
    const best = Math.max(...tried.map(([, part]) => part));
    if (!best) { result[name] = { problem: "It does not look towards the field" }; continue; }
    const good = tried.filter(([, part]) => part >= best * NEARLY).map(([turn]) => turn);
    result[name] = { now, best, turn: now >= best * ENOUGH ? 0 : good.reduce((a, b) => a + b) / good.length };
  }
  return result;
}

// A made-up robot that collects balls and shoots them into a goal, to see the page without any camera.
const GOAL = [8.9, 4], HIGH = 1.8, RADIUS = .075, GRAVITY = 9.81, FULL = 30;

export const game = {
  field: { drawn: true, corners: [[0, 0], [11, 0], [11, 8], [0, 8]], elements: [
    { x: GOAL[0], y: GOAL[1], w: 1.2, d: 1.2, h: HIGH, colour: "#3f6fc0", clear: true },
    { x: GOAL[0], y: 6.2, w: 1.1, d: 1.8, h: .16, ramp: true }, { x: GOAL[0], y: 1.8, w: 1.1, d: 1.8, h: .16, ramp: true }] },
  piece: { diameter: 2 * RADIUS, colour: "#f5c211" }, robot: { radius: .42, height: .68 },
};

const between = (value, low, high) => Math.min(high, Math.max(low, value));

export function example() {
  const balls = Array.from({ length: 90 }, () => ({ at: [1 + Math.random() * 6, .6 + Math.random() * 6.8, RADIUS], fly: null }));
  const robot = { x: 2.5, y: 2, turn: 0, vx: 0, vy: 0 };
  let load = 6, shooting = false, wait = 0, scored = 0, trail = [];

  const move = seconds => {
    const loose = balls.filter(ball => !ball.fly);
    if (load >= FULL || !loose.length) shooting = true;
    if (!load) shooting = false;
    let to = [6.1, 4];
    if (!shooting) {
      const far = ball => Math.hypot(ball.at[0] - robot.x, ball.at[1] - robot.y);
      to = loose.reduce((best, ball) => far(ball) < far(best) ? ball : best).at;
    }
    const dx = to[0] - robot.x, dy = to[1] - robot.y, far = Math.hypot(dx, dy) || 1e-6, speed = Math.min(2.2, shooting ? far * 3 : 3);
    const soft = Math.min(1, seconds * 4);
    robot.vx += (dx / far * speed - robot.vx) * soft;
    robot.vy += (dy / far * speed - robot.vy) * soft;
    robot.x = between(robot.x + robot.vx * seconds, .6, 7.6);
    robot.y = between(robot.y + robot.vy * seconds, .6, 7.4);
    const aim = shooting ? Math.atan2(GOAL[1] - robot.y, GOAL[0] - robot.x) : Math.atan2(dy, dx);
    const off = Math.atan2(Math.sin(aim - robot.turn), Math.cos(aim - robot.turn));
    robot.turn += between(off, -6 * seconds, 6 * seconds);
    wait -= seconds;
    if (shooting && far < .2 && Math.abs(off) < .1 && wait < 0) {
      const long = .9, from = .6;
      balls.push({ at: [robot.x, robot.y, from], fly: [(GOAL[0] - robot.x) / long, (GOAL[1] - robot.y) / long + (Math.random() - .5) * .5, (HIGH + .05 - from) / long + GRAVITY * long / 2], shot: true });
      load--;
      wait = .1;
    }
    if (!shooting) {
      for (const ball of loose) {
        if (Math.hypot(ball.at[0] - robot.x, ball.at[1] - robot.y) < .4) { balls.splice(balls.indexOf(ball), 1); load++; }
      }
    }
    for (const ball of balls) {
      const { at, fly } = ball;
      if (!fly) continue;
      fly[2] -= GRAVITY * seconds;
      for (let axis = 0; axis < 3; axis++) at[axis] += fly[axis] * seconds;
      if (ball.shot && fly[2] < 0 && at[2] < HIGH) {
        ball.shot = false;
        if (Math.hypot(at[0] - GOAL[0], at[1] - GOAL[1]) < .55) {
          scored++;
          at.splice(0, 3, GOAL[0] - .7, GOAL[1] + Math.random() - .5, .6);
          ball.fly = [-1.5 - 2.5 * Math.random(), 3 * (Math.random() - .5), 0];
        }
      } else if (at[2] <= RADIUS) {
        at[2] = RADIUS;
        fly[2] = Math.abs(fly[2]) > .8 ? -.45 * fly[2] : 0;
        fly[0] *= 1 - 1.5 * seconds;
        fly[1] *= 1 - 1.5 * seconds;
        if (!fly[2] && Math.hypot(fly[0], fly[1]) < .15) ball.fly = null;
      }
      for (const [axis, end] of [[0, 10.9], [1, 7.9]]) at[axis] = between(at[axis], .1, end);
    }
  };

  return seconds => {
    for (let left = seconds; left > 0; left -= .02) move(Math.min(left, .02));
    trail = [...trail.slice(-120), [robot.x, robot.y]];
    return { teams: [], cameras: [], balls: balls.map(ball => ball.at), match: { match: `Example, not a real field. Scored ${scored}, holding ${load}` },
      robots: [{ id: 1, name: "Example", sure: true, seen: true, x: robot.x, y: robot.y, turn: robot.turn, speed: Math.hypot(robot.vx, robot.vy), trail }] };
  };
}

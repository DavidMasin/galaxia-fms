// The robot of the demo: where it is and what it does so many seconds into its run. It always drives the same way, so
// that a value now, its chart and a recording of it agree without anything being stored.

export interface DemoRobot {
  enabled: boolean;
  mode: '' | 'auto' | 'teleop';
  // How long it has been driving in this run.
  seconds: number;
  x: number;
  y: number;
  // Degrees.
  heading: number;
  speed: number;
  battery: number;
  arm: number;
  armGoal: number;
  motorTemp: number;
}

// It fetches balls at one end and brings them to the other, once every so many seconds.
export const cycleSec = 9;
export const ballsEachTime = 2;

export function ballsAfter(seconds: number): number {
  return Math.floor(seconds / cycleSec + 0.5) * ballsEachTime;
}

// When it scored, in seconds from the start of the run.
export function scoredAt(seconds: number): number[] {
  const times: number[] = [];
  for (let at = cycleSec / 2; at <= seconds; at += cycleSec) {
    times.push(Math.round((at + 0.7 * Math.sin(at)) * 10) / 10);
  }
  return times.filter((at) => at <= seconds);
}

const wobble = (seconds: number) => 0.03 * Math.sin(seconds * 7.3) + 0.02 * Math.sin(seconds * 13.1);

export function robotAt(seconds: number, mode: DemoRobot['mode'], clock: number): DemoRobot {
  const turn = 2 * Math.PI * (seconds / cycleSec);
  const there = 0.5 - 0.5 * Math.cos(turn); // 0 where it fetches, 1 where it scores.
  const enabled = mode !== '';
  const dx = 5.5 * Math.sin(turn) * (2 * Math.PI / cycleSec);
  const dy = 1.6 * Math.cos(turn) * (2 * Math.PI / cycleSec);
  const speed = enabled ? Math.hypot(dx, dy) : 0;
  const armGoal = there > 0.5 ? 72 : 8;
  return {
    enabled, mode, seconds, speed,
    x: 2.5 + 11 * there, y: 4 + 1.6 * Math.sin(turn), heading: Math.atan2(dy, dx) * 180 / Math.PI,
    battery: 12.7 - 0.003 * seconds - 0.27 * speed + wobble(clock),
    arm: 8 + 64 * there * there * (3 - 2 * there), armGoal,
    motorTemp: 28 + 21 * (1 - Math.exp(-seconds / 70)),
  };
}

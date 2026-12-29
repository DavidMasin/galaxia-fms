// Sends a stop until the field's computer has answered, and says "stopped" only on that answer.

import { orAfter } from './time';

export type StopKind = 'estop' | 'astop' | 'astop_release';
export interface StopAnswer { stopped: boolean; state: string; driverStationsInControl: boolean }
export type StopResult =
  | { outcome: 'stopped'; state: string }
  | { outcome: 'released' }
  | { outcome: 'driver_stations' }
  | { outcome: 'refused'; reason: string }
  | { outcome: 'no_answer' };

export const stopTries = 4;
// After this long without an answer the next try starts. The ones before stay open: on a bad Wi-Fi the connection alone
// can take longer than that, and then no try would ever get through if each ended when the next one starts.
export const stopTimeoutMs = 2000;
// Between two tries, so that they do not all fall into the moment in which a phone changes its access point.
export const stopPauseMs = 300;
// When the last try is up, and with it all of them.
export const stopEndsMs = stopTries * stopTimeoutMs + (stopTries - 1) * stopPauseMs;
// The bar opens the sheet as the finger touches it. A second tap right after that was meant for the bar, not for what
// the sheet has in that place.
export const sheetSettlesMs = 400;

export function sheetTakesPresses(openedAt: number, now: number): boolean {
  return now - openedAt >= sheetSettlesMs;
}

// A refusal is an answer: trying again would not change it. Everything else is worth another try.
export interface StopRefusal { status: number; message: string }

function isRefusal(error: unknown): error is StopRefusal {
  const status = (error as { status?: unknown } | null)?.status;
  return typeof status === 'number' && status >= 400 && status < 500;
}

// What an answer means, or null if it settles nothing.
function resultOf(kind: StopKind, answer: StopAnswer): StopResult | null {
  if (kind === 'astop_release') {
    return { outcome: 'released' };
  }
  // While the driver stations hold the robots, nothing Galaxia ends stops one, whatever else the answer says.
  if (answer.driverStationsInControl) {
    return { outcome: 'driver_stations' };
  }
  return answer.stopped === true ? { outcome: 'stopped', state: answer.state } : null;
}

// The practice may know that the robots are not held when the answer does not say so.
export function withPractice(answer: StopAnswer, robotsHeld: boolean | undefined): StopAnswer {
  return robotsHeld === false ? { ...answer, driverStationsInControl: true } : answer;
}

// send gets how long it may take. The field does not mind a stop that comes twice. A release that comes late could undo
// a stop, so of those only one is ever on its way.
export function sendStop(kind: StopKind, send: (timeoutMs: number) => Promise<StopAnswer>): Promise<StopResult> {
  return new Promise((resolve) => {
    let settled = false;
    const settle = (result: StopResult) => {
      settled = true;
      resolve(result);
    };
    const attempt = async (timeoutMs: number) => {
      try {
        const result = resultOf(kind, await send(timeoutMs));
        if (result !== null) {
          settle(result);
        }
      } catch (error) {
        if (isRefusal(error)) {
          settle({ outcome: 'refused', reason: error.message });
        }
      }
    };
    const run = async () => {
      const end = Date.now() + stopEndsMs;
      const attempts: Promise<void>[] = [];
      for (let i = 0; i < stopTries && !settled; i++) {
        if (i > 0) {
          await new Promise((after) => setTimeout(after, stopPauseMs));
          if (settled) {
            return;
          }
        }
        const alone = kind === 'astop_release';
        const one = attempt(alone ? stopTimeoutMs : Math.max(stopTimeoutMs, end - Date.now()));
        attempts.push(one);
        await (alone ? one : orAfter(stopTimeoutMs, undefined, one));
      }
      await Promise.all(attempts);
      settle({ outcome: 'no_answer' });
    };
    run();
  });
}

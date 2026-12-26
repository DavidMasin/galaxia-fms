// Sends a stop until the field's computer has answered, and says "stopped" only on that answer.

export type StopKind = 'estop' | 'astop' | 'astop_release';
export interface StopAnswer { stopped: boolean; state: string; driverStationsInControl: boolean }
export type StopResult =
  | { outcome: 'stopped'; state: string }
  | { outcome: 'released' }
  | { outcome: 'driver_stations' }
  | { outcome: 'refused'; reason: string }
  | { outcome: 'no_answer' };

export const stopTries = 4;
export const stopTimeoutMs = 2000;
// Between two tries, so that they do not all fall into the moment in which a phone changes its access point.
export const stopPauseMs = 300;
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

export async function sendStop(kind: StopKind, send: () => Promise<StopAnswer>): Promise<StopResult> {
  for (let i = 0; i < stopTries; i++) {
    if (i > 0) {
      await new Promise((resolve) => setTimeout(resolve, stopPauseMs));
    }
    try {
      const answer = await send();
      if (kind === 'astop_release') {
        return { outcome: 'released' };
      }
      if (answer.stopped === true) {
        return { outcome: 'stopped', state: answer.state };
      }
      if (answer.driverStationsInControl) {
        return { outcome: 'driver_stations' };
      }
    } catch (error) {
      if (isRefusal(error)) {
        return { outcome: 'refused', reason: error.message };
      }
    }
  }
  return { outcome: 'no_answer' };
}

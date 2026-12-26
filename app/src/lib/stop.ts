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

// A refusal is an answer: trying again would not change it. Everything else is worth another try.
export interface StopRefusal { status: number; message: string }

function isRefusal(error: unknown): error is StopRefusal {
  const status = (error as { status?: unknown } | null)?.status;
  return typeof status === 'number' && status >= 400 && status < 500;
}

export async function sendStop(kind: StopKind, send: () => Promise<StopAnswer>): Promise<StopResult> {
  for (let i = 0; i < stopTries; i++) {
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

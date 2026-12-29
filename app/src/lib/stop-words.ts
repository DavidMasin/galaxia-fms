// What the red screen says after a stop that did not stop. demo is what the session was entered as, never something that
// a field has answered: a real field that refuses must always send the person to its own stop.

import type { StopResult } from '@/lib/stop';
import { t } from '@/strings';
import { demoWords } from '@/strings/app-first';

export interface FailedWords { title: string; text: string; why: string | null; again: boolean }

export function failedWords(demo: boolean, result: StopResult | null): FailedWords {
  if (demo) {
    return { title: demoWords.stopTitle, text: demoWords.noStop, why: null, again: false };
  }
  // Neither this app nor the field's own button reaches a robot then, and trying again changes nothing.
  const elsewhere = result?.outcome === 'driver_stations';
  return {
    title: t.stop.notStopped,
    text: elsewhere ? t.stop.useDriverStation : t.stop.useFieldStop,
    why: result === null ? t.stop.sending : result.outcome === 'refused' ? result.reason
      : result.outcome === 'driver_stations' ? t.stop.whyDriverStations : t.stop.whyNoAnswer,
    again: !elsewhere,
  };
}

import { type FieldClient, FieldError } from '@/api/client';
import type { Automation, FieldControl } from '@/api/types';
import type { Tone } from '@/components/ui';
import { ago } from '@/lib/words';
import { t } from '@/strings';

const nothing: FieldControl = {
  paused: false, lock: null, outputsOff: false, movingParts: [], automations: [], checks: [], notices: [],
};

// A field with an older Galaxia has no automations.
export async function readFieldControl(client: FieldClient): Promise<FieldControl> {
  try {
    return await client.get<FieldControl>('/api/v1/automations');
  } catch (error) {
    if (error instanceof FieldError && error.status === 404) {
      return nothing;
    }
    throw error;
  }
}

export function automationState(one: Automation): { text: string; tone: Tone } {
  if (one.off) {
    return { text: t.automations.off, tone: 'muted' };
  }
  if (one.broken) {
    return { text: t.automations.broken, tone: 'bad' };
  }
  if (one.running) {
    return { text: one.step ? t.automations.step(one.step, one.steps) : t.automations.running, tone: 'good' };
  }
  if (one.failed) {
    return { text: t.automations.failed, tone: 'bad' };
  }
  return { text: one.lastTime ? ago(one.lastTime) : t.automations.ready, tone: 'muted' };
}

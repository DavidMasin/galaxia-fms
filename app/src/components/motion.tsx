// The field's parts that move something. They stay still after a stop and after each start of the FMS, until a person has
// looked at the field and lets them move.

import type { DeviceMotion } from '@/api/types';
import { Button, Notice, useAction } from '@/components/ui';
import { sentence } from '@/lib/words';
import { useAsk } from '@/store/dialog';
import { useClient, useMay } from '@/store/session';
import { t } from '@/strings';

export function Motion({ motion, onChange }: { motion: DeviceMotion; onChange: () => Promise<unknown> }) {
  const client = useClient();
  const ask = useAsk();
  const mayDevices = useMay('devices');
  const mayRun = useMay('run_matches');
  const mayStop = useMay('stop');
  const { run, busy, error } = useAction();
  if (motion.parts === 0) {
    return null;
  }
  const act = (action: 'allow' | 'stop') => run(action, async () => {
    await client.post(`/api/v1/device-motion/${action}`);
    await onChange();
  });
  return (
    <>
      {error !== null && <Notice text={error} testID="motion.error" />}
      {motion.lock !== null ? (
        <Notice tone="warn" title={t.motion.still} text={sentence(motion.lock.reason)} testID="motion.locked">
          {(mayDevices || mayRun) && (
            <Button
              small title={t.motion.allow} disabled={motion.lock.active} busy={busy === 'allow'} testID="motion.allow"
              onPress={() => ask({
                title: t.motion.allowAsk, text: t.motion.allowText, confirm: t.motion.allow, onConfirm: () => act('allow'),
              })}
            />
          )}
        </Notice>
      ) : mayStop && (
        <Button title={t.motion.stop} kind="danger" busy={busy === 'stop'} onPress={() => act('stop')} testID="motion.stop" />
      )}
    </>
  );
}

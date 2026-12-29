// Rows that several of the practice's screens have: the sounds of this phone, and the way to its stopwatch.

import { type Href, router } from 'expo-router';
import { Switch } from 'react-native';
import { count } from '@/lib/words';
import { changePhonePractice, usePhonePractice } from '@/store/phone-practice';
import { t } from '@/strings/app-practice';
import { useColors } from '@/theme';
import { Row } from './ui';

export function SoundsRow() {
  const colors = useColors();
  const { sounds } = usePhonePractice();
  return (
    <Row
      title={t.sounds} detail={sounds ? t.soundsOn : t.soundsOff}
      right={(
        <Switch
          value={sounds} testID="practice.sounds" accessibilityLabel={t.sounds} trackColor={{ true: colors.brandFill, false: colors.line2 }}
          onValueChange={(on) => changePhonePractice((practice) => ({ ...practice, sounds: on }))}
        />
      )}
    />
  );
}

export function StopwatchRow({ runs = false }: { runs?: boolean }) {
  const amount = usePhonePractice().runs.length;
  return (
    <Row
      title={runs ? t.runsTitle : t.row} detail={runs ? undefined : t.rowDetail} value={runs || amount > 0 ? count(amount, 'run') : ''}
      icon="timer" testID={runs ? 'practice.phoneRuns' : 'practice.stopwatch'}
      onPress={() => router.push((runs ? '/stopwatch/runs' : '/stopwatch') as Href)}
    />
  );
}

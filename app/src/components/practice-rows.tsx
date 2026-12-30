// Rows that several of the practice's screens have: the sounds of this phone, and the way to its stopwatch.

import { type Href, router } from 'expo-router';
import { Pressable, Switch, View } from 'react-native';
import { count } from '@/lib/words';
import { changePhonePractice, usePhonePractice } from '@/store/phone-practice';
import { t } from '@/strings/app-practice';
import { useColors } from '@/theme';
import { Row } from './ui';

// The whole row is the switch: the switch itself is lower than a finger needs.
export function SoundsRow() {
  const colors = useColors();
  const { sounds } = usePhonePractice();
  return (
    <Pressable
      testID="practice.sounds" accessibilityRole="switch" aria-checked={sounds} accessibilityLabel={t.sounds}
      onPress={() => changePhonePractice((practice) => ({ ...practice, sounds: !practice.sounds }))}
      style={({ pressed }) => pressed && { backgroundColor: colors.panel2 }}
    >
      <View style={{ pointerEvents: 'none' }}>
        <Row
          title={t.sounds} detail={sounds ? t.soundsOn : t.soundsOff}
          right={( // Only a picture of the row's state: iOS would list it as a second control with no name.
            <View accessibilityElementsHidden importantForAccessibility="no-hide-descendants">
              <Switch value={sounds} accessible={false} trackColor={{ true: colors.brandFill, false: colors.line2 }} />
            </View>
          )}
        />
      </View>
    </Pressable>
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

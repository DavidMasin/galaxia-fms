// The driver's practice where the field has one, and the match while another match is on the field. A field that does not
// answer yet is taken for what the phone remembers of it.

import { Stack } from 'expo-router';
import { Drive } from '@/components/drive';
import { MatchControl } from '@/components/match-control';
import { withoutEvent } from '@/lib/field-use';
import { practiceComesFirst } from '@/lib/practice-runs';
import { useFieldUse } from '@/store/field-use';
import { useLive } from '@/store/session';
import { t } from '@/strings';

export default function MatchScreen() {
  const practice = useLive('practice');
  const use = useFieldUse();
  const first = practice === undefined ? withoutEvent(use) : practiceComesFirst(practice, use);
  return (
    <>
      <Stack.Screen options={{ title: first ? t.drive.title : t.titles.match.index }} />
      {first ? <Drive /> : <MatchControl />}
    </>
  );
}

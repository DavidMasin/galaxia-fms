// The driver's practice where the field has one, and the match while another match is on the field.

import { Stack } from 'expo-router';
import { Drive } from '@/components/drive';
import { MatchControl } from '@/components/match-control';
import { practiceComesFirst } from '@/lib/practice-runs';
import { useFieldUse } from '@/store/field-use';
import { useLive } from '@/store/session';
import { t } from '@/strings';

export default function MatchScreen() {
  const first = practiceComesFirst(useLive('practice'), useFieldUse());
  return (
    <>
      <Stack.Screen options={{ title: first ? t.drive.title : t.titles.match.index }} />
      {first ? <Drive /> : <MatchControl />}
    </>
  );
}

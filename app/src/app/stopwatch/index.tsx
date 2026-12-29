// Outside the tabs, as it needs no field: whoever is signed in to one keeps its stop bar under it.

import { Stack } from 'expo-router/stack';
import { Stopwatch } from '@/components/stopwatch';
import { t } from '@/strings/app-practice';

export default function StopwatchScreen() {
  return (
    <>
      <Stack.Screen options={{ title: t.title }} />
      <Stopwatch />
    </>
  );
}

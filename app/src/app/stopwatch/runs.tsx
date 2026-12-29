import { Stack } from 'expo-router/stack';
import { PhoneRuns } from '@/components/phone-runs';
import { t } from '@/strings/app-practice';

export default function PhoneRunsScreen() {
  return (
    <>
      <Stack.Screen options={{ title: t.runsTitle }} />
      <PhoneRuns />
    </>
  );
}

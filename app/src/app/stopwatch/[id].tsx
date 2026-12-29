import { useLocalSearchParams } from 'expo-router';
import { Stack } from 'expo-router/stack';
import { PhoneRun } from '@/components/phone-runs';
import { DialogProvider } from '@/store/dialog';
import { t } from '@/strings/app-practice';

export default function PhoneRunScreen() {
  const { id } = useLocalSearchParams<{ id: string }>();
  return (
    <>
      <Stack.Screen options={{ title: t.runTitle }} />
      {/* The questions of the tabs are not there outside them. */}
      <DialogProvider><PhoneRun id={Number(id)} /></DialogProvider>
    </>
  );
}

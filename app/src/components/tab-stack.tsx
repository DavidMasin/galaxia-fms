import { Stack } from 'expo-router/stack';
import { View } from 'react-native';
import { useSession } from '@/store/session';
import { demoWords } from '@/strings/app-first';
import { useColors } from '@/theme';
import { ConnectionBanner } from './connection';
import { FieldLine } from './field-line';
import { guardedScreen, ScreenGuard } from './screen-guard';
import { Pill } from './ui';

const demoMark = () => <Pill text={demoWords.mark} tone="warn" testID="demo.mark" />;

// The screens of one tab. Every one says when the field does not answer.
export function TabStack({ titles }: { titles: Record<string, string> }) {
  const colors = useColors();
  const { demo } = useSession();
  return (
    <View style={{ flex: 1 }}>
      <Stack
        screenLayout={guardedScreen}
        screenOptions={{
          headerBackButtonDisplayMode: 'minimal', headerShadowVisible: false,
          headerStyle: { backgroundColor: colors.bg },
          contentStyle: { backgroundColor: colors.bg },
          ...(demo && { headerRight: demoMark }),
        }}
      >
        {Object.entries(titles).map(([name, title]) => (
          <Stack.Screen key={name} name={name} options={{ title }} />
        ))}
      </Stack>
      <ConnectionBanner />
      <ScreenGuard quiet><FieldLine /></ScreenGuard>
    </View>
  );
}

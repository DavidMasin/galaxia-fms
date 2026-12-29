import { Tabs } from 'expo-router/js-tabs';
import { View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { Alerts } from '@/components/alerts';
import { ScreenGuard } from '@/components/screen-guard';
import { StopBar } from '@/components/stop';
import { screens, TabBar } from '@/components/tab-bar';
import { useWide } from '@/components/ui';
import { useKeyboardHeight } from '@/lib/use-keyboard-height';
import { DialogProvider } from '@/store/dialog';
import { FieldUseProvider } from '@/store/field-use';
import { t } from '@/strings';
import { useColors } from '@/theme';

export default function TabsLayout() {
  const wide = useWide();
  const colors = useColors();
  const insets = useSafeAreaInsets();
  const keyboard = useKeyboardHeight();
  return (
    <FieldUseProvider>
      <View style={{ flex: 1, flexDirection: 'row', backgroundColor: colors.bg, paddingBottom: keyboard }}>
        {wide && <TabBar side />}
        <View style={{ flex: 1 }}>
          <DialogProvider>
            <Tabs tabBar={() => null} screenOptions={{ headerShown: false }} backBehavior="history">
              {screens.map((tab) => <Tabs.Screen key={tab} name={tab} options={{ title: t.tabs[tab] }} />)}
            </Tabs>
          </DialogProvider>
          <ScreenGuard quiet><Alerts /></ScreenGuard>
          <StopBar />
          {wide
            ? <View style={{ height: keyboard > 0 ? 0 : insets.bottom }} />
            : keyboard === 0 && <TabBar side={false} />}
        </View>
      </View>
    </FieldUseProvider>
  );
}

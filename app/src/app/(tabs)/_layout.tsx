import { Tabs } from 'expo-router/js-tabs';
import { useEffect, useState } from 'react';
import { Keyboard, Platform, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { StopBar } from '@/components/stop';
import { TabBar, tabs } from '@/components/tab-bar';
import { useWide } from '@/components/ui';
import { DialogProvider } from '@/store/dialog';
import { t } from '@/strings';
import { useColors } from '@/theme';

// The keyboard pushes the whole screen up, so that it never covers the stop bar.
function useKeyboardHeight(): number {
  const [height, setHeight] = useState(0);
  useEffect(() => {
    if (Platform.OS !== 'ios') {
      return undefined;
    }
    const show = Keyboard.addListener('keyboardWillChangeFrame', (event) => {
      Keyboard.scheduleLayoutAnimation(event);
      setHeight(Keyboard.isVisible() || event.endCoordinates.height > 0 ? event.endCoordinates.height : 0);
    });
    const hide = Keyboard.addListener('keyboardWillHide', (event) => {
      Keyboard.scheduleLayoutAnimation(event);
      setHeight(0);
    });
    return () => {
      show.remove();
      hide.remove();
    };
  }, []);
  return height;
}

export default function TabsLayout() {
  const wide = useWide();
  const colors = useColors();
  const insets = useSafeAreaInsets();
  const keyboard = useKeyboardHeight();
  return (
    <View style={{ flex: 1, flexDirection: 'row', backgroundColor: colors.bg, paddingBottom: keyboard }}>
      {wide && <TabBar side />}
      <View style={{ flex: 1 }}>
        <DialogProvider>
          <Tabs tabBar={() => null} screenOptions={{ headerShown: false }} backBehavior="history">
            {tabs.map((tab) => <Tabs.Screen key={tab} name={tab} options={{ title: t.tabs[tab] }} />)}
          </Tabs>
        </DialogProvider>
        <StopBar />
        {wide
          ? <View style={{ height: keyboard > 0 ? 0 : insets.bottom }} />
          : keyboard === 0 && <TabBar side={false} />}
      </View>
    </View>
  );
}

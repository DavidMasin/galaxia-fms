import { useFonts } from 'expo-font';
import { DarkTheme, DefaultTheme, router, SplashScreen, ThemeProvider, useSegments } from 'expo-router';
import { Stack } from 'expo-router/stack';
import { StatusBar } from 'expo-status-bar';
import { useEffect } from 'react';
import { useColorScheme, View } from 'react-native';
import { SafeAreaProvider, useSafeAreaInsets } from 'react-native-safe-area-context';
import { guardedScreen } from '@/components/screen-guard';
import { StopBar, StopSheet } from '@/components/stop';
import '@/lib/notices-phone'; // The phone may start the app only to look for notices.
import { Notice, Screen } from '@/components/ui';
import { useKeyboardHeight, useRoomBelow } from '@/lib/use-keyboard-height';
import { SessionProvider, useSession } from '@/store/session';
import { StopProvider } from '@/store/stop';
import { t } from '@/strings';
import { firstWords } from '@/strings/app-first';
import { useColors } from '@/theme';

SplashScreen.preventAutoHideAsync();

// Whoever comes in through a link, as from the iPhone's camera, has a way back too.
export const unstable_settings = { initialRouteName: 'index' };

export default function RootLayout() {
  return (
    <SafeAreaProvider>
      <SessionProvider>
        <StopProvider>
          <Root />
        </StopProvider>
      </SessionProvider>
    </SafeAreaProvider>
  );
}

function Root() {
  const colors = useColors();
  const insets = useSafeAreaInsets();
  const keyboard = useKeyboardHeight();
  const roomBelow = useRoomBelow();
  const segments = useSegments();
  const base = useColorScheme() === 'light' ? DefaultTheme : DarkTheme;
  const { ready, shut, field, live } = useSession();
  const [fontsLoaded, fontsFailed] = useFonts({ Rubik: require('@assets/fonts/Rubik.ttf') });
  const shown = ready && (fontsLoaded || fontsFailed !== null);
  useEffect(() => {
    if (shown) {
      SplashScreen.hideAsync();
    }
  }, [shown]);
  const inTabs = segments[0] === '(tabs)';
  const signedOut = shown && live === null && inTabs;
  useEffect(() => {
    if (signedOut) {
      router.replace(field === null ? '/fields' : '/login');
    }
  }, [signedOut, field]);
  const waiting = !ready && shut;
  useEffect(() => {
    if (waiting) {
      SplashScreen.hideAsync();
    }
  }, [waiting]);
  if (waiting) {
    return (
      <View style={{ flex: 1, backgroundColor: colors.bg, paddingTop: insets.top }}>
        <Screen id="shut"><Notice tone="warn" title={firstWords.shutTitle} text={firstWords.shut} /></Screen>
      </View>
    );
  }
  if (!shown) {
    return <View style={{ flex: 1, backgroundColor: colors.bg }} />;
  }
  const theme = {
    ...base,
    colors: {
      ...base.colors, background: colors.bg, card: colors.bg, text: colors.text, border: colors.line,
      primary: colors.brandText,
    },
  };
  // The tabs stay until the sign-in screen has taken their place. Taken away from under the person, they left nothing
  // on the screen of an iPhone.
  const inside = live !== null || inTabs;
  // The tabs have a stop bar of their own. Another field can be looked for while this one runs a match.
  const outside = live !== null && !inTabs;
  return (
    <ThemeProvider value={theme}>
      <StatusBar style="auto" />
      <View style={{ flex: 1, backgroundColor: colors.bg, paddingBottom: outside ? keyboard : inTabs ? 0 : roomBelow }}>
        <Stack
          screenLayout={guardedScreen}
          screenOptions={{
            headerBackButtonDisplayMode: 'minimal', headerShadowVisible: false,
            headerStyle: { backgroundColor: colors.bg }, contentStyle: { backgroundColor: colors.bg },
          }}
        >
          <Stack.Screen name="index" options={{ headerShown: false }} />
          <Stack.Protected guard={inside}>
            <Stack.Screen name="(tabs)" options={{ headerShown: false, gestureEnabled: false }} />
          </Stack.Protected>
          <Stack.Screen name="fields" options={{ title: t.connect.title }} />
          <Stack.Screen name="scan" options={{ title: t.scan.title }} />
          <Stack.Screen name="join" options={{ title: t.join.title }} />
          <Stack.Protected guard={field !== null}>
            <Stack.Screen name="login" options={{ title: t.login.title }} />
            <Stack.Screen name="setup" options={{ title: t.setup.title }} />
            <Stack.Screen name="request" options={{ title: t.request.title }} />
          </Stack.Protected>
        </Stack>
        {outside && (
          <View style={{ backgroundColor: colors.stop, paddingBottom: keyboard > 0 ? 0 : insets.bottom }}><StopBar /></View>
        )}
      </View>
      <StopSheet />
    </ThemeProvider>
  );
}

import { useFonts } from 'expo-font';
import { DarkTheme, DefaultTheme, SplashScreen, ThemeProvider } from 'expo-router';
import { Stack } from 'expo-router/stack';
import { StatusBar } from 'expo-status-bar';
import { useEffect } from 'react';
import { useColorScheme, View } from 'react-native';
import { SafeAreaProvider } from 'react-native-safe-area-context';
import { StopSheet } from '@/components/stop';
import { SessionProvider, useSession } from '@/store/session';
import { StopProvider } from '@/store/stop';
import { t } from '@/strings';
import { useColors } from '@/theme';

SplashScreen.preventAutoHideAsync();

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
  const base = useColorScheme() === 'light' ? DefaultTheme : DarkTheme;
  const { ready, field, live } = useSession();
  const [fontsLoaded, fontsFailed] = useFonts({ Rubik: require('@assets/fonts/Rubik.ttf') });
  const shown = ready && (fontsLoaded || fontsFailed !== null);
  useEffect(() => {
    if (shown) {
      SplashScreen.hideAsync();
    }
  }, [shown]);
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
  const inside = live !== null;
  return (
    <ThemeProvider value={theme}>
      <StatusBar style="auto" />
      <Stack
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
      <StopSheet />
    </ThemeProvider>
  );
}

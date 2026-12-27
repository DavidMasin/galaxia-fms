import * as Haptics from 'expo-haptics';
import { Platform } from 'react-native';

const run = (action: () => Promise<void>) => {
  if (Platform.OS !== 'web') {
    action().catch(() => undefined);
  }
};

export const haptics = {
  press: () => run(() => Haptics.selectionAsync()),
  count: () => run(() => Haptics.impactAsync(Haptics.ImpactFeedbackStyle.Light)),
  heavy: () => run(() => Haptics.impactAsync(Haptics.ImpactFeedbackStyle.Heavy)),
  good: () => run(() => Haptics.notificationAsync(Haptics.NotificationFeedbackType.Success)),
  bad: () => run(() => Haptics.notificationAsync(Haptics.NotificationFeedbackType.Error)),
};

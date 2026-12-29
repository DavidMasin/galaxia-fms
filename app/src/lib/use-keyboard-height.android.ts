// How much of the screen the keyboard covers on Android. The app draws to the edges there, so the system does not make
// room for the keyboard by itself, and what it says of the keyboard leaves out the bar with the Back button below it.

import { useEffect, useState } from 'react';
import { Keyboard } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

export function useKeyboardHeight(): number {
  const [height, setHeight] = useState(0);
  const { bottom } = useSafeAreaInsets();
  useEffect(() => {
    const show = Keyboard.addListener('keyboardDidShow', (event) => setHeight(event.endCoordinates.height));
    const hide = Keyboard.addListener('keyboardDidHide', () => setHeight(0));
    return () => {
      show.remove();
      hide.remove();
    };
  }, []);
  return height > 0 ? height + bottom : 0;
}

// What a screen without the stop bar has to leave free at its bottom: the bar with the Back button, or the keyboard.
export function useRoomBelow(): number {
  const { bottom } = useSafeAreaInsets();
  return Math.max(useKeyboardHeight(), bottom);
}

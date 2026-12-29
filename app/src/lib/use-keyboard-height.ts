import { useEffect, useState } from 'react';
import { Keyboard, Platform } from 'react-native';

// The keyboard pushes the whole screen up, so that it never covers the stop bar.
export function useKeyboardHeight(): number {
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

// What a screen without the stop bar has to leave free at its bottom. An iPhone's lists see to that themselves.
export function useRoomBelow(): number {
  return 0;
}

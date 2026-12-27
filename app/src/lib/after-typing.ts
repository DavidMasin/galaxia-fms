import { TextInput } from 'react-native';

// Longer than a slow phone needs to say that the typing ended.
const longestMs = 600;

let waiting: (() => void)[] = [];

// A text box says that its typing ended, and has handed over what it holds.
export function typingEnded(): void {
  const all = waiting;
  waiting = [];
  all.forEach((resolve) => resolve());
}

// The browser version has the same under its older name.
const { State } = TextInput as unknown as {
  State: Partial<Record<'currentlyFocusedInput' | 'currentlyFocusedField', () => { blur: () => void } | null>>;
};
const focusedBox = () => State.currentlyFocusedInput?.() ?? State.currentlyFocusedField?.() ?? null;

// Ends the typing before something is done with what was typed. On a slow iPhone the last letters can be on the screen
// while the app does not have them yet, and an account was once made with "f" for "fta".
export function afterTyping(act: () => void): void {
  const box = focusedBox();
  if (!box) {
    act();
    return;
  }
  let done = false;
  const once = () => {
    if (!done) {
      done = true;
      clearTimeout(timer);
      // The screen takes the text over first.
      setTimeout(act, 0);
    }
  };
  const timer = setTimeout(once, longestMs);
  waiting.push(once);
  box.blur();
}

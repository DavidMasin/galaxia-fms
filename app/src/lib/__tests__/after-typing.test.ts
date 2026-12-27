import { afterTyping, typingEnded } from '@/lib/after-typing';

let focused: { blur: () => void } | null = null;
jest.mock('react-native', () => ({ TextInput: { State: { currentlyFocusedInput: () => focused } } }));

beforeEach(() => jest.useFakeTimers());
afterEach(() => jest.useRealTimers());

test('with no box in use it acts at once', () => {
  focused = null;
  const act = jest.fn();
  afterTyping(act);
  expect(act).toHaveBeenCalledTimes(1);
});

test('it waits until the box has handed over its text, and acts once', () => {
  focused = { blur: jest.fn() };
  const act = jest.fn();
  afterTyping(act);
  expect(focused.blur).toHaveBeenCalled();
  jest.advanceTimersByTime(100);
  expect(act).not.toHaveBeenCalled();
  typingEnded();
  jest.runAllTimers();
  expect(act).toHaveBeenCalledTimes(1);
});

test('a box that never says so does not hold the press back for good', () => {
  focused = { blur: jest.fn() };
  const act = jest.fn();
  afterTyping(act);
  jest.advanceTimersByTime(700);
  typingEnded();
  jest.runAllTimers();
  expect(act).toHaveBeenCalledTimes(1);
});

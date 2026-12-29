// The stopwatch's runs, in a file on this phone and nowhere else. Nothing here talks to a field.

import { File, Paths } from 'expo-file-system';
import { useSyncExternalStore } from 'react';
import { Platform } from 'react-native';
import { empty, type PhonePractice, read, settle } from '@/lib/practice-phone';

const web = Platform.OS === 'web'; // Only used to develop the app.
const name = 'practice-runs.json';

let state: PhonePractice | null = null;
let kept = true;
const listeners = new Set<() => void>();

function load(): PhonePractice {
  let file: File | null = null;
  try {
    if (web) {
      return read(globalThis.localStorage?.getItem(name) ?? JSON.stringify(empty));
    }
    file = new File(Paths.document, name);
    return file.exists ? read(file.textSync()) : empty;
  } catch {
    try {
      // Put aside, not written over.
      file?.moveSync(new File(Paths.document, `practice-runs-unreadable-${Date.now()}.json`));
    } catch {
      kept = false;
    }
    return empty;
  }
}

function save(practice: PhonePractice): void {
  try {
    const text = JSON.stringify(practice);
    if (web) {
      globalThis.localStorage?.setItem(name, text);
    } else {
      // A phone that runs out of battery while it writes still has the file from before.
      const next = new File(Paths.document, `${name}.new`);
      next.writeSync(text);
      next.moveSync(new File(Paths.document, name), { overwrite: true });
    }
    kept = true;
  } catch {
    kept = false;
  }
}

export function phonePractice(): PhonePractice {
  state ??= settle(load(), Date.now());
  return state;
}

export function changePhonePractice(change: (practice: PhonePractice) => PhonePractice): void {
  const before = phonePractice();
  const next = change(before);
  if (next !== before) {
    state = next;
    save(next);
    listeners.forEach((listener) => listener());
  }
}

const subscribe = (listener: () => void) => {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
};

export const usePhonePractice = () => useSyncExternalStore(subscribe, phonePractice, phonePractice);
// Whether the last run could be written down.
export const useKept = () => useSyncExternalStore(subscribe, () => kept, () => true);

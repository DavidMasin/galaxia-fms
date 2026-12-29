// What the coach hears and feels, so that nobody has to look at the clock: a tick in the last seconds, a long tone at the
// start, two at a change and a falling one at the end.

import { type AudioPlayer, createAudioPlayer, setAudioModeAsync } from 'expo-audio';
import { phonePractice } from '@/store/phone-practice';
import { haptics } from './haptics';

const sources = {
  tick: require('@assets/sounds/tick.wav'), go: require('@assets/sounds/go.wav'), change: require('@assets/sounds/change.wav'),
  end: require('@assets/sounds/end.wav'),
} as const;

export type Cue = keyof typeof sources;

let players: Record<Cue, AudioPlayer> | null = null;

// Made ready before the first one is due, or it would come late.
export function prepareCues(): void {
  if (players !== null) {
    return;
  }
  try {
    // A coach's phone is mostly silent, and the sounds were switched on. Music of another app goes on.
    setAudioModeAsync({ playsInSilentMode: true, interruptionMode: 'mixWithOthers', shouldPlayInBackground: false }).catch(() => undefined);
    players = {
      tick: createAudioPlayer(sources.tick), go: createAudioPlayer(sources.go), change: createAudioPlayer(sources.change),
      end: createAudioPlayer(sources.end),
    };
  } catch {
    players = null; // The clock does not depend on its sounds.
  }
}

export function cue(kind: Cue): void {
  if (kind === 'tick') {
    haptics.count();
  } else {
    haptics.heavy();
  }
  if (!phonePractice().sounds) {
    return;
  }
  prepareCues();
  const player = players?.[kind];
  try {
    player?.seekTo(0).then(() => player.play(), () => undefined);
  } catch {
    // As above.
  }
}

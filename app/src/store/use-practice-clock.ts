import { useEffect, useRef, useState } from 'react';
import type { PracticeState } from '@/api/types';
import { haptics } from '@/components/haptics';
import { isUnderWay, secondsLeft } from '@/lib/practice-runs';
import { useOnline } from './session';

// The seconds left of the practice, counted on by the phone. The phone shakes at each change and in the last three
// seconds, so that whoever watches the robot need not watch the clock.
export function usePracticeClock(practice: PracticeState | undefined): number {
  const { online } = useOnline();
  const [now, setNow] = useState(() => Date.now());
  const heard = useRef({ practice, at: now });
  if (heard.current.practice !== practice) {
    heard.current = { practice, at: Date.now() };
  }
  const underWay = isUnderWay(practice);
  useEffect(() => {
    // Without the field the clock stands still: it may have been stopped meanwhile.
    if (!underWay || !online) {
      return undefined;
    }
    const timer = setInterval(() => setNow(Date.now()), 200);
    return () => clearInterval(timer);
  }, [underWay, online]);
  const left = practice === undefined ? 0 : secondsLeft(practice, heard.current.at, now);

  const part = `${practice?.state}/${practice?.phase}`;
  const partBefore = useRef(part);
  useEffect(() => {
    if (partBefore.current !== part) {
      partBefore.current = part;
      if (underWay || practice?.state === 'over') {
        haptics.heavy();
      }
    }
  }, [part, underWay, practice?.state]);
  useEffect(() => {
    if (underWay && left > 0 && left <= 3) {
      haptics.count();
    }
  }, [underWay, left]);
  return left;
}

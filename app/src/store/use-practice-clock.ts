import { useEffect, useRef, useState } from 'react';
import type { PracticeStateWithDrills } from '@/api/types-app-practice';
import { cue, prepareCues } from '@/components/cues';
import { countsUp, isUnderWay, phaseOf, secondsGone, secondsLeft, startsIn } from '@/lib/practice-runs';
import { useOnline } from './session';

// The seconds that the practice's clock shows and those until it starts, counted on by the phone. The phone sounds and
// shakes at each change and in the last three seconds, so that whoever watches the robot need not watch the clock.
export function usePracticeClock(practice: PracticeStateWithDrills): { shown: number; toStart: number } {
  const { online } = useOnline();
  const [now, setNow] = useState(() => Date.now());
  const heard = useRef({ practice, at: now });
  if (heard.current.practice !== practice) {
    heard.current = { practice, at: Date.now() };
  }
  const underWay = isUnderWay(practice);
  useEffect(prepareCues, []);
  useEffect(() => {
    // Without the field the clock stands still: it may have been stopped meanwhile.
    if (!underWay || !online) {
      return undefined;
    }
    const timer = setInterval(() => setNow(Date.now()), 100);
    return () => clearInterval(timer);
  }, [underWay, online]);
  const left = secondsLeft(practice, heard.current.at, now);
  const toStart = startsIn(practice, heard.current.at, now);

  // A target that comes on sounds too. That none is lit for a moment does not.
  const target = useRef(0);
  target.current = practice.state === 'running' ? (practice.drill?.target?.number ?? target.current) : 0;
  const part = `${practice.state}/${phaseOf(practice)}/${target.current}`;
  const before = useRef({ part, state: practice.state });
  useEffect(() => {
    if (before.current.part === part) {
      return;
    }
    const was = before.current.state;
    before.current = { part, state: practice.state };
    if (practice.state === 'running') {
      cue(was === 'running' ? 'change' : 'go');
    } else if (practice.state === 'over') {
      cue('end');
    }
  }, [part, practice.state]);
  const last = practice.state === 'countdown' ? toStart : practice.state === 'running' ? left : 0;
  useEffect(() => {
    if (last > 0 && last <= 3) {
      cue('tick');
    }
  }, [last]);
  return { shown: countsUp(practice) ? (underWay && toStart === 0 ? secondsGone(practice, heard.current.at, now) : 0) : left, toStart };
}

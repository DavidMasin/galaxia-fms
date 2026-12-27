import { useEffect, useRef } from 'react';
import { AppState } from 'react-native';

// Does something again and again while on, and at once when the person comes back to the app: from Settings, from
// joining a Wi-Fi, or from answering one of iOS's questions, which lie over the app. One round ends before the next.
export function useAgain(work: () => Promise<unknown>, everyMs: number, on: boolean): void {
  const latest = useRef(work);
  useEffect(() => {
    latest.current = work;
  });
  useEffect(() => {
    if (!on) {
      return undefined;
    }
    let timer: ReturnType<typeof setTimeout> | undefined;
    let ended = false;
    let working = false;
    const round = async () => {
      clearTimeout(timer);
      if (working || ended) {
        return;
      }
      working = true;
      await latest.current().catch(() => undefined);
      working = false;
      if (!ended) {
        timer = setTimeout(round, everyMs);
      }
    };
    timer = setTimeout(round, everyMs);
    const watching = AppState.addEventListener('change', (state) => {
      if (state === 'active') {
        round();
      }
    });
    return () => {
      ended = true;
      clearTimeout(timer);
      watching.remove();
    };
  }, [everyMs, on]);
}

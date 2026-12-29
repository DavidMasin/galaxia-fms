import { useFocusEffect } from 'expo-router';
import { useCallback, useRef, useState } from 'react';
import { AppState } from 'react-native';
import { type FieldClient, messageOf } from '@/api/client';
import { useClient } from './session';

export interface Loaded<T> {
  data: T | undefined;
  error: string | null;
  loading: boolean;
  reload: () => Promise<void>;
}

// Loads something from the field each time the screen comes to the front, and every everyMs while it is there. What
// was loaded before stays while the field does not answer, together with the error.
export function useRequest<T>(load: (client: FieldClient) => Promise<T>, key: string, everyMs = 0): Loaded<T> {
  const client = useClient();
  const [state, setState] = useState<{ key: string; data?: T; error: string | null }>({ key, error: null });
  const [loading, setLoading] = useState(false);
  const latest = useRef(load);
  latest.current = load;
  const turn = useRef(0);
  const underWay = useRef(false);

  const reload = useCallback(async () => {
    const mine = ++turn.current;
    underWay.current = true;
    setLoading(true);
    try {
      const data = await latest.current(client);
      if (mine === turn.current) {
        setState({ key, data, error: null });
      }
    } catch (error) {
      if (mine === turn.current) {
        setState((before) => ({ key, data: before.key === key ? before.data : undefined, error: messageOf(error) }));
      }
    } finally {
      if (mine === turn.current) {
        underWay.current = false;
        setLoading(false);
      }
    }
  }, [client, key]);

  useFocusEffect(useCallback(() => {
    reload();
    const timer = everyMs > 0 ? setInterval(() => {
      // On a slow Wi-Fi an answer takes longer than this; asking anew each time would throw every one of them away.
      if (AppState.currentState !== 'background' && !underWay.current) {
        reload();
      }
    }, everyMs) : undefined;
    return () => {
      clearInterval(timer);
      turn.current++;
    };
  }, [reload, everyMs]));

  return { data: state.key === key ? state.data : undefined, error: state.error, loading, reload };
}

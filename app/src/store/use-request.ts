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
  const [state, setState] = useState<{ key: string; client: FieldClient; data?: T; error: string | null }>({ key, client, error: null });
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
        setState({ key, client, data, error: null });
      }
    } catch (error) {
      if (mine === turn.current) {
        setState((before) => ({
          key, client, data: before.key === key && before.client === client ? before.data : undefined, error: messageOf(error),
        }));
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

  // What another field has said is not this one's.
  const mine = state.key === key && state.client === client;
  return { data: mine ? state.data : undefined, error: state.client === client ? state.error : null, loading, reload };
}

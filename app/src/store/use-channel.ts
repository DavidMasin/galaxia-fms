import { useFocusEffect } from 'expo-router';
import { useCallback, useRef, useState } from 'react';
import { AppState } from 'react-native';
import type { FieldSocket } from '@/api/client';
import { parseAnswer } from '@/api/lists';
import { useClient } from './session';

export interface Channel {
  connected: boolean;
  send: (type: string, data?: unknown) => boolean;
}

// Keeps one of the FMS's panel websockets open while the screen is in front. A panel counts as present for the head
// referee only while it is connected, so it must close when the screen is left.
export function useChannel(path: string, onMessage: (type: string, data: unknown) => void): Channel {
  const client = useClient();
  const [connected, setConnected] = useState(false);
  const socket = useRef<FieldSocket | null>(null);
  const latest = useRef(onMessage);
  latest.current = onMessage;

  useFocusEffect(useCallback(() => {
    let open = true;
    let wait = 300;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const connect = () => {
      const current = client.socket(path);
      socket.current = current;
      current.onopen = () => {
        wait = 300;
        setConnected(true);
      };
      current.onmessage = (event) => {
        if (socket.current !== current) {
          return;
        }
        try {
          const message = parseAnswer(String(event.data)) as { type: string; data: unknown };
          latest.current(message.type, message.data);
        } catch {
          // Not a message of the FMS.
        }
      };
      current.onclose = () => {
        if (socket.current === current && open) {
          setConnected(false);
          timer = setTimeout(connect, wait);
          wait = Math.min(4000, wait * 2);
        }
      };
    };
    connect();
    const appState = AppState.addEventListener('change', (state) => {
      if (state === 'active' && socket.current !== null && socket.current.readyState > 1) {
        clearTimeout(timer);
        connect();
      }
    });
    return () => {
      open = false;
      clearTimeout(timer);
      appState.remove();
      socket.current?.close();
      socket.current = null;
      setConnected(false);
    };
  }, [client, path]));

  const send = useCallback((type: string, data?: unknown) => {
    if (socket.current?.readyState !== 1) {
      return false;
    }
    socket.current.send(JSON.stringify({ type, data }));
    return true;
  }, []);
  return { connected, send };
}

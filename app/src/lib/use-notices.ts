import { type Href, router } from 'expo-router';
import { useCallback, useEffect, useSyncExternalStore } from 'react';
import { AppState } from 'react-native';
import type { FieldNotices } from '@/api/types-alerts';
import { useClient, useLive, useSession } from '@/store/session';
import { newestId, noticePage, unseen } from './notices';
import { hearLocked, leftField, onPressed, shownInApp } from './notices-phone';

// What was looked at on this phone since the app opened, by field: at once, and also for whoever has no account.
const seenHere = new Map<string, number>();
const listeners = new Set<() => void>();
const subscribe = (listener: () => void) => {
  listeners.add(listener);
  return () => listeners.delete(listener);
};

export interface Notices {
  // Undefined until the field has sent them, and always with an older Galaxia, which has none.
  field: FieldNotices | undefined;
  // How many are new to this person. For the row under More, and a number at the tab.
  count: number;
  seen: number;
  look: () => void;
}

export function useNotices(): Notices {
  const field = useLive('notices');
  const id = useSession().field?.id ?? '';
  const client = useClient();
  const here = useSyncExternalStore(subscribe, () => seenHere.get(id) ?? 0);
  const seen = Math.max(here, field?.seen ?? 0);
  const newest = field === undefined ? 0 : newestId(field.notices);
  const look = useCallback(() => {
    if (newest > seen) {
      seenHere.set(id, newest);
      listeners.forEach((listener) => listener());
      client.post('/api/v1/notices/seen', { id: newest }).catch(() => undefined);
    }
  }, [client, id, newest, seen]);
  return { field, count: field === undefined ? 0 : unseen(field, here).length, seen, look };
}

// Keeps the phone's own notices and the number on the app's icon in step with the open app, and opens the screen of one
// that is pressed. Used once, inside the tabs, so only where somebody is signed in.
export function usePhoneNotices(): void {
  const { field, count } = useNotices();
  const id = useSession().field?.id;
  const client = useClient();
  const known = field !== undefined && id !== undefined;
  useEffect(() => {
    if (!known) {
      return undefined;
    }
    const tell = () => {
      if (AppState.currentState === 'active') {
        shownInApp(count).catch(() => undefined);
      }
    };
    tell();
    const watching = AppState.addEventListener('change', tell);
    return () => watching.remove();
  }, [known, count]);
  useEffect(() => {
    if (known) {
      hearLocked(client).catch(() => undefined); // Only the screen "Notices on this phone" says how it went.
    }
  }, [known, client]);
  useEffect(() => onPressed((kind) => router.navigate(noticePage(kind) as Href)), []);
  useEffect(() => {
    if (id === undefined) {
      return undefined;
    }
    return () => {
      leftField(id).catch(() => undefined); // What is on the icon was for whoever was here.
    };
  }, [id]);
}

// Which field the phone is on and who is signed in there.

import * as Device from 'expo-device';
import {
  createContext, type ReactNode, useCallback, useContext, useEffect, useMemo, useRef, useState, useSyncExternalStore,
} from 'react';
import { AppState, Platform } from 'react-native';
import { FieldClient, FieldError } from '@/api/client';
import { DemoClient } from '@/api/demo-client';
import { fieldLink } from '@modules/field-link';
import type { Account, FieldInfo, LiveMessages } from '@/api/types';
import { demoSaved } from '@/lib/demo';
import { resetAppRobotDemo } from '@/lib/demo/app-robot';
import { may, type Permission } from '@/lib/permissions';
import { SameField } from '@/lib/same-field';
import { stopTimeoutMs } from '@/lib/stop';
import { orAfter } from '@/lib/time';
import { untilRead } from '@/lib/until-read';
import { t } from '@/strings';
import { freeColor } from '@/theme/field-colors';
import { LiveField, type LiveKey } from './live';
import { keepApart, readFields, readToken, type SavedField, writeFields, writeToken } from './storage';

interface Session {
  ready: boolean;
  // The phone does not give out what the app has kept, as while it is locked. Until it does, ready stays false.
  shut: boolean;
  fields: SavedField[];
  field: SavedField | null;
  client: FieldClient | null;
  live: LiveField | null;
  account: Account | null;
  permissions: string[] | null;
  // See isOpen.
  open: boolean;
  // Another field answered at the address of this one.
  otherField: FoundField | null;
  signedOut: boolean;
  // Whether this is the demo field: made up, and without any way to a network. It takes the place of the client and of
  // the live connection, so no screen has to know.
  demo: boolean;
  startDemo: () => void;
  leaveDemo: () => void;
  // scanned says that the certificate comes from the field's own screen. Another one than before is only taken then.
  addField: (host: string, info: FoundField, scanned?: boolean) => Promise<SavedField>;
  chooseField: (field: SavedField) => Promise<boolean>;
  forgetField: (field: SavedField) => Promise<void>;
  // The computer of the field in use has another address now. Only for one that has shown the field's certificate there.
  moveField: (host: string) => void;
  signedIn: (field: SavedField, token: string, account: Account) => Promise<void>;
  signOut: () => Promise<void>;
  refreshAccount: () => Promise<void>;
}

const SessionContext = createContext<Session | null>(null);

const everything: string[] = ['*'];

export function deviceName(): string {
  return Device.deviceName ?? Device.modelName ?? 'Phone';
}

// A field that has answered, with the hash of the certificate it did that with. '' is a field without accounts, or any
// field in a browser.
export interface FoundField extends FieldInfo { cert: string }

// Asks an address which field it is, without telling it anything about who asks. With the certificate the field is
// known by, nobody else can answer. Without, whoever answers first is believed, and it is that certificate from then on.
//
// A field that has shown its certificate is there, and gets longer: the first connection of a phone can take seconds.
export async function askField(host: string, known = '', limitMs?: number): Promise<FoundField> {
  const timeoutMs = limitMs ?? 4000;
  let cert = known;
  let timeLeft = limitMs ?? 8000;
  let slow = false;
  if (cert === '' && Platform.OS !== 'web') {
    const start = Date.now();
    // Something that does not speak HTTPS may still be a Galaxia from before accounts. That says so at once, so a computer
    // that let the time pass is not given as much again.
    cert = await orAfter(timeoutMs, '', fieldLink?.askCertificate(host, timeoutMs).catch(() => '') ?? Promise.resolve(''));
    if (cert === '') {
      const took = Date.now() - start;
      timeLeft = Math.max(500, timeoutMs - took);
      slow = took >= timeoutMs - 100;
    }
  }
  const client = new FieldClient(host, null, cert);
  try {
    const info = await client.get<FieldInfo>('/api/v1/field', timeLeft);
    if (typeof info?.id !== 'string' || info.id === '') {
      throw new FieldError(200, t.errors.notGalaxia);
    }
    if (cert === '' && Platform.OS !== 'web') {
      // Only a computer that refuses HTTPS at once has none. On a bad Wi-Fi the way there may just have taken too long.
      throw new FieldError(0, slow ? t.errors.noAnswer : t.errors.notEncrypted);
    }
    return { ...info, cert };
  } catch (error) {
    if (!(error instanceof FieldError) || error.status !== 404) {
      throw error;
    }
  }
  // A Galaxia from before accounts knows nothing of the app either: every screen would stay empty.
  if (cert !== '' || !(await client.get('/api/v1/auth', timeLeft).then(() => true, () => false))) {
    throw new FieldError(404, t.errors.notGalaxia);
  }
  throw new FieldError(404, t.errors.oldGalaxia);
}

// Saved by an earlier build of the app, which took a Galaxia from before accounts for a field that lets everybody in.
export const isOpen = (field: { id: string }) => field.id.startsWith('open:');

// A field saved by an app from before HTTPS: anybody on the Wi-Fi may have seen its token, so it is not used again.
const isUnproven = (field: SavedField) => !field.cert && !isOpen(field) && Platform.OS !== 'web';

// Until the person comes back to the app, or a moment later.
function untilActive(): Promise<void> {
  return new Promise((resolve) => {
    const go = () => {
      clearTimeout(timer);
      watching.remove();
      resolve();
    };
    const timer = setTimeout(go, 1000);
    const watching = AppState.addEventListener('change', (state) => state === 'active' && go());
  });
}

export function SessionProvider({ children }: { children: ReactNode }) {
  const [ready, setReady] = useState(false);
  const [shut, setShut] = useState(false);
  const [fields, setFields] = useState<SavedField[]>([]);
  const [field, setField] = useState<SavedField | null>(null);
  const [token, setToken] = useState<string | null>(null);
  const [account, setAccount] = useState<Account | null>(null);
  const [otherField, setOtherField] = useState<FoundField | null>(null);
  const [signedOut, setSignedOut] = useState(false);
  const [demo, setDemo] = useState<DemoClient | null>(null);
  const known = useRef<SavedField[]>([]);

  const keep = useCallback(async (next: SavedField[]) => {
    known.current = [...next].sort((a, b) => b.usedAt - a.usedAt);
    setFields(known.current);
    await writeFields(known.current);
  }, []);

  const leaveDemo = useCallback(() => {
    keepApart(false);
    setDemo(null);
  }, []);
  // The phone leaves the field it was on first, and only a person who picks a field again goes back to one.
  const startDemo = useCallback(() => {
    keepApart(true);
    setOtherField(null);
    setAccount(null);
    setField(null);
    setToken(null);
    setSignedOut(false);
    resetAppRobotDemo();
    setDemo(new DemoClient());
  }, []);

  const enter = useCallback(async (next: SavedField): Promise<boolean> => {
    const used = { ...next, usedAt: Date.now() };
    await keep([used, ...known.current.filter((other) => other.id !== next.id)]);
    if (isUnproven(used)) {
      await writeToken(used.id, null);
    }
    const saved = isOpen(used) ? null : await readToken(used.id);
    leaveDemo();
    setOtherField(null);
    setAccount(null);
    setField(used);
    setToken(saved);
    setSignedOut(false);
    return saved !== null || isOpen(used);
  }, [keep, leaveDemo]);

  useEffect(() => {
    (async () => {
      // Nothing is shown before this has worked: adding a field to a list that could not be read would forget all others.
      known.current = await untilRead(readFields, untilActive, () => setShut(true));
      setShut(false);
      try {
        setFields(known.current);
        if (known.current.length > 0) {
          await enter(known.current[0]);
        }
      } finally {
        // Whatever the keychain says about the token: without this the app would show nothing but its first picture for ever.
        setReady(true);
      }
    })();
  }, [enter]);

  const open = field !== null && isOpen(field);
  const active = field !== null && (open || token !== null);

  const fieldClient = useMemo(() => {
    if (field === null) {
      return null;
    }
    const made = new FieldClient(field.host, token, field.cert ?? '');
    // The token goes only to the field it is from: whoever has the address now is asked first.
    made.sameField = new SameField(async () => {
      let info: FoundField;
      try {
        info = await askField(field.host, field.cert, stopTimeoutMs);
      } catch (error) {
        if (!(error instanceof FieldError) || !error.otherCertificate) {
          throw error;
        }
        // Somebody else has the address: who that says to be is only for the screen.
        info = await askField(field.host, '', stopTimeoutMs);
      }
      const same = info.id === field.id && info.cert === (field.cert ?? '');
      setOtherField(same ? null : info);
      return same;
    });
    return made;
  }, [field, token]);
  const client = demo ?? fieldClient;

  const signOutHere = useCallback(async (of: SavedField, byField: boolean) => {
    await writeToken(of.id, null);
    setToken(null);
    setAccount(null);
    setSignedOut(byField);
  }, []);

  const keepAccount = useCallback(async ({ permissions, role }: Account) => {
    await keep(known.current.map((other) => (other.id === field?.id ? { ...other, permissions, role } : other)));
  }, [field, keep]);

  const refreshAccount = useCallback(async () => {
    if (client === null || client.token === null) {
      return;
    }
    const answer = await client.get<{ account: Account | null }>('/api/v1/auth');
    if (answer.account) {
      setAccount(answer.account);
      await keepAccount(answer.account);
    }
  }, [client, keepAccount]);

  const live = useMemo(
    () => (client !== null && (active || demo !== null) ? new LiveField(client) : null), [client, active, demo],
  );

  useEffect(() => {
    if (client === null || live === null) {
      return undefined;
    }
    client.onSignedOut = () => {
      if (field !== null) {
        signOutHere(field, true);
      }
    };
    live.start();
    // The role can change while the app is away; the field's word about it comes with every new connection.
    let wasOnline = false;
    const stopWatching = live.subscribe(() => {
      if (live.online && !wasOnline) {
        refreshAccount().catch(() => undefined);
      }
      wasOnline = live.online;
    });
    return () => {
      client.onSignedOut = () => undefined;
      stopWatching();
      live.stop();
    };
  }, [client, field, live, refreshAccount, signOutHere]);

  const keptPermissions = token === null ? null : fields.find((other) => other.id === field?.id)?.permissions;
  const value: Session = {
    ready, shut, fields, client, live, open, otherField, signedOut, startDemo, leaveDemo,
    demo: demo !== null,
    field: demo === null ? field : demoSaved,
    account: demo === null ? account : demo.demo.recorded.auth.account,
    permissions: demo !== null ? demo.demo.recorded.auth.account.permissions : open ? everything : (account?.permissions ?? keptPermissions ?? null),
    addField: async (host, info, scanned = false) => {
      const before = known.current.find((other) => other.id === info.id);
      if (before?.cert && before.cert !== info.cert) {
        if (!scanned) {
          throw new FieldError(0, t.errors.otherCertificate);
        }
        // Anybody can show a code with this field's id, so whoever is behind it does not get the account's token.
        await writeToken(info.id, null);
      }
      // Most fields have the same address. Each is known by its certificate, so one does not push the other out.
      const others = known.current.filter((other) => other.id !== info.id && (other.host !== host || other.cert));
      const added = {
        id: info.id, name: info.name || t.connect.unnamedField, host, usedAt: Date.now(), cert: info.cert,
        scanned: scanned || (before?.scanned === true && before.cert === info.cert),
        color: before?.color ?? freeColor(others.map((other) => other.color)),
      };
      await keep([added, ...others]);
      return added;
    },
    chooseField: enter,
    moveField: (host) => {
      // A sign-in goes on: the token is for this certificate, whatever its address.
      if (field?.cert && demo === null) {
        setOtherField(null);
        setField({ ...field, host });
        keep(known.current.map((other) => (other.id === field.id ? { ...other, host } : other))).catch(() => undefined);
      }
    },
    forgetField: async (gone) => {
      await writeToken(gone.id, null);
      await keep(known.current.filter((other) => other.id !== gone.id));
      if (field?.id === gone.id) {
        setField(null);
        setToken(null);
        setAccount(null);
      }
    },
    signedIn: async (of, newToken, newAccount) => {
      await writeToken(of.id, newToken);
      await enter({ ...of, permissions: newAccount.permissions, role: newAccount.role });
      setAccount(newAccount);
    },
    signOut: async () => {
      if (demo !== null) {
        leaveDemo();
        return;
      }
      if (field !== null && client !== null) {
        // The field removes the session if it can be reached; the phone forgets it in any case.
        await client.post('/api/v1/auth/logout').catch(() => undefined);
        await signOutHere(field, false);
      }
    },
    refreshAccount,
  };
  return <SessionContext.Provider value={value}>{children}</SessionContext.Provider>;
}

export function useSession(): Session {
  const session = useContext(SessionContext);
  if (session === null) {
    throw new Error('useSession needs a SessionProvider');
  }
  return session;
}

export function useMay(permission: Permission): boolean {
  return may(useSession().permissions, permission);
}

// The field's client on screens that are only there while somebody is signed in.
export function useClient(): FieldClient {
  const { client } = useSession();
  return useMemo(() => client ?? new FieldClient('0.0.0.0:1', null, ''), [client]);
}

const nothing = () => () => undefined;

export function useLive<K extends LiveKey>(key: K): LiveMessages[K] | undefined {
  const { live } = useSession();
  return useSyncExternalStore(live?.subscribe ?? nothing, () => live?.get(key), () => undefined);
}

export function useOnline(): { online: boolean; everOnline: boolean } {
  const { live } = useSession();
  const online = useSyncExternalStore(live?.subscribe ?? nothing, () => live?.online ?? false, () => false);
  const everOnline = useSyncExternalStore(live?.subscribe ?? nothing, () => live?.everOnline ?? false, () => false);
  return { online, everOnline };
}

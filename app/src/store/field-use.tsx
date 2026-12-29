import { createContext, type ReactNode, useContext, useEffect, useState } from 'react';
import { AppState } from 'react-native';
import { FieldError } from '@/api/client';
import { type FieldUse, readUse } from '@/lib/field-use';
import { useClient, useOnline, useSession } from './session';
import { readFieldUse, writeFieldUse } from './storage';

const UseContext = createContext<FieldUse>('');
const askEveryMs = 30000;

// What the field is used for. The phone remembers it, so that the tabs do not change a moment after the app opens.
export function FieldUseProvider({ children }: { children: ReactNode }) {
  const client = useClient();
  const { field } = useSession();
  const { online } = useOnline();
  const id = field?.id;
  const [known, setKnown] = useState<{ id: string; use: FieldUse } | null>(null);
  useEffect(() => {
    if (id !== undefined) {
      readFieldUse(id).then((use) => setKnown((now) => (now?.id === id ? now : { id, use })), () => undefined);
    }
  }, [id]);
  useEffect(() => {
    if (id === undefined || !online) {
      return undefined;
    }
    let ended = false;
    const learn = (use: FieldUse) => {
      if (!ended) {
        setKnown((now) => (now?.id === id && now.use === use ? now : { id, use }));
        writeFieldUse(id, use).catch(() => undefined);
      }
    };
    const ask = () => {
      if (AppState.currentState === 'background') {
        return;
      }
      client.get<{ use?: string }>('/api/v1/field-use').then(
        (answer) => learn(readUse(answer?.use)),
        // An older Galaxia. When nothing answers, what was known stays.
        (error) => error instanceof FieldError && error.status === 404 && learn(''),
      );
    };
    ask();
    const timer = setInterval(ask, askEveryMs);
    return () => {
      ended = true;
      clearInterval(timer);
    };
  }, [client, id, online]);
  return <UseContext.Provider value={known !== null && known.id === id ? known.use : ''}>{children}</UseContext.Provider>;
}

export const useFieldUse = () => useContext(UseContext);

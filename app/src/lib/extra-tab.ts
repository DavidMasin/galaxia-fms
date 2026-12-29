import { useEffect, useState } from 'react';
import { hasProgramming } from '@/lib/programming';
import { useClient, useMay, useOnline, useSession } from '@/store/session';
import { readHasProgramming, writeHasProgramming } from '@/store/storage';

const askEveryMs = 30000;

// Whether the field has what the programming team's screens show. An older Galaxia has none of it. The phone remembers
// it, so that the tabs do not change a moment after the app opens, and it stays while the field does not answer.
export function useProgrammingTab(): boolean {
  const client = useClient();
  const { field } = useSession();
  const { online } = useOnline();
  const mayRobot = useMay('robot');
  const mayLetIn = useMay('let_in');
  const id = field?.id;
  const [known, setKnown] = useState<{ id: string; has: boolean } | null>(null);
  useEffect(() => {
    if (id !== undefined) {
      readHasProgramming(id).then((has) => setKnown((now) => (now?.id === id ? now : { id, has })), () => undefined);
    }
  }, [id]);
  useEffect(() => {
    if (id === undefined || !online) {
      return undefined;
    }
    let ended = false;
    const ask = () => {
      hasProgramming(client, mayRobot, mayLetIn).then((has) => {
        if (!ended) {
          setKnown((now) => (now?.id === id && now.has === has ? now : { id, has }));
          writeHasProgramming(id, has).catch(() => undefined);
        }
      }, () => undefined);
    };
    ask();
    const timer = setInterval(ask, askEveryMs);
    return () => {
      ended = true;
      clearInterval(timer);
    };
  }, [client, id, online, mayRobot, mayLetIn]);
  return known !== null && known.id === id && known.has;
}

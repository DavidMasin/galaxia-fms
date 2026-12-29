import { useEffect, useState } from 'react';
import { hasProgramming } from '@/lib/programming';
import { useClient, useMay, useOnline } from '@/store/session';

const askEveryMs = 30000;

// Whether the field has what the programming team's screens show. An older Galaxia has none of it. What was known stays
// while the field does not answer.
export function useProgrammingTab(): boolean {
  const client = useClient();
  const { online } = useOnline();
  const mayRobot = useMay('robot');
  const mayLetIn = useMay('let_in');
  const [has, setHas] = useState(false);
  useEffect(() => {
    if (!online) {
      return undefined;
    }
    let ended = false;
    const ask = () => {
      hasProgramming(client, mayRobot, mayLetIn).then((answer) => !ended && setHas(answer), () => undefined);
    };
    ask();
    const timer = setInterval(ask, askEveryMs);
    return () => {
      ended = true;
      clearInterval(timer);
    };
  }, [client, online, mayRobot, mayLetIn]);
  return has;
}

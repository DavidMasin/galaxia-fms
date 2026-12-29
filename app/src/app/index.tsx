import { type Href, Redirect } from 'expo-router';
import { useEffect, useState } from 'react';
import { firstPage } from '@/lib/field-use';
import { useSession } from '@/store/session';
import { readFieldUse, readHasProgramming } from '@/store/storage';

export default function Start() {
  const { field, live } = useSession();
  const [first, setFirst] = useState<ReturnType<typeof firstPage> | null>(null);
  const id = field?.id;
  useEffect(() => {
    if (id !== undefined) {
      // As the phone remembers it: asking the field would keep the app closed until it answers.
      Promise.all([readFieldUse(id), readHasProgramming(id)])
        .then(([use, programming]) => setFirst(firstPage(use, programming)), () => setFirst('/field'));
    }
  }, [id]);
  if (live === null) {
    return <Redirect href={field === null ? '/fields' : '/login'} />;
  }
  return first === null ? null : <Redirect href={first as Href} />;
}

import { type Href, Redirect } from 'expo-router';
import { useEffect, useState } from 'react';
import { useProgrammingTab } from '@/lib/extra-tab';
import { type FieldUse, firstPage } from '@/lib/field-use';
import { useSession } from '@/store/session';
import { readFieldUse } from '@/store/storage';

export default function Start() {
  const { field, live } = useSession();
  const programming = useProgrammingTab();
  const [use, setUse] = useState<FieldUse | null>(null);
  const id = field?.id;
  useEffect(() => {
    if (id !== undefined) {
      readFieldUse(id).then(setUse, () => setUse(''));
    }
  }, [id]);
  if (live === null) {
    return <Redirect href={field === null ? '/fields' : '/login'} />;
  }
  return use === null ? null : <Redirect href={firstPage(use, programming) as Href} />;
}

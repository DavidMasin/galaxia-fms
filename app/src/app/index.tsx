import { type Href, Redirect } from 'expo-router';
import { useEffect, useState } from 'react';
import { rememberedFirst } from '@/lib/enter-field';
import type { FirstScreen } from '@/lib/first-screen';
import { useSession } from '@/store/session';

export default function Start() {
  const { field, live } = useSession();
  const [first, setFirst] = useState<FirstScreen | null>(null);
  const id = field?.id;
  const role = field?.role;
  useEffect(() => {
    if (id !== undefined) {
      rememberedFirst({ id, role }).then(setFirst);
    }
  }, [id, role]);
  if (live === null) {
    return <Redirect href={field === null ? '/fields' : '/login'} />;
  }
  return first === null ? null : <Redirect href={first as Href} />;
}

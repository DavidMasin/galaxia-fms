import { Redirect } from 'expo-router';
import { useSession } from '@/store/session';

export default function Start() {
  const { field, live } = useSession();
  if (live !== null) {
    return <Redirect href="/field" />;
  }
  return <Redirect href={field === null ? '/fields' : '/login'} />;
}

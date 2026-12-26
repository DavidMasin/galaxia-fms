// Who is signed in to the field now, and where. An account's own screen signs it out.

import { router } from 'expo-router';
import type { Account } from '@/api/types';
import { Empty, List, Notice, Row, Screen, Section } from '@/components/ui';
import { ago } from '@/lib/words';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';

interface Device { address: string; username: string; name: string; team: number; lastSeenAt: string | null }

export default function SignedIn() {
  const { data, error, loading, reload } = useRequest(async (client) => {
    const [devices, accounts] = await Promise.all([
      client.get<{ devices: Device[] }>('/api/v1/auth/devices'), client.get<{ accounts: Account[] }>('/api/v1/accounts'),
    ]);
    return { devices: devices.devices, accounts: accounts.accounts };
  }, 'signedIn', 10000);
  // A phone and the pages it opened are signed in apart, at one address: that is one person at one place.
  const places = new Map<string, Device>();
  for (const device of data?.devices ?? []) {
    const key = `${device.username.toLowerCase()} ${device.address}`;
    if ((places.get(key)?.lastSeenAt ?? '') <= (device.lastSeenAt ?? '')) {
      places.set(key, device);
    }
  }
  const newestFirst = [...places].sort(([, a], [, b]) => (b.lastSeenAt ?? '').localeCompare(a.lastSeenAt ?? ''));
  return (
    <Screen id="signedIn" onRefresh={reload}>
      {data !== undefined && error !== null && <Notice text={error} />}
      {newestFirst.length === 0
        ? <Empty text={t.signedIn.none} loading={loading && data === undefined} error={data ? null : error} onRetry={reload} />
        : (
          <Section note={t.signedIn.note}>
            <List>
              {newestFirst.map(([key, device]) => {
                const account = data?.accounts.find((one) => one.username.toLowerCase() === device.username.toLowerCase());
                return (
                  <Row
                    key={key} title={device.name || device.username} icon="person"
                    detail={[device.address, account?.roleName, device.team > 0 ? t.account.team(device.team) : ''].filter(Boolean).join(', ')}
                    value={ago(device.lastSeenAt)}
                    onPress={account && (() => router.push({ pathname: '/more/accounts/[id]', params: { id: account.id } }))}
                  />
                );
              })}
            </List>
          </Section>
        )}
    </Screen>
  );
}

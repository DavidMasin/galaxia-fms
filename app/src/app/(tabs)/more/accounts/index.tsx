import { router } from 'expo-router';
import type { Account } from '@/api/types';
import { Button, Empty, List, Notice, Row, Screen, Section } from '@/components/ui';
import { ago } from '@/lib/words';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';

export default function Accounts() {
  const { data, error, loading, reload } = useRequest<{ accounts: Account[] }>((client) => client.get('/api/v1/accounts'), 'accounts');
  const accounts = data?.accounts ?? [];
  const open = (id: number | 'new') => router.push({ pathname: '/more/accounts/[id]', params: { id } });
  const waiting = accounts.filter((account) => account.pending);
  const row = (account: Account) => (
    <Row
      key={account.id} testID={`account.${account.username}`} title={account.name || account.username} icon="person"
      detail={[account.username, account.team > 0 ? t.account.team(account.team) : '', account.pending ? '' : ago(account.lastSeenAt)].filter(Boolean).join(', ')}
      value={account.disabled ? t.accounts.off : account.ended ? t.ends.ended : account.roleName} valueTone={account.disabled || account.ended ? 'warn' : 'muted'} onPress={() => open(account.id)}
    />
  );
  return (
    <Screen id="accounts" onRefresh={reload}>
      {data !== undefined && error !== null && <Notice text={error} />}
      {waiting.length > 0 && <Section title={t.accounts.waiting}><List>{waiting.map(row)}</List></Section>}
      {accounts.length === 0
        ? <Empty text={t.accounts.none} loading={loading && data === undefined} error={data ? null : error} onRetry={reload} />
        : <List>{accounts.filter((account) => !account.pending).map(row)}</List>}
      <Button title={t.accounts.invite} icon="invite" kind="primary" onPress={() => router.push('/more/invites')} testID="accounts.invite" />
      <Button title={t.accounts.add} icon="plus" onPress={() => open('new')} testID="accounts.add" />
    </Screen>
  );
}

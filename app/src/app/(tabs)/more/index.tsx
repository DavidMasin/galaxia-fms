import { type Href, router } from 'expo-router';
import { useState } from 'react';
import { Button, List, Notice, Row, Screen, Section, useAction } from '@/components/ui';
import { loadAccess } from '@/lib/access';
import { useProgrammingTab } from '@/lib/extra-tab';
import { withoutEvent } from '@/lib/field-use';
import type { Permission } from '@/lib/permissions';
import { loadFilms } from '@/lib/recordings';
import { useNotices } from '@/lib/use-notices';
import { webPages } from '@/lib/web-pages';
import { useFieldUse } from '@/store/field-use';
import { useClient, useMay, useSession } from '@/store/session';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';
import { alertWords } from '@/strings/alerts';
import { f } from '@/strings/recordings';

// The FMS's own pages for what is set up once and seldom changed. They open signed in, in the app.

export default function MoreScreen() {
  const { field, account, open, permissions } = useSession();
  const notices = useNotices();
  const aside = withoutEvent(useFieldUse());
  const mayDevices = useMay('devices');
  const mayAccounts = useMay('accounts');
  const mayRun = useMay('run_matches');
  const mayStop = useMay('stop');
  const mayMode = useMay('field_mode');
  const maySettings = useMay('settings');
  const client = useClient();
  const { run, busy, error } = useAction();
  // An older Galaxia has no such page, and then there is no row for it.
  const access = useRequest(async (c) => (mayAccounts && !open ? loadAccess(c) : null), `access-${mayAccounts}-${open}`);
  const asking = access.data?.network?.asking?.length ?? 0;
  const programming = useProgrammingTab();
  const films = useRequest(loadFilms, 'films-there');
  const [backup, setBackup] = useState<string | null>(null);
  const may = (permission: Permission) => permissions?.includes('*') || permissions?.includes(permission);
  const pages = webPages.filter((page) => may(page.needs));
  return (
    <Screen id="more">
      <List>
        {!open && (
          <Row
            title={account?.name || account?.username || t.titles.more.account} detail={account?.roleName} icon="person"
            iconTone="brand" testID="more.account" onPress={() => router.push('/more/account')}
          />
        )}
        <Row title={t.more.fields} detail={`${field?.name ?? ''}, ${field?.host ?? ''}`} icon="field" testID="more.fields" onPress={() => router.push('/fields')} />
        {/* Not with an older Galaxia, which keeps none. */}
        {notices.field !== undefined && (
          <Row
            title={alertWords.title} value={notices.count > 0 ? alertWords.isNew(notices.count) : ''} valueTone="warn" icon="bell"
            testID="more.notices" onPress={() => router.push('/more/notices' as Href)}
          />
        )}
      </List>
      <Section title={t.more.field}>
        <List>
          <Row title={t.titles.more.devices} icon="devices" testID="more.devices" onPress={() => router.push('/more/devices')} />
          {(mayDevices || mayRun || mayStop) && (
            <Row title={t.titles.more.automations} icon="automation" testID="more.automations" onPress={() => router.push('/more/automations')} />
          )}
          <Row title={t.titles.more.cameras} icon="camera" testID="more.cameras" onPress={() => router.push('/more/cameras')} />
          <Row title={t.titles.more.mode} icon="mode" testID="more.mode" onPress={() => router.push('/more/mode')} />
          {mayMode && !open && <Row title={t.titles.more.health} icon="network" testID="more.health" onPress={() => router.push('/more/health')} />}
          <Row title={t.titles.more.timer} icon="timer" testID="more.timer" onPress={() => router.push('/more/timer')} />
          {aside && (
            <Row title={t.drive.tournament} detail={t.drive.tournamentDetail} icon="trophy" testID="more.tournament" onPress={() => router.push('/event')} />
          )}
          {/* Last, as it comes a moment later: it must not push another row under the finger. */}
          {programming && <Row title={t.titles.more.programming} icon="robot" testID="more.programming" onPress={() => router.push('/more/programming')} />}
          {films.data != null && <Row title={f.title} detail={f.detail} icon="film" testID="more.films" onPress={() => router.push('/more/recordings' as Href)} />}
        </List>
      </Section>
      {mayAccounts && !open && (
        <Section title={t.more.people}>
          <List>
            <Row title={t.titles.more.accounts} icon="people" testID="more.accounts" onPress={() => router.push('/more/accounts')} />
            <Row title={t.titles.more.invites} icon="invite" testID="more.invites" onPress={() => router.push('/more/invites')} />
            <Row title={t.titles.more['signed-in']} icon="devices" testID="more.signedIn" onPress={() => router.push('/more/signed-in')} />
            <Row title={t.titles.more.audit} icon="log" testID="more.audit" onPress={() => router.push('/more/audit')} />
            {/* Last, as it comes a moment later: it must not push another row under the finger. */}
            {access.data != null && (
              <Row
                title={t.titles.more.access} icon="shield" testID="more.access" value={asking > 0 ? `${t.access.waiting}: ${asking}` : ''}
                valueTone="warn" onPress={() => router.push('/more/access')}
              />
            )}
          </List>
        </Section>
      )}
      {pages.length > 0 && (
        <Section title={t.more.setUp} note={t.more.setUpNote}>
          <List>
            {pages.map((page) => (
              <Row
                key={page.path} title={page.name} testID={`page.${page.path.split('/').pop()}`}
                onPress={() => router.push({ pathname: '/more/web', params: { path: page.path } })}
              />
            ))}
          </List>
        </Section>
      )}
      {maySettings && (
        <Section title={t.backup.title} note={t.backup.note}>
          <Button
            title={t.backup.save} icon="save" busy={busy === 'backup'} testID="more.backup"
            onPress={() => run('backup', async () => setBackup((await client.post<{ path: string }>('/api/v1/backup')).path))}
          />
          {error !== null && <Notice text={error} testID="more.backup.error" />}
          {error === null && backup !== null && <Notice tone="good" title={t.backup.saved} text={backup} testID="more.backup.saved" />}
        </Section>
      )}
      <List>
        <Row title={t.titles.more.about} icon="info" testID="more.about" onPress={() => router.push('/more/about')} />
      </List>
    </Screen>
  );
}

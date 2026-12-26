import { router } from 'expo-router';
import { List, Row, Screen, Section } from '@/components/ui';
import type { Permission } from '@/lib/permissions';
import { useMay, useSession } from '@/store/session';
import { t } from '@/strings';

// The FMS's own pages for what is set up once and seldom changed. They open signed in, in the app.
const webPages: { path: string; name: string; needs: Permission }[] = [
  { path: '/setup/settings', name: t.more.pages.settings, needs: 'settings' },
  { path: '/setup/games', name: t.more.pages.games, needs: 'settings' },
  { path: '/setup/schedule', name: t.more.pages.schedule, needs: 'settings' },
  { path: '/setup/breaks', name: t.more.pages.breaks, needs: 'settings' },
  { path: '/setup/displays', name: t.more.pages.displays, needs: 'displays' },
  { path: '/setup/lower_thirds', name: t.more.pages.lowerThirds, needs: 'displays' },
  { path: '/setup/sponsor_slides', name: t.more.pages.sponsors, needs: 'settings' },
  { path: '/setup/awards', name: t.more.pages.awards, needs: 'settings' },
  { path: '/setup/judging', name: t.more.pages.judging, needs: 'settings' },
  { path: '/setup/field_testing', name: t.more.pages.fieldTesting, needs: 'settings' },
  { path: '/setup/lighting', name: t.more.pages.lighting, needs: 'lighting' },
  { path: '/setup/obs', name: t.more.pages.obs, needs: 'settings' },
  { path: '/setup/webhooks', name: t.more.pages.webhooks, needs: 'settings' },
];

export default function MoreScreen() {
  const { field, account, open, permissions } = useSession();
  const mayDevices = useMay('devices');
  const mayAccounts = useMay('accounts');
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
      </List>
      <Section title={t.more.field}>
        <List>
          <Row title={t.titles.more.devices} icon="devices" testID="more.devices" onPress={() => router.push('/more/devices')} />
          {mayDevices && (
            <Row title={t.titles.more.automations} icon="automation" testID="more.automations" onPress={() => router.push('/more/automations')} />
          )}
          <Row title={t.titles.more.cameras} icon="camera" testID="more.cameras" onPress={() => router.push('/more/cameras')} />
          <Row title={t.titles.more.mode} icon="mode" testID="more.mode" onPress={() => router.push('/more/mode')} />
          <Row title={t.titles.more.timer} icon="timer" testID="more.timer" onPress={() => router.push('/more/timer')} />
        </List>
      </Section>
      {mayAccounts && !open && (
        <Section title={t.more.people}>
          <List>
            <Row title={t.titles.more.accounts} icon="people" testID="more.accounts" onPress={() => router.push('/more/accounts')} />
            <Row title={t.titles.more.invites} icon="invite" testID="more.invites" onPress={() => router.push('/more/invites')} />
            <Row title={t.titles.more.audit} icon="log" testID="more.audit" onPress={() => router.push('/more/audit')} />
          </List>
        </Section>
      )}
      {pages.length > 0 && (
        <Section title={t.more.setUp} note={t.more.setUpNote}>
          <List>
            {pages.map((page) => (
              <Row
                key={page.path} title={page.name} testID={`page.${page.path.split('/').pop()}`}
                onPress={() => router.push({ pathname: '/more/web', params: { path: page.path, title: page.name } })}
              />
            ))}
          </List>
        </Section>
      )}
      <List>
        <Row title={t.titles.more.about} icon="info" testID="more.about" onPress={() => router.push('/more/about')} />
      </List>
    </Screen>
  );
}

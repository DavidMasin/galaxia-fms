// A page of the FMS, for what the app has no screen of its own for. The field gives an address that signs this
// account in once; the app's token never goes into the page.

import { Stack, useLocalSearchParams } from 'expo-router';
import { useCallback, useEffect, useState } from 'react';
import { Linking, Platform } from 'react-native';
import { WebView } from 'react-native-webview';
import { messageOf } from '@/api/client';
import { Empty, Screen } from '@/components/ui';
import { fieldLink } from '@modules/field-link';
import { FieldPage } from '@modules/field-link/page';
import { useClient, useSession } from '@/store/session';
import { isWebPage, webPageTitle } from '@/lib/web-pages';
import { t } from '@/strings';

export default function WebPage() {
  const { path } = useLocalSearchParams<{ path: string }>();
  const client = useClient();
  const { open } = useSession();
  const [url, setUrl] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(async () => {
    setError(null);
    if (!isWebPage(path)) {
      setError(t.errors.notThere);
      return;
    }
    if (open) {
      setUrl(client.url + path);
      return;
    }
    try {
      const answer = await client.post<{ url: string }>('/api/v1/auth/web-session', { path });
      if (client.cert !== '') {
        await fieldLink?.trustInPages(client.host, client.cert);
      }
      setUrl(client.url + answer.url);
    } catch (failure) {
      setError(messageOf(failure));
    }
  }, [client, open, path]);
  useEffect(() => {
    load();
  }, [load]);

  const header = <Stack.Screen options={{ title: webPageTitle(path) ?? '' }} />;
  if (url === null || error !== null || Platform.OS === 'web') {
    return <Screen id="web">{header}<Empty text={url ?? ''} loading={error === null && url === null} error={error} onRetry={load} /></Screen>;
  }
  if (FieldPage !== null) {
    return (
      <Screen id="web" scroll={false} padded={false} wide>
        {header}
        <FieldPage
          host={client.host} certificate={client.cert} path={url.slice(client.url.length)} style={{ flex: 1 }}
          onFailed={() => setError(t.errors.noAnswer)}
        />
      </Screen>
    );
  }
  // Incognito, so that the page's sign-in and what it shows are not kept on the phone.
  return (
    <Screen id="web" scroll={false} padded={false} wide>
      {header}
      <WebView
        source={{ uri: url }} style={{ flex: 1, backgroundColor: 'transparent' }} allowsBackForwardNavigationGestures pullToRefreshEnabled
        incognito
        onError={() => setError(t.errors.noAnswer)}
        onShouldStartLoadWithRequest={(request) => {
          if (request.url.startsWith(`${client.url}/`) || request.url.startsWith('about:') || !request.isTopFrame) {
            return true;
          }
          if (request.url.startsWith('https://')) {
            Linking.openURL(request.url);
          }
          return false;
        }}
      />
    </Screen>
  );
}

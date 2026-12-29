import { type Href, router, Stack, useFocusEffect } from 'expo-router';
import { useCallback, useRef, useState } from 'react';
import type { FieldNotice } from '@/api/types-alerts';
import type { IconName } from '@/components/icon';
import { Empty, List, Row, Screen } from '@/components/ui';
import { noticePage } from '@/lib/notices';
import { type PhoneState, phoneState } from '@/lib/notices-phone';
import { useNotices } from '@/lib/use-notices';
import { ago, dayAndTime } from '@/lib/words';
import { useOnline } from '@/store/session';
import { alertWords as words } from '@/strings/alerts';

const icons: Record<string, IconName> = {
  computer: 'computer', robot: 'robot', battery: 'battery', code: 'robot', device: 'devices', access: 'key', disk: 'save',
  field_app: 'network',
};

// What the field told this evening, newest first. A press opens the screen that shows the thing, and nothing else.
export default function Notices() {
  const { field, seen, look } = useNotices();
  const { online } = useOnline();
  const [phone, setPhone] = useState<PhoneState>('none');
  // What was new when the list was opened stays marked while somebody reads it.
  const seenBefore = useRef<number | null>(null);
  if (seenBefore.current === null && field !== undefined) {
    seenBefore.current = seen;
  }
  useFocusEffect(useCallback(() => {
    phoneState().then(setPhone, () => undefined);
  }, []));
  // Again with each new one that comes while the list is on the screen.
  useFocusEffect(look);
  const row = (notice: FieldNotice) => {
    const page = noticePage(notice.kind);
    const over = notice.overAt !== null;
    const tone = over || notice.level === 'info' ? 'muted' : notice.level === 'problem' ? 'bad' : 'warn';
    const when = [
      `${dayAndTime(notice.at)}${over ? '' : `, ${ago(notice.at)}`}`,
      notice.count > 1 && words.times(notice.count),
      over && words.overSince(dayAndTime(notice.overAt)),
    ].filter(Boolean).join(', ');
    return (
      <Row
        key={notice.id} testID={`notices.one.${notice.key}`} title={notice.title} detail={[notice.text, when].filter(Boolean).join('\n')}
        icon={icons[notice.kind] ?? 'info'} iconTone={tone} value={notice.id > (seenBefore.current ?? 0) ? words.new : ''} valueTone="brand"
        onPress={over || page === '/more/notices' ? undefined : () => router.push(page as Href)}
      />
    );
  };
  return (
    <Screen id="notices">
      <Stack.Screen options={{ title: words.title }} />
      <List>
        <Row
          title={words.phone.title} value={phone === 'none' ? '' : phone === 'on' ? words.phone.on : words.phone.off} icon="bell" testID="notices.phone"
          onPress={() => router.push('/more/notices/phone' as Href)}
        />
      </List>
      {field === undefined || field.notices.length === 0
        ? <Empty text={field === undefined ? words.tooOld : words.none} loading={field === undefined && !online} testID="notices.none" />
        : <List testID="notices.list">{field.notices.map(row)}</List>}
    </Screen>
  );
}

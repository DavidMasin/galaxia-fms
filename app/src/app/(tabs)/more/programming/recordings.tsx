// What the field recorded each time the robot was enabled.

import { router } from 'expo-router';
import { useState } from 'react';
import type { Recording } from '@/api/types';
import { Choices, Empty, List, Notice, Row, Screen } from '@/components/ui';
import { ifThere, lasted, recordingTitle } from '@/lib/programming';
import { moment } from '@/lib/access';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';

const icons = { good: 'check', bad: 'cross', '': 'film' } as const;
const tones = { good: 'good', bad: 'bad', '': 'muted' } as const;

export default function Recordings() {
  const [only, setOnly] = useState<'all' | 'starred'>('all');
  const { data, error, loading, reload } = useRequest<{ recordings: Recording[] | null } | null>(
    (client) => ifThere(() => client.get(`/api/v1/robot/recordings?limit=100${only === 'starred' ? '&starred=1' : ''}`)), `recordings-${only}`, 5000,
  );
  const recordings = data?.recordings ?? [];
  return (
    <Screen id="recordings" onRefresh={reload}>
      <Choices
        selected={only} onSelect={setOnly} testID="recordings.only"
        choices={[{ id: 'all', name: t.programming.all }, { id: 'starred', name: t.programming.starred }]}
      />
      {data !== undefined && error !== null && <Notice text={error} />}
      {recordings.length === 0
        ? <Empty text={data === null ? t.programming.older : t.programming.noRecordings} loading={loading && data === undefined} error={data === undefined ? error : null} onRetry={reload} testID="recordings.none" />
        : (
          <List>
            {recordings.map((one) => (
              <Row
                key={one.id} testID={`recording.${one.id}`} title={`${one.starred ? '★ ' : ''}${recordingTitle(one)}`}
                icon={icons[one.result] ?? 'film'} iconTone={tones[one.result] ?? 'muted'}
                detail={[moment(one.started), one.goingOn ? t.programming.goingOn : lasted(one.seconds), one.note].filter(Boolean).join(', ')}
                value={(one.limits?.length ?? 0) + (one.alerts?.length ?? 0) > 0 ? t.programming.look : ''} valueTone="warn"
                onPress={() => router.push({ pathname: '/more/programming/recording/[id]', params: { id: one.id } })}
              />
            ))}
          </List>
        )}
    </Screen>
  );
}

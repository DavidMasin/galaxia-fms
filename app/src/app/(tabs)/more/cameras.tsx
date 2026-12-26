import { Empty, List, Notice, Row, Screen, Section } from '@/components/ui';
import { ago, sentence } from '@/lib/words';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';

interface Camera { name: string; label?: string; computer?: string; live: boolean; last_seen: string; problem?: string; warning?: string; check?: string }
interface CamerasView {
  receivers: { address: string; computer?: string; cameras: Camera[] | null }[];
  total: number;
  live: number;
  recording: boolean;
  problems: string[] | null;
}

export default function Cameras() {
  const { data, error, loading, reload } = useRequest<CamerasView>((client) => client.get('/api/v1/cameras'), 'cameras', 3000);
  const cameras = (data?.receivers ?? []).flatMap((receiver) => receiver.cameras ?? []);
  return (
    <Screen id="cameras" onRefresh={reload}>
      {data !== undefined && error !== null && <Notice text={error} />}
      {(data?.problems ?? []).map((problem) => <Notice key={problem} tone="warn" text={sentence(problem)} />)}
      {data?.recording && <Notice tone="good" text={t.cameras.isRecording} />}
      {cameras.length === 0
        ? <Empty text={t.cameras.empty} loading={loading && data === undefined} error={data ? null : error} onRetry={reload} />
        : (
          <Section note={t.cameras.pictures}>
            <List>
              {cameras.map((camera) => (
                <Row
                  key={camera.name} title={camera.label || camera.name} icon="camera" iconTone={camera.live ? 'good' : 'bad'}
                  detail={camera.problem || camera.warning || camera.check || camera.computer}
                  value={camera.live ? t.cameras.isLive : t.cameras.off(ago(camera.last_seen))} valueTone={camera.live ? 'good' : 'bad'}
                />
              ))}
            </List>
          </Section>
        )}
    </Screen>
  );
}

// How the field's radio, switch and routers have been, from the field app. It only shows: what changes the network stays
// at the field's computer.

import { Empty, List, Notice, Row, Screen, Section, type Tone } from '@/components/ui';
import { ago, count, sentence } from '@/lib/words';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';

interface HealthItem {
  id: string; name: string; target: string; state: string; detail?: string; upSeconds: number; wantedSeconds: number;
  drops: number; errors: { text: string; count: number; last: string }[] | null;
}
interface Port { port: number; label: string; role: string; known: boolean; up: boolean; speed: string }
interface Network { problems: string[] | null; switch: { read: boolean; ports: Port[] | null } }

const tones: Record<string, Tone> = { connected: 'good', lost: 'bad', trying: 'warn' };

export default function Health() {
  const health = useRequest<{ started: string; simulated: boolean; items: HealthItem[] | null }>(
    (client) => client.get('/api/v1/field-app/health'), 'health', 5000,
  );
  const network = useRequest<Network>((client) => client.get('/api/v1/field-app/network'), 'network', 5000);
  const reload = async () => {
    await Promise.all([health.reload(), network.reload()]);
  };
  if (health.data === undefined) {
    return (
      <Screen id="health" onRefresh={reload}>
        <Empty text={t.health.none} loading={health.loading} error={health.error} onRetry={reload} />
      </Screen>
    );
  }
  const items = health.data.items ?? [];
  // A port with nothing to say, without a name or a cable, only makes the list longer.
  const ports = (network.data?.switch.ports ?? []).filter((port) => port.role !== '' || port.up);
  return (
    <Screen id="health" onRefresh={reload}>
      {health.error !== null && <Notice text={health.error} />}
      {health.data.simulated && <Notice tone="warn" text={t.mode.simulated} />}
      {(network.data?.problems ?? []).map((problem) => <Notice key={problem} tone="warn" text={sentence(problem)} />)}
      {items.length === 0 && <Empty text={t.health.none} />}
      <Section title={t.health.links} note={t.health.since(ago(health.data.started))}>
        <List>
          {items.map((item) => {
            const problem = item.errors?.[item.errors.length - 1];
            return (
              <Row
                key={item.id} testID={`health.${item.id}`} title={item.name}
                icon={item.state === 'connected' ? 'check' : item.state === 'lost' ? 'cross' : 'info'}
                iconTone={tones[item.state] ?? 'muted'} value={t.health.state(item.state)} valueTone={tones[item.state] ?? 'muted'}
                detail={[
                  item.detail || item.target,
                  item.wantedSeconds > 0 ? t.health.up(Math.floor((100 * item.upSeconds) / item.wantedSeconds)) : '',
                  item.drops > 0 ? count(item.drops, t.health.drop) : '',
                  problem !== undefined && item.state !== 'connected' ? problem.text : '',
                ].filter(Boolean).join(', ')}
              />
            );
          })}
        </List>
      </Section>
      <Section title={t.health.ports} note={t.health.portsNote}>
        {network.data !== undefined && !network.data.switch.read && <Notice tone="warn" text={t.health.notRead} />}
        {network.data === undefined && network.error !== null && <Notice text={network.error} />}
        <List>
          {ports.map((port) => (
            <Row
              key={port.port} title={port.label || t.health.port(port.port)} detail={port.label ? t.health.port(port.port) : undefined}
              icon={port.up ? 'check' : 'minus'} iconTone={port.up ? 'good' : 'muted'}
              value={!port.known ? t.health.unknown : port.up ? port.speed : t.health.noLink}
            />
          ))}
        </List>
      </Section>
    </Screen>
  );
}

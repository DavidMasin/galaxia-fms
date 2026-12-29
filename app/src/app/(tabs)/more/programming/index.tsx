// The programming team's own page: who waits to be let in, the robot as it is now, and what they need around it.

import { router } from 'expo-router';
import { Empty, List, Notice, Row, Screen } from '@/components/ui';
import { RobotPanel } from '@/components/robot-now';
import { loadBench } from '@/lib/bench';
import { loadComputers, loadRobot } from '@/lib/programming';
import { count } from '@/lib/words';
import { useLive, useMay } from '@/store/session';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';

export default function Programming() {
  const mayRobot = useMay('robot');
  const mayLetIn = useMay('let_in');
  const live = useLive('computers');
  const robot = useRequest(async (c) => (mayRobot ? loadRobot(c) : null), `robot-now-${mayRobot}`, 1000);
  // Again when the field says that another one waits.
  const computers = useRequest(async (c) => (mayLetIn ? loadComputers(c) : null), `computers-${mayLetIn}-${live?.waiting}`);
  const bench = useRequest(loadBench, 'bench-there');
  const waiting = live?.waiting ?? computers.data?.waiting?.length ?? 0;
  const reload = async () => {
    await Promise.all([robot.reload(), computers.reload(), bench.reload()]);
  };
  const letsIn = mayLetIn && computers.data !== null;
  const known = robot.data != null;
  const ways = (
    <List>
      {letsIn && (
        <Row
          title={t.computers.title} detail={t.computers.detail} icon="computer" iconTone={waiting > 0 ? 'warn' : 'muted'} testID="programming.computers"
          value={waiting > 0 ? count(waiting, t.computers.one, t.computers.many) : ''} valueTone="warn" onPress={() => router.push('/more/programming/computers')}
        />
      )}
      {known && <Row title={t.programming.values} detail={t.programming.valuesDetail} icon="chart" testID="programming.values" onPress={() => router.push('/more/programming/values')} />}
      {known && <Row title={t.programming.recordings} detail={t.programming.recordingsDetail} icon="film" testID="programming.recordings" onPress={() => router.push('/more/programming/recordings')} />}
      {bench.data != null && <Row title={t.bench.title} detail={t.bench.detail} icon="devices" testID="programming.bench" onPress={() => router.push('/more/programming/bench')} />}
    </List>
  );
  return (
    <Screen id="programming" onRefresh={reload}>
      {robot.data != null
        ? <RobotPanel robot={robot.data} reload={robot.reload} error={robot.error}>{ways}</RobotPanel>
        : (
          <>
            {(robot.loading || robot.error !== null) && <Empty text="" loading={robot.error === null} error={robot.error} onRetry={reload} testID="programming.robot.none" />}
            {ways}
          </>
        )}
      {robot.data === null && !letsIn && bench.data === null && <Notice tone="muted" text={t.programming.older} testID="programming.none" />}
    </Screen>
  );
}

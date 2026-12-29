// The programming team's own page: who waits to be let in, the robot as it is now, and what they need around it.

import { router } from 'expo-router';
import { Empty, List, Notice, Row, Screen } from '@/components/ui';
import { RobotPanel } from '@/components/robot-now';
import { checkMark, codeName, loadTools } from '@/lib/robot-tools';
import { loadBench } from '@/lib/bench';
import { loadComputers, loadRobot } from '@/lib/programming';
import { count, sentence } from '@/lib/words';
import { useLive, useMay, useOnline } from '@/store/session';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';
import { r } from '@/strings/app-robot';

export default function Programming() {
  const mayRobot = useMay('robot');
  const mayLetIn = useMay('let_in');
  const live = useLive('computers');
  const { online } = useOnline();
  const robot = useRequest(async (c) => (mayRobot ? loadRobot(c) : null), `robot-now-${mayRobot}`, 1000);
  // Again when the field says that another one waits.
  const computers = useRequest(async (c) => (mayLetIn ? loadComputers(c) : null), `computers-${mayLetIn}-${live?.waiting}`);
  const bench = useRequest(loadBench, 'bench-there');
  // What a Galaxia newer than 1.3.0 may have beside it.
  const tools = useRequest(async (c) => (mayRobot ? loadTools(c) : null), `robot-tools-${mayRobot}`, 5000);
  const waiting = live?.waiting ?? computers.data?.waiting?.length ?? 0;
  const reload = async () => {
    await Promise.all([robot.reload(), computers.reload(), bench.reload(), tools.reload()]);
  };
  const letsIn = mayLetIn && computers.data !== null;
  const known = robot.data != null;
  const { check, code, batteries } = tools.data ?? { check: null, code: null, batteries: null };
  // Of a field that does not answer, nothing is in order any more.
  const judged = check === null || !online || check.state === '' ? null : checkMark(check.state);
  const ways = (
    <List>
      {letsIn && (
        <Row
          title={t.computers.title} detail={t.computers.detail} icon="computer" iconTone={waiting > 0 ? 'warn' : 'muted'} testID="programming.computers"
          value={waiting > 0 ? count(waiting, t.computers.one, t.computers.many) : ''} valueTone="warn" onPress={() => router.push('/more/programming/computers')}
        />
      )}
      {known && <Row title={r.side.title} detail={r.side.detail} icon="display" iconTone="brand" testID="programming.live" onPress={() => router.push('/more/programming/live')} />}
      {known && <Row title={t.programming.values} detail={t.programming.valuesDetail} icon="chart" testID="programming.values" onPress={() => router.push('/more/programming/values')} />}
      {known && <Row title={t.programming.recordings} detail={t.programming.recordingsDetail} icon="film" testID="programming.recordings" onPress={() => router.push('/more/programming/recordings')} />}
      {bench.data != null && <Row title={t.bench.title} detail={t.bench.detail} icon="devices" testID="programming.bench" onPress={() => router.push('/more/programming/bench')} />}
      {/* Last, as they may come a moment later: they must not push another row under the finger. */}
      {check !== null && (
        <Row
          title={r.check.title} detail={r.check.detail} icon={judged?.icon ?? 'shield'} iconTone={judged?.tone ?? 'muted'} testID="programming.check"
          value={judged === null || check.state === 'ok' ? '' : judged.word} valueTone={judged?.tone} onPress={() => router.push('/more/programming/check')}
        />
      )}
      {code !== null && (
        <Row title={r.code.title} detail={r.code.detail} icon="computer" testID="programming.journal" value={codeName(code.running)} onPress={() => router.push('/more/programming/code')} />
      )}
      {batteries !== null && (
        <Row
          title={r.batteries.title} detail={batteries.question?.words ? sentence(batteries.question.words) : r.batteries.detail} icon="battery" testID="programming.batteries"
          value={batteries.current?.name ?? ''} onPress={() => router.push('/more/programming/batteries')}
        />
      )}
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

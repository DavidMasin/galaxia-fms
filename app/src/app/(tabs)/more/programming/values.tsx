// What the robot says right now, value by value.

import type { RobotSeries } from '@/api/types';
import { RobotValues } from '@/components/robot-values';
import { Notice, Screen } from '@/components/ui';
import { isFresh, loadRobot } from '@/lib/programming';
import { useNow } from '@/lib/use-now';
import { sentence } from '@/lib/words';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';

const seconds = 30;

export default function Values() {
  const now = useNow();
  const robot = useRequest(loadRobot, 'robot-now', 1000);
  const old = robot.data != null && !isFresh(robot.data, now);
  return (
    <Screen id="values">
      {old && <Notice tone="warn" title={t.programming.old} text={sentence(robot.data!.resting ? t.programming.resting : robot.data!.problem || t.programming.oldText)} testID="values.old" />}
      <RobotValues
        path="/api/v1/robot/values" id="now" everyMs={1000} chartQuery={{ seconds }}
        loadCharts={async (client, query) => {
          const { series } = await client.get<{ series: RobotSeries[] }>(`/api/v1/robot/history?${query}`);
          // Without a word from the robot nothing is known to hold until now.
          const heardAt = robot.data?.heardAt ?? null;
          const end = heardAt === null ? -seconds : old ? (heardAt - Date.now()) / 1000 : 0;
          return { from: -seconds, to: 0, end, series };
        }}
      />
    </Screen>
  );
}

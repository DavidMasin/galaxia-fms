import { useCallback, useState } from 'react';
import type { Clock, GameView, MatchLoad, RealtimeScore, ScoreChange } from '@/api/types';
import type { ScoreCommand } from '@/components/score-controls';
import { matchState } from '@/lib/clock';
import { stationId } from '@/lib/scoring';
import { t } from '@/strings';
import { useLive } from './session';
import { useChannel } from './use-channel';

const keptChanges = 30;

export interface PanelConnection {
  game: GameView | undefined;
  load: MatchLoad | undefined;
  score: RealtimeScore | undefined;
  clock: Clock;
  connected: boolean;
  changes: { change: ScoreChange; undone: boolean }[];
  committed: boolean;
  setCommitted: (committed: boolean) => void;
  message: string | null;
  teamAt: (allianceId: string, robot: number) => number;
  send: (type: string, data?: unknown) => void;
  sendScore: (command: ScoreCommand) => void;
}

// A scoring or referee panel of the FMS: what it shows comes with the live match, and what it changes goes over a
// connection of its own, by which the field knows that somebody is at this panel.
export function usePanel(path: string): PanelConnection {
  const game = useLive('game');
  const time = useLive('matchTime');
  const load = useLive('matchLoad');
  const live = useLive('realtimeScore');
  const [changes, setChanges] = useState<{ change: ScoreChange; undone: boolean }[]>([]);
  const [committedMatch, setCommittedMatch] = useState<number | null>(null);
  const [message, setMessage] = useState<string | null>(null);
  const state = matchState(time);

  const channel = useChannel(path, (type, data) => {
    switch (type) {
      case 'scoreChange': {
        const entry = data as { change: ScoreChange; undone: boolean };
        setChanges((before) => [...before.filter((other) => other.change.seq !== entry.change.seq), entry]
          .sort((a, b) => a.change.seq - b.change.seq).slice(-keptChanges));
        break;
      }
      case 'matchLoad':
      case 'resetLocalState':
        setChanges([]);
        setCommittedMatch(null);
        break;
      case 'error':
        setMessage(String(data));
        break;
    }
  });

  const send = useCallback((type: string, data?: unknown) => {
    setMessage(channel.send(type, data) ? null : t.score.notSent);
  }, [channel]);
  const matchId = load?.Match.Id ?? -1;
  return {
    game, load,
    // A score of another game than the one the controls are made for cannot be shown with them.
    score: live !== undefined && live.gameHash === game?.hash ? live : undefined,
    clock: { state, phaseIndex: time?.PhaseIndex ?? -1, matchTimeSec: time?.MatchTimeSec ?? 0 },
    connected: channel.connected, changes, message, send,
    committed: state === 'post' && committedMatch === matchId,
    setCommitted: (committed) => setCommittedMatch(committed ? matchId : null),
    teamAt: (allianceId, robot) => (game === undefined ? 0 : (load?.Teams[stationId(game, allianceId, robot)]?.Id ?? 0)),
    sendScore: (command) => send('score', command),
  };
}

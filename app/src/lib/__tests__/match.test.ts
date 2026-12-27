import type { GameElement, GameView, MatchTime } from '@/api/types';
import { clockText, countdownSeconds, matchState } from '@/lib/clock';
import { may, stoppableStations } from '@/lib/permissions';
import { counterTotal, editable, nextCard, panelSections, panelsOf, timerSeconds } from '@/lib/scoring';
import { ago, sentence } from '@/lib/words';

const element = (changes: Partial<GameElement>): GameElement => ({
  id: 'x', name: 'X', type: 'counter', scope: 'alliance', edit: ['scorer'], phases: ['one'], group: 'G',
  widget: 'stepper', order: 1, ...changes,
});

const game = {
  id: 'g', name: 'G', hash: 'h', allianceSize: 3, stations: [], scoreGrace: 3,
  alliances: [{ id: 'east', name: 'East', short: 'E', color: '#f00' }, { id: 'west', name: 'West', short: 'W', color: '#00f' }],
  phases: [
    { id: 'one', name: 'One', duration: 20, robots: 'auto', start: 0 },
    { id: 'gap', name: 'Gap', duration: 2, robots: 'disabled', start: 20 },
    { id: 'two', name: 'Two', duration: 30, robots: 'teleop', start: 22 },
    { id: 'three', name: 'Three', duration: 40, robots: 'teleop', start: 52 },
  ],
  elements: [element({ id: 'b', order: 2 }), element({ id: 'a' }), element({ id: 'f', scope: 'field', group: 'F' })],
  foulTypes: [], rules: [], breakdown: [], rankingPoints: [], panels: [],
  cards: [
    { id: 'yellow', name: 'Yellow', color: '', secondBecomes: 'red', disqualifies: false },
    { id: 'red', name: 'Red', color: '', secondBecomes: '', disqualifies: true },
  ],
} as GameView;

const time = (state: number, seconds: number, phase: number): MatchTime => (
  { MatchState: state, MatchTimeSec: seconds, PhaseIndex: phase, PhaseId: '', TimeoutDurationSec: 60 }
);

test('the clock counts down to the end of all phases in which robots do the same', () => {
  expect(countdownSeconds(game, time(0, 0, -1))).toBe(20);
  expect(countdownSeconds(game, time(2, 4.2, 0))).toBe(16);
  expect(countdownSeconds(game, time(2, 21, 1))).toBe(0);
  expect(countdownSeconds(game, time(2, 23, 2))).toBe(69);
  expect(countdownSeconds(game, time(4, 12, -1))).toBe(48);
  expect(clockText(69)).toBe('1:09');
  expect(matchState(undefined)).toBe('pre');
});

test('a game without panels gets one for each alliance and one for the field', () => {
  const panels = panelsOf(game);
  expect(panels.map((panel) => panel.id)).toEqual(['east', 'west', 'field']);
  expect(panelSections(game, panels[0])).toEqual([{ allianceId: 'east', elements: [game.elements[0], game.elements[1]].sort((a, b) => a.order - b.order) }]);
  expect(panelSections(game, { id: 'p', name: '', alliances: [], groups: ['F'] })).toHaveLength(1);
});

test('scoring stays open through the grace time and a pause, then again after the match', () => {
  const at = (phaseIndex: number, matchTimeSec: number) => (
    editable(game, game.elements[0], 'scorer', { state: 'running', phaseIndex, matchTimeSec })
  );
  expect(at(0, 5)).toBe(true);
  expect(at(1, 21)).toBe(true);
  expect(at(2, 22.5)).toBe(true);
  expect(at(2, 23.5)).toBe(false);
  expect(editable(game, game.elements[0], 'referee', { state: 'running', phaseIndex: 0, matchTimeSec: 5 })).toBe(false);
  expect(editable(game, game.elements[0], 'referee', { state: 'post', phaseIndex: -1, matchTimeSec: 0 })).toBe(true);
  expect(editable(game, game.elements[0], 'scorer', { state: 'pre', phaseIndex: -1, matchTimeSec: 0 })).toBe(false);
});

test('values', () => {
  expect(counterTotal({ counts: { one: 2, two: 3 } })).toBe(5);
  expect(timerSeconds({ seconds: 2, running: true, since: 10 }, 14)).toBe(6);
});

test('cards step as the FMS allows them', () => {
  expect(nextCard(game, '', false)).toBe('yellow');
  expect(nextCard(game, 'yellow', false)).toBe('red');
  expect(nextCard(game, 'red', false)).toBe('');
  expect(nextCard(game, '', true)).toBe('yellow');
});

test('a team may stop only its own robot', () => {
  const teams = { R1: 5987, R2: 254, B1: 0 };
  expect(stoppableStations(['view', 'stop_own'], 5987, teams)).toEqual(['R1']);
  expect(stoppableStations(['view', 'stop_own'], 0, teams)).toEqual([]);
  expect(stoppableStations(['stop'], 0, teams)).toEqual(['R1', 'R2', 'B1']);
  expect(stoppableStations(null, 5987, teams)).toEqual([]);
  expect(may(null, 'view')).toBe(false);
});

test('words', () => {
  expect(ago('0001-01-01T00:00:00Z')).toBe('never');
  expect(ago(new Date(0).toISOString().replace('1970', '2026'), Date.UTC(2026, 0, 1, 2))).toBe('2 hours ago');
  expect(sentence('not all robots are ready')).toBe('Not all robots are ready.');
});

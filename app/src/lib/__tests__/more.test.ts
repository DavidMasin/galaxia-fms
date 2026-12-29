import type { AccessDevice, DeviceChannel, GameView, Role } from '@/api/types';
import { choicesFor, extraAfter, knowsEnds, loadAccess, moment, otherComputers, rightsOf, short } from '@/lib/access';
import { checkProgress, readingText } from '@/lib/channel';
import { addFoul, applyChange, changeAlliance, editableState, sameState } from '@/lib/correct';
import { askedNow, calibration, type DeviceJob, firstAnswers, unanswered } from '@/lib/jobs';
import { loadPractice, repeated, UnknownTeams } from '@/lib/practice';
import { joined, outages, pieces, type RobotLog, stretches } from '@/lib/robot-log';

describe('a practice match', () => {
  const stations = ['R1', 'R2', 'B1'];
  const steps = (known: number[]) => {
    const done: string[] = [];
    return {
      done,
      addTeam: async (id: number) => { done.push(`add ${id}`); },
      knownTeams: async () => known,
      match: async (command: string, data?: unknown) => { done.push(`${command} ${JSON.stringify(data)}`); },
    };
  };

  test('is loaded before the teams are put in, and the bypasses come last', async () => {
    const field = steps([1690]);
    await loadPractice(field, stations, { R1: 1690, R2: 0, B1: 5987 }, true);
    expect(field.done).toEqual([
      'add 5987', 'load {"MatchId":0}', 'teams {"Red1":1690,"Red2":0,"Red3":0,"Blue1":5987,"Blue2":0,"Blue3":0}', 'bypass "R2"',
    ]);
  });

  test('changes nothing when a team is unknown and may not be added', async () => {
    const field = steps([]);
    await expect(loadPractice(field, stations, { R1: 9999 }, false)).rejects.toBeInstanceOf(UnknownTeams);
    expect(field.done).toEqual([]);
  });

  test('a team cannot stand at two stations', () => {
    expect(repeated({ R1: 5987, R2: 0, B1: 5987, B2: 0 })).toEqual([5987]);
  });
});

describe('the correction of a result', () => {
  const game = {
    allianceSize: 2, alliances: [{ id: 'red' }, { id: 'blue' }],
    elements: [
      { id: 'pieces', type: 'counter', scope: 'alliance', phases: ['auto', 'teleop'] },
      { id: 'parked', type: 'boolean', scope: 'robot', phases: ['teleop'] },
      { id: 'level', type: 'number', scope: 'field', phases: [] },
    ],
  } as unknown as GameView;
  // As the app reads it: empty maps of these names came as null and were made lists.
  const stored = { alliances: { red: { elements: { pieces: { counts: { auto: 2 } } }, robots: [], fouls: [], cards: [] } }, field: null };

  test('reads a match whose maps are empty, and changes only what was pressed', () => {
    const before = editableState(game, stored);
    expect(before.alliances.blue.robots).toEqual([{}, {}]);
    const after = applyChange(game, before, { alliance: 'red', robot: 0, element: 'pieces', op: 'increment', bucket: 'teleop' });
    expect(after.alliances.red.elements.pieces.counts).toEqual({ auto: 2, teleop: 1 });
    expect(before.alliances.red.elements.pieces.counts).toEqual({ auto: 2 });
    expect(sameState(before, after)).toBe(false);
  });

  test('a value that was put back is no change', () => {
    const before = editableState(game, stored);
    const press = (state: typeof before, op: string) => applyChange(game, state, { alliance: 'red', robot: 0, element: 'pieces', op, bucket: 'teleop' });
    expect(sameState(before, press(press(before, 'increment'), 'decrement'))).toBe(true);
    const park = (state: typeof before, value: boolean) => applyChange(game, state, { alliance: 'blue', robot: 2, element: 'parked', op: 'set', value, bucket: 'teleop' });
    expect(park(before, true).alliances.blue.robots[1].parked.bool).toBe(true);
    expect(sameState(before, park(park(before, true), false))).toBe(true);
  });

  test('a count does not go below zero', () => {
    const state = applyChange(game, editableState(game, null), { alliance: 'red', robot: 0, element: 'pieces', op: 'decrement', bucket: 'auto' });
    expect(state.alliances.red.elements.pieces.counts).toEqual({ auto: 0 });
  });

  test('new fouls and cards count as changes, and each foul has its own number', () => {
    const before = editableState(game, stored);
    const two = addFoul(addFoul(before, 'red', 'minor'), 'blue', 'minor');
    expect(two.alliances.red.fouls[0].id).not.toBe(two.alliances.blue.fouls[0].id);
    expect(sameState(before, two)).toBe(false);
    expect(sameState(before, changeAlliance(before, 'red', { cards: { 1690: 'yellow' } }))).toBe(false);
  });
});

describe('the logs of the robots', () => {
  test('a day is asked for in stretches of at most six hours, without a gap', () => {
    const parts = stretches('today', new Date(2026, 11, 27, 20, 0));
    expect(parts).toHaveLength(4);
    expect(parts[0].to).toBe(new Date(2026, 11, 27, 20, 0).toISOString());
    expect(parts.at(-1)!.from).toBe(new Date(2026, 11, 27).toISOString());
    parts.slice(1).forEach((part, index) => expect(part.to).toBe(parts[index].from));
    const now = new Date(2026, 11, 27, 20, 0);
    expect(new Date(now).getTime() - new Date(stretches('now', now).at(-1)!.from).getTime()).toBe(2 * 3600000);
  });

  const log = (start: string, connected: boolean[]) => ({
    start, station: 'R1', team: 1, samples: { time: connected.map((_, index) => index), connected },
  }) as unknown as RobotLog;

  test('a log that is in two stretches is shown once, the newest first', () => {
    const logs = joined([{ brownoutRiskVolts: 9, logs: [log('b', []), log('a', [])] }, { brownoutRiskVolts: 9, logs: [log('a', []), log('c', [])] }, { brownoutRiskVolts: 9, logs: null }]);
    expect(logs.map((one) => one.start)).toEqual(['c', 'b', 'a']);
  });

  test('says when the robot was away, also at the end', () => {
    expect(outages(log('a', [true, false, false, true, false, false]))).toEqual([{ from: 1, to: 3 }, { from: 4, to: 5 }]);
    expect(outages(log('a', []))).toEqual([]);
  });

  test('the line of the battery is broken where nothing was heard', () => {
    expect(pieces([0, 1, 2, 3], [12, null, 11, 10])).toEqual([[{ x: 0, y: 12 }], [{ x: 2, y: 11 }, { x: 3, y: 10 }]]);
  });
});

describe('what a device does', () => {
  const job = {
    id: 'count', group: 'score', title: '', about: '', suggested: false,
    questions: [
      { id: 'when', kind: 'choice', label: 'When', options: [{ id: 'seen', name: 'Seen' }, { id: 'above', name: 'Above', needs: ['threshold'] }] },
      { id: 'threshold', kind: 'number', label: 'Limit', onDemand: true },
      { id: 'invert', kind: 'yes_no', label: 'Turned round', default: false },
    ],
  } as DeviceJob;

  test('a question that follows from an answer is asked only then', () => {
    expect(firstAnswers(job)).toEqual({ invert: false });
    expect(askedNow(job, { when: 'seen' }).map((question) => question.id)).toEqual(['when', 'invert']);
    expect(unanswered(job, {})?.id).toBe('when');
    expect(unanswered(job, { when: 'above' })?.id).toBe('threshold');
    expect(unanswered(job, { when: 'above', threshold: 0 })).toBeUndefined();
  });

  test('two readings make a scale', () => {
    expect(calibration(100, 300, 10)).toEqual({ scale: 0.05, offset: -5 });
    expect(calibration(100, 100, 10)).toBeNull();
  });

  test('a reading in words, and how far a check is', () => {
    const channel = (values: Partial<DeviceChannel>) => ({ unit: '', checking: '', ...values }) as DeviceChannel;
    expect(readingText(channel({ type: 'digital', value: 1 }))).toBe('On');
    expect(readingText(channel({ type: 'analog', value: 1.23456, unit: 'kg' }))).toBe('1.235 kg');
    expect(readingText(channel({ type: 'analog', value: null }))).toBe('');
    expect(checkProgress([channel({ checking: 'waiting' }), channel({ checking: 'half' }), channel({ checking: 'ok' }), channel({ checking: 'failed' })])).toEqual({ left: 2, failed: 1 });
  });
});

describe('who can reach what', () => {
  test('a Galaxia without this says so, and any other trouble stays trouble', async () => {
    const client = (status: number) => ({ get: async () => { throw Object.assign(new Error('no'), { status }); } }) as never;
    await expect(loadAccess(client(404))).resolves.toBeNull();
    await expect(loadAccess(client(403))).rejects.toThrow('no');
    await expect(loadAccess(client(0))).rejects.toThrow('no');
  });

  const names = ['view', 'stop', 'robot', 'devices', 'internet'].map((id) => ({ id, name: id }));
  const role = { id: 'technician', permissions: ['view', 'stop', 'robot'] } as Role;

  test('what comes with the kind of account can only be taken away where the field knows how', () => {
    const older = rightsOf(names, role, { extra: ['devices'] }, {}, false);
    expect(older.filter((right) => right.on).map((right) => right.id)).toEqual(['view', 'stop', 'robot', 'devices']);
    expect(older.filter((right) => !right.fixed).map((right) => right.id)).toEqual(['devices']);
    const newer = rightsOf(names, role, { withheld: ['robot'] }, {}, true);
    expect(newer.find((right) => right.id === 'robot')).toMatchObject({ on: false, fixed: false });
    expect(newer.find((right) => right.id === 'stop')).toMatchObject({ on: true, fixed: true });
  });

  test('a permission that nothing asks for is not offered, and not lost either', () => {
    expect(rightsOf(names, role, undefined, {}, true).map((right) => right.id)).not.toContain('internet');
    expect(extraAfter(['internet', 'devices'], { devices: false, robot: true })).toEqual(['internet', 'robot']);
  });

  test('what the field needs cannot be closed, and what is part of it has no choice', () => {
    const thing = { id: 'galaxia', name: 'Galaxia', choices: [{ value: '', name: 'Asks' }, { value: 'closed', name: 'No', closes: true }] };
    expect(choicesFor({ needed: 'It is the field.' } as AccessDevice, thing)).toHaveLength(1);
    expect(choicesFor({ needed: 'It is the field.' } as AccessDevice, { ...thing, id: 'internet' })).toHaveLength(2);
    expect(choicesFor({ fixed: 'The switch.' } as AccessDevice, thing)).toEqual([]);
    expect(choicesFor({} as AccessDevice, { id: 'cameras', name: 'Cameras', choices: null })).toEqual([]);
  });

  test('a choice that is no longer given stays only where it is the choice now', () => {
    const thing = { id: 'field', name: 'Field', choices: [{ value: '', name: 'Asks' }, { value: 'control', name: 'Changes it', old: true }] };
    const device = (choice: string) => ({ reach: [{ thing: 'field', level: 'yes', text: '', choice }] }) as unknown as AccessDevice;
    expect(choicesFor(device(''), thing)).toHaveLength(1);
    expect(choicesFor(device('control'), thing)).toHaveLength(2);
  });

  test('only computers can be chosen to open a computer, and never itself or a part of the field', () => {
    const device = (mac: string, kind: string, fixed = '') => ({ mac, kind, fixed, name: mac, ip: '', online: true }) as AccessDevice;
    const one = { ...device('a', 'computer'), openedBy: { from: ['d'] } } as AccessDevice;
    const all = [one, device('b', 'ds'), device('c', 'switch', 'Part of it.'), device('d', 'phone'), device('e', 'phone')];
    expect(otherComputers(all, one).map((other) => other.mac)).toEqual(['b', 'd']);
  });

  test('an end is only offered where the field knows of it', () => {
    expect(knowsEnds(null)).toBe(false);
    expect(knowsEnds({ people: [{ id: 1 }] } as never)).toBe(false);
    expect(knowsEnds({ people: [{ id: 1, endsAt: null }] } as never)).toBe(true);
    expect(moment(new Date(2026, 11, 28, 5, 0).toISOString())).toBe('28 Dec, 5:00');
  });

  test('a long name of a device stays on one short line', () => {
    expect(short('a\nb')).toBe('a b');
    expect([...short('x'.repeat(200))]).toHaveLength(48);
  });
});

import type { FilmComputer, FilmReport } from '@/api/types-recordings';
import { askDemo, DemoField } from '@/lib/demo';
import { seenRobot } from '@/lib/programming';
import { dogLogWord, evenings, filmsOf, filmTitle, loadFilms, marking, markMoment, studioLink } from '@/lib/recordings';
import { f } from '@/strings/recordings';

const film = (id: string, more: Partial<FilmReport> = {}): FilmReport => ({
  id, kind: 'enable', match: 'Robot enabled', started: '2026-12-29T18:00:00Z', seconds: 12, goingOn: false, cameras: ['cam1'], ...more,
});
const computer = (more: Partial<FilmComputer> = {}): FilmComputer => ({
  address: '10.0.100.20', computer: 'DS', live: true, recorder: true, cameras: [{ name: 'cam1', label: 'Red corner' }], recordings: [film('a')], ...more,
});
const link = `https://doglog.studio/runs/${'k17a'.repeat(8)}`;

describe('the films', () => {
  test('a field where nothing records has none, and no row for them', async () => {
    expect(filmsOf(null)).toBeNull();
    expect(filmsOf({ receivers: null })).toBeNull();
    expect(filmsOf({ receivers: [computer({ recorder: false, recordings: [] })] })).toBeNull();
    expect(filmsOf({ receivers: [computer({ recordings: null })] })?.films).toEqual([]);
    const older = { get: async () => { throw Object.assign(new Error(), { status: 404 }); } };
    expect(await loadFilms(older as never)).toBeNull();
  });
  test('newest first over all computers, with the names of the cameras', () => {
    const all = filmsOf({ receivers: [
      computer({ recordings: [film('b', { started: '2026-12-29T18:05:00Z' }), film('a')] }),
      computer({ address: '10.0.100.21', computer: '', cameras: null, recordings: [film('c', { started: '2026-12-29T18:03:00Z', cameras: ['cam9'] }), film('d', { cameras: null, started: '2026-12-29T17:00:00Z' })] }),
    ] })!;
    expect(all.films.map(({ id, computer: name, cameraNames }) => [id, name, cameraNames])).toEqual([
      ['b', 'DS', ['Red corner']], ['c', '', ['cam9']], ['a', 'DS', ['Red corner']], ['d', '', []],
    ]);
  });
  test('nothing is filmed now by a computer that reports no more', () => {
    expect(filmsOf({ receivers: [computer({ live: false, recordings: [film('a', { goingOn: true })] })] })!.films[0].goingOn).toBe(false);
  });
  test('what is filmed after midnight is of the evening before', () => {
    const at = (day: number, hour: number) => new Date(2026, 11, day, hour, 30).toISOString();
    const { films } = filmsOf({ receivers: [computer({ recordings: [film('1', { started: at(30, 1) }), film('2', { started: at(29, 22) }), film('3', { started: at(28, 20) }), film('4', { started: at(20, 20) })] })] })!;
    const shown = evenings(films, new Date(2026, 11, 30, 2).getTime());
    expect(shown.map(({ title, films: some }) => [title, some.length])).toEqual([[f.today, 2], [f.yesterday, 1], ['20.12.2026', 1]]);
  });
  test('every film has a title', () => {
    expect(filmTitle({ match: 'Qualification 3', kind: 'match' })).toBe('Qualification 3');
    expect(filmTitle({ match: '', kind: 'clip' })).toBe('Clip');
    expect(filmTitle({ match: '', kind: 'constructor' })).toBe('Film');
  });
});

describe('DogLog', () => {
  test('says nothing where nothing is known', () => {
    for (const doglog of [undefined, null, { state: 'off' }, { state: 'constructor' }, { state: '' }]) {
      expect(dogLogWord({ doglog })).toBeNull();
    }
    expect(dogLogWord({ doglog: { state: 'registered' } })?.tone).toBe('good');
    expect(dogLogWord({ doglog: { state: 'problem' } })?.tone).toBe('warn');
  });
  test('opens a run in Studio, and nothing else that a report may name', () => {
    expect(studioLink({ doglog: { state: 'registered', link } })).toBe(link);
    expect(studioLink({ doglog: { state: 'copying', link } })).toBeNull();
    for (const other of [undefined, '', 'http://doglog.studio/runs/abcdefghijklmnopqrstuvwx', `${link}?next=https://example.com`, `${link}\n`,
      'https://doglog.studio.example.com/runs/abcdefghijklmnopqrstuvwx', 'https://doglog.studio@example.com/runs/abcdefghijklmnopqrstuvwx', 'galaxia://more/web', 'https://doglog.studio/runs/../settings/members']) {
      expect(studioLink({ doglog: { state: 'registered', link: other } })).toBeNull();
    }
  });
});

describe('marking a moment', () => {
  const now = 100000;
  const robot = (more: object, askedAt = now) => seenRobot({
    team: 5987, address: '', connected: true, problem: '', age: 0, enabled: true, mode: 'teleop', eStop: false, battery: 12, code: null, alerts: null,
    console: null, limits: null, recording: { goingOn: true } as never, ...more,
  }, askedAt);
  test('only while the robot is enabled and recorded', () => {
    expect(marking(robot({}), true, now)).toEqual({ can: true, words: f.mark.filming });
    expect(marking(robot({}), false, now)).toEqual({ can: true, words: f.mark.robot });
    expect(marking(robot({ enabled: false }), true, now)).toEqual({ can: false, words: f.mark.disabled });
    // The field would put it into the recording before.
    expect(marking(robot({ recording: null }), true, now)).toEqual({ can: false, words: f.mark.notRecorded });
  });
  test('not in a match in which the robot is left alone', () => {
    expect(marking(robot({ resting: true }), false, now)).toEqual({ can: false, words: f.mark.resting });
  });
  test('not when nobody knows what the robot does', () => {
    for (const unknown of [undefined, robot({ enabled: null }), robot({ connected: false }), robot({}, now - 5000)]) {
      expect(marking(unknown, true, now)).toEqual({ can: false, words: f.mark.notKnown });
    }
  });
});

describe('one press is one mark, at its own moment', () => {
  // A field that keeps marks as a Galaxia does, and a Wi-Fi that loses the question or the answer.
  function field(faults: ('question' | 'answer' | null)[]) {
    let now = 50000;
    const started = 40000;
    const marks: { at: number; text: string; by: string }[] = [{ at: 9.4, text: '', by: 'Other' }];
    const pass = <T>(work: () => T): T => {
      now += 300;
      const fault = faults.shift() ?? null;
      const lost = Object.assign(new Error('no answer'), { status: 0 });
      if (fault === 'question') {
        now += 8000;
        throw lost;
      }
      const answer = work();
      if (fault === 'answer') {
        now += 8000;
        throw lost;
      }
      return answer;
    };
    const client = {
      get: async () => pass(() => ({ marks: [...marks] })),
      post: async (_path: string, body: { ago: number }) => pass(() => {
        const at = (now - started) / 1000 - body.ago;
        marks.push({ at, text: '', by: 'You' });
        return { recording: 'r1', at };
      }),
    };
    const robot = seenRobot({
      connected: true, age: 0.2, enabled: true, recording: { id: 'r1', goingOn: true, seconds: 9.5, marks: [...marks] },
    } as never, 49500);
    return { marks, press: () => markMoment(client as never, robot, 50000, () => now, async (ms) => { now += ms; }) };
  }
  test.each([
    ['a good Wi-Fi', []], ['a lost question', ['question']], ['a lost answer', ['answer']],
    ['a lost answer and a lost look', ['answer', 'question']], ['two lost questions', ['question', null, 'question']],
  ] as [string, ('question' | 'answer' | null)[]][])('with %s', async (_name, faults) => {
    const { marks, press } = field(faults);
    const { recording, at } = await press();
    expect(recording).toBe('r1');
    expect(Math.abs(at - 10)).toBeLessThan(0.5);
    expect(marks.filter(({ by }) => by === 'You')).toHaveLength(1);
  });
  test('says so when nobody knows, and passes on what the field refuses', async () => {
    await expect(field(['question', 'question', 'question']).press()).rejects.toThrow(f.mark.unsure);
    const refusing = { post: async () => { throw Object.assign(new Error('Not allowed.'), { status: 403 }); } };
    const robot = seenRobot({ connected: true, age: 0, recording: { id: 'r1', seconds: 1 } } as never, 1000);
    await expect(markMoment(refusing as never, robot, 1000)).rejects.toThrow('Not allowed.');
  });
});

test('the demo has films, and none that opens anything', () => {
  const all = filmsOf(askDemo(new DemoField(), 'GET', '/api/v1/cameras') as never)!;
  expect(all.films.length).toBeGreaterThan(1);
  expect(all.films.every((one) => studioLink(one) === null && one.cameraNames.length === 2)).toBe(true);
});

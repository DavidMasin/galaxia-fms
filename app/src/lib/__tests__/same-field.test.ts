import { FieldClient } from '@/api/client';
import { sendStop, stopTries } from '../stop';
import { SameField, stopTrustsForMs } from '../same-field';

jest.mock('react-native', () => ({ Platform: { OS: 'ios' } }));

function setUp(answers: (boolean | null)[]) {
  let now = 1000;
  const ask = jest.fn(async () => {
    const answer = answers.shift();
    if (answer === null || answer === undefined) {
      throw new Error('nobody');
    }
    return answer;
  });
  return { ask, field: new SameField(ask, () => now), later: (ms: number) => { now += ms; } };
}

test('it asks before the first request and again after each break', async () => {
  const { ask, field } = setUp([true, true]);
  expect(await field.mayTell(false)).toBe(true);
  expect(await field.mayTell(false)).toBe(true);
  expect(ask).toHaveBeenCalledTimes(1);
  field.unsure();
  expect(await field.mayTell(false)).toBe(true);
  expect(ask).toHaveBeenCalledTimes(2);
});

test('several requests at once ask once', async () => {
  const { ask, field } = setUp([true]);
  await Promise.all([field.mayTell(false), field.mayTell(false), field.mayTell(true)]);
  expect(ask).toHaveBeenCalledTimes(1);
});

test('another field gets nothing, not even a stop', async () => {
  const { field } = setUp([true, false, false, false]);
  await field.confirm();
  field.unsure();
  expect(await field.mayTell(false)).toBe(false);
  expect(await field.mayTell(true)).toBe(false);
  expect(await field.mayTell(false)).toBe(false);
});

test('a stop right after a break is sent without asking, a later one is not', async () => {
  const { ask, field, later } = setUp([true, null]);
  await field.confirm();
  // The connection held for long: the time counts from its break and not from when the field was asked.
  later(10 * 60 * 1000);
  field.unsure();
  later(stopTrustsForMs - 1);
  field.unsure(); // A request that fails after the break does not start the time again.
  expect(await field.mayTell(true)).toBe(true);
  expect(ask).toHaveBeenCalledTimes(1);
  later(1);
  await expect(field.mayTell(true)).rejects.toThrow('nobody');
});

test('a stop that cannot find out who answers is tried again and ends as not stopped', async () => {
  const { ask, field } = setUp([]);
  const send = async () => {
    await field.mayTell(true);
    return { stopped: true, state: '', driverStationsInControl: false };
  };
  expect(await sendStop('estop', send)).toEqual({ outcome: 'no_answer' });
  expect(ask).toHaveBeenCalledTimes(stopTries);
});

test('the client sends no token to another field', async () => {
  const fetched = jest.spyOn(globalThis, 'fetch').mockResolvedValue(
    { ok: true, status: 200, text: async () => '{}' } as unknown as Response,
  );
  const client = new FieldClient('10.0.100.5:8080', 'secret');
  let same = false;
  client.sameField = new SameField(async () => same);
  await expect(client.get('/api/v1/devices')).rejects.toThrow();
  await expect(client.stop('match', 'estop')).rejects.toThrow();
  await expect(client.picture('/api/v1/cameras/a/b/picture')).rejects.toThrow();
  expect(fetched).not.toHaveBeenCalled();
  same = true;
  await client.get('/api/v1/devices');
  expect(fetched).toHaveBeenCalledTimes(1);

  // Nothing answered: before the next request it asks again who is there.
  fetched.mockRejectedValueOnce(new Error('gone'));
  await expect(client.get('/api/v1/devices')).rejects.toThrow();
  same = false;
  await expect(client.get('/api/v1/devices')).rejects.toThrow();
  expect(fetched).toHaveBeenCalledTimes(2);
  fetched.mockRestore();
});

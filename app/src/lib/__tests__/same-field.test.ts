import { FieldClient } from '@/api/client';
import { sendStop, stopTries } from '../stop';
import { SameField, stopTrustsForMs } from '../same-field';

jest.mock('react-native', () => ({ Platform: { OS: 'ios' } }));
jest.mock('@modules/field-link', () => (
  { fieldLink: { request: jest.fn() }, otherCertificateCode: 'ERR_OTHER_CERTIFICATE' }
), { virtual: true });
const link = jest.requireMock('@modules/field-link').fieldLink.request as jest.Mock;
const cert = 'D-3Li_6Wkx1zYHZ4DDCBjc3MDNsCqfAbF04ySfryVGs';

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

beforeEach(() => link.mockReset().mockResolvedValue({ status: 200, type: 'application/json', text: '{}' }));

test('the client sends no token to another field', async () => {
  const client = new FieldClient('10.0.100.5:8080', 'secret', cert);
  let same = false;
  client.sameField = new SameField(async () => same);
  await expect(client.get('/api/v1/devices')).rejects.toThrow();
  await expect(client.picture('/api/v1/cameras/a/b/picture')).rejects.toThrow();
  expect(link).not.toHaveBeenCalled();
  same = true;
  await client.get('/api/v1/devices');
  expect(link).toHaveBeenCalledTimes(1);

  // Nothing answered: before the next request it asks again who is there.
  link.mockRejectedValueOnce(new Error('gone'));
  await expect(client.get('/api/v1/devices')).rejects.toThrow();
  same = false;
  await expect(client.get('/api/v1/devices')).rejects.toThrow();
  expect(link).toHaveBeenCalledTimes(2);
});

test('a stop does not wait for the question: the certificate alone keeps it from another field', async () => {
  const client = new FieldClient('10.0.100.5:8080', 'secret', cert);
  const ask = jest.fn(async () => true);
  client.sameField = new SameField(ask);
  await client.stop('match', 'estop');
  expect(ask).not.toHaveBeenCalled();
  expect(link.mock.calls[0].slice(0, 4)).toEqual(['10.0.100.5:8080', cert, 'POST', '/api/v1/stop']);

  // It counts as one more try that nobody answered.
  link.mockRejectedValueOnce(Object.assign(new Error(), { code: 'ERR_OTHER_CERTIFICATE' }));
  await expect(client.stop('match', 'estop')).rejects.toMatchObject({ status: 0, otherCertificate: true });
});

test('no password and no token leaves the phone without encryption', async () => {
  const fetched = jest.spyOn(globalThis, 'fetch').mockResolvedValue({
    ok: true, status: 200, headers: new Headers(), text: async () => '{}',
  } as unknown as Response);
  await expect(new FieldClient('10.0.100.5:8080', null, '').post('/api/v1/auth/login', {})).rejects.toThrow();
  await expect(new FieldClient('10.0.100.5:8080', 'secret', '').get('/api/v1/devices')).rejects.toThrow();
  await expect(new FieldClient('10.0.100.5:8080', 'secret', '').stop('match', 'estop')).rejects.toThrow();
  expect(() => new FieldClient('10.0.100.5:8080', 'secret', '').socket('/api/v1/app/live')).toThrow();
  expect(fetched).not.toHaveBeenCalled();
  await new FieldClient('10.0.100.5:8080', null, '').get('/api/v1/field');
  expect(fetched).toHaveBeenCalledTimes(1);
  fetched.mockRestore();
});

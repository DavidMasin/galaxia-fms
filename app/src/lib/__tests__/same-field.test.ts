import { FieldClient } from '@/api/client';
import { sendStop, stopTries } from '../stop';
import { SameField, stopTrustsForMs, trustsForMs } from '../same-field';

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

test('while the connection holds it asks nothing, and after a silence it does', async () => {
  const { ask, field, later } = setUp([true, true]);
  await field.confirm();
  later(trustsForMs - 1);
  field.heard();
  later(trustsForMs - 1);
  expect(await field.mayTell(false)).toBe(true);
  expect(ask).toHaveBeenCalledTimes(1);
  // As when the phone slept: nothing told the app that the connection broke.
  later(1);
  expect(await field.mayTell(false)).toBe(true);
  expect(ask).toHaveBeenCalledTimes(2);
});

test('a word from before a break does not count after it', async () => {
  let answer: (same: boolean) => void = () => undefined;
  const field = new SameField(() => new Promise((resolve) => { answer = resolve; }));
  const asked = field.mayTell(false);
  field.unsure();
  answer(true);
  await expect(asked).rejects.toThrow();
  const again = field.confirm();
  answer(true);
  expect(await again).toBe(true);
  field.unsure();
  field.heard();
  const third = field.mayTell(false);
  answer(false);
  expect(await third).toBe(false);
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
  // The connection held for long: the time counts from its last word and not from when the field was asked.
  for (let i = 0; i < 1000; i++) {
    later(700);
    field.heard();
  }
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

test('a token only goes where the certificate is checked, whoever has the address', async () => {
  const fetched = jest.spyOn(globalThis, 'fetch');
  const client = new FieldClient('10.0.100.5:8080', 'secret', cert);
  client.sameField = new SameField(async () => false);
  // The phone itself refuses another field before it sends anything (test/main.swift tries that).
  link.mockRejectedValue(Object.assign(new Error(), { code: 'ERR_OTHER_CERTIFICATE' }));
  await expect(client.get('/api/v1/devices')).rejects.toMatchObject({ status: 0, otherCertificate: true });
  await expect(client.picture('/api/v1/cameras/a/b/picture')).rejects.toMatchObject({ otherCertificate: true });
  expect(link.mock.calls.map((call) => call.slice(0, 2))).toEqual(Array(2).fill(['10.0.100.5:8080', cert]));
  expect(fetched).not.toHaveBeenCalled();
  fetched.mockRestore();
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

test('nor in a build without the part that checks the certificate', async () => {
  const module = jest.requireMock('@modules/field-link');
  const fetched = jest.spyOn(globalThis, 'fetch');
  const { fieldLink } = module;
  module.fieldLink = null;
  try {
    await expect(new FieldClient('10.0.100.5:8080', 'secret', cert).get('/api/v1/devices')).rejects.toThrow();
    expect(() => new FieldClient('10.0.100.5:8080', 'secret', cert).socket('/api/v1/app/live')).toThrow();
    expect(fetched).not.toHaveBeenCalled();
  } finally {
    module.fieldLink = fieldLink;
    fetched.mockRestore();
  }
});

// Only the browser, for developing the app, sends a token without a certificate.
describe('requests on their way without a certificate', () => {
  const never = () => new Promise<Response>(() => undefined);
  const { Platform } = jest.requireMock('react-native');
  beforeEach(() => {
    Platform.OS = 'web';
  });
  afterEach(() => {
    Platform.OS = 'ios';
    jest.restoreAllMocks();
  });

  test('a break ends them, but not a stop', async () => {
    const signals: AbortSignal[] = [];
    jest.spyOn(globalThis, 'fetch').mockImplementation((_, init) => {
      signals.push(init!.signal!);
      return never();
    });
    const client = new FieldClient('10.0.100.5:8080', 'secret', '');
    client.sameField = new SameField(async () => true);
    await client.sameField.confirm();
    const devices = client.get('/api/v1/devices');
    const stop = client.request('/api/v1/stop', { isStop: true, timeoutMs: 200 });
    await new Promise(setImmediate);
    client.sameField.unsure();
    await expect(devices).rejects.toThrow();
    expect(signals.map((signal) => signal.aborted)).toEqual([true, false]);
    // The phone's network never lets go of this one, and it ends all the same.
    await expect(stop).rejects.toThrow();
  });

  test('only the same field can end the sign-in', async () => {
    jest.spyOn(globalThis, 'fetch').mockResolvedValue(
      { ok: false, status: 401, headers: new Headers(), text: async () => '{}' } as unknown as Response,
    );
    const answers = [true, false, true, true];
    const client = new FieldClient('10.0.100.5:8080', 'secret', '');
    client.sameField = new SameField(async () => answers.shift()!);
    client.onSignedOut = jest.fn();
    await expect(client.get('/api/v1/devices')).rejects.toThrow();
    await new Promise(setImmediate);
    expect(client.onSignedOut).not.toHaveBeenCalled();
    await expect(client.get('/api/v1/devices')).rejects.toThrow();
    await new Promise(setImmediate);
    expect(client.onSignedOut).toHaveBeenCalledTimes(1);
  });
});

describe('requests on their way with a certificate', () => {
  test('a break does not end them, but their time does, whatever the phone does', async () => {
    link.mockImplementation(() => new Promise(() => undefined));
    const client = new FieldClient('10.0.100.5:8080', 'secret', cert);
    client.sameField = new SameField(async () => true);
    const ended = jest.fn();
    const stop = client.request('/api/v1/stop', { isStop: true, timeoutMs: 200 }).catch(ended);
    const devices = client.get('/api/v1/devices', 200).catch(ended);
    client.sameField.unsure();
    await new Promise(setImmediate);
    expect(ended).not.toHaveBeenCalled();
    await Promise.all([stop, devices]);
    expect(ended).toHaveBeenCalledTimes(2);
  });

  test('a refused token ends the sign-in at once, as nobody else can have refused it', async () => {
    link.mockResolvedValue({ status: 401, type: 'application/json', text: '{}' });
    const client = new FieldClient('10.0.100.5:8080', 'secret', cert);
    const ask = jest.fn(async () => true);
    client.sameField = new SameField(ask);
    client.onSignedOut = jest.fn();
    await expect(client.get('/api/v1/devices')).rejects.toMatchObject({ status: 401 });
    expect(client.onSignedOut).toHaveBeenCalledTimes(1);
    expect(ask).not.toHaveBeenCalled();
  });
});

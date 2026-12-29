import { sendStop, sheetTakesPresses, stopEndsMs, stopTimeoutMs, stopTries, withPractice } from '@/lib/stop';

const answer = (stopped: boolean, driverStationsInControl = false) => (
  { stopped, state: 'post_match', driverStationsInControl }
);

test('a stop is only done when the field says so', async () => {
  expect(await sendStop('estop', async () => answer(true))).toEqual({ outcome: 'stopped', state: 'post_match' });
  expect(await sendStop('estop', async () => answer(false))).toEqual({ outcome: 'no_answer' });
  expect(await sendStop('estop', async () => answer(false, true))).toEqual({ outcome: 'driver_stations' });
  expect(await sendStop('estop', async () => ({}) as never)).toEqual({ outcome: 'no_answer' });
});

test('it never says stopped while the driver stations hold the robots', async () => {
  // Ending the clock of a practice run may be answered with stopped, but no robot was.
  for (const said of [answer(true), answer(false), answer(true, true)]) {
    expect(await sendStop('estop', async () => withPractice(said, false))).toEqual({ outcome: 'driver_stations' });
  }
  for (const held of [true, undefined]) {
    expect((await sendStop('estop', async () => withPractice(answer(true), held))).outcome).toBe('stopped');
  }
});

test('a stop that did not arrive is sent again', async () => {
  const send = jest.fn().mockRejectedValueOnce(new Error('timed out')).mockResolvedValue(answer(true));
  expect((await sendStop('estop', send)).outcome).toBe('stopped');
  expect(send).toHaveBeenCalledTimes(2);

  const never = jest.fn().mockRejectedValue(new Error('no network'));
  expect((await sendStop('estop', never)).outcome).toBe('no_answer');
  expect(never).toHaveBeenCalledTimes(stopTries);
});

test('a refusal is not repeated, a broken server is', async () => {
  const refused = jest.fn().mockRejectedValue({ status: 403, message: 'not allowed' });
  expect(await sendStop('estop', refused)).toEqual({ outcome: 'refused', reason: 'not allowed' });
  expect(refused).toHaveBeenCalledTimes(1);

  const broken = jest.fn().mockRejectedValue({ status: 502, message: 'bad gateway' });
  expect((await sendStop('estop', broken)).outcome).toBe('no_answer');
  expect(broken).toHaveBeenCalledTimes(stopTries);
});

test('the second of two quick taps on the bar stops nothing', () => {
  expect(sheetTakesPresses(1000, 1100)).toBe(false);
  expect(sheetTakesPresses(1000, 1399)).toBe(false);
  expect(sheetTakesPresses(1000, 1400)).toBe(true);
});

describe('on a Wi-Fi where each connection is slow', () => {
  beforeEach(() => jest.useFakeTimers());
  afterEach(() => jest.useRealTimers());

  // Answers after ms, unless its time is up before.
  const slow = (ms: number) => jest.fn((timeoutMs: number) => new Promise<ReturnType<typeof answer>>((resolve, reject) => {
    setTimeout(() => (ms <= timeoutMs ? resolve(answer(true)) : reject(new Error('timed out'))), Math.min(ms, timeoutMs));
  }));

  test('a stop gets through that takes longer than the time to the next try', async () => {
    const send = slow(3000);
    const result = sendStop('estop', send);
    await jest.advanceTimersByTimeAsync(3000);
    expect(await result).toEqual({ outcome: 'stopped', state: 'post_match' });
    expect(send).toHaveBeenCalledTimes(2);
    await jest.advanceTimersByTimeAsync(stopEndsMs);
    expect(send).toHaveBeenCalledTimes(2);
  });

  test('a refusal that comes late still ends it with its reason', async () => {
    // Such as an A-stop that arrives after the autonomous period.
    const send = jest.fn(() => new Promise<never>((_, reject) => {
      setTimeout(() => reject({ status: 409, message: 'autonomous is over' }), 3000);
    }));
    const result = sendStop('astop', send);
    await jest.advanceTimersByTimeAsync(3000);
    expect(await result).toEqual({ outcome: 'refused', reason: 'autonomous is over' });
  });

  test('it ends as not stopped after its time', async () => {
    const send = slow(Infinity);
    const done = jest.fn();
    sendStop('estop', send).then(done);
    await jest.advanceTimersByTimeAsync(stopEndsMs - 1);
    expect(done).not.toHaveBeenCalled();
    await jest.advanceTimersByTimeAsync(1);
    expect(done).toHaveBeenCalledWith({ outcome: 'no_answer' });
    expect(send).toHaveBeenCalledTimes(stopTries);
  });

  test('of a release only one is on its way', async () => {
    const send = slow(3000);
    const done = jest.fn();
    sendStop('astop_release', send).then(done);
    await jest.advanceTimersByTimeAsync(stopEndsMs);
    expect(send.mock.calls).toEqual(Array(stopTries).fill([stopTimeoutMs]));
    expect(done).toHaveBeenCalledWith({ outcome: 'no_answer' });
  });
});

import { sendStop, sheetTakesPresses, stopTries } from '@/lib/stop';

const answer = (stopped: boolean, driverStationsInControl = false) => (
  { stopped, state: 'post_match', driverStationsInControl }
);

test('a stop is only done when the field says so', async () => {
  expect(await sendStop('estop', async () => answer(true))).toEqual({ outcome: 'stopped', state: 'post_match' });
  expect(await sendStop('estop', async () => answer(false))).toEqual({ outcome: 'no_answer' });
  expect(await sendStop('estop', async () => answer(false, true))).toEqual({ outcome: 'driver_stations' });
  expect(await sendStop('estop', async () => ({}) as never)).toEqual({ outcome: 'no_answer' });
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

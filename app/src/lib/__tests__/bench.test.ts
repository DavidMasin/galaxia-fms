import type { BenchSensor } from '@/api/types';
import { outputChoices, seconds, sensorDetail, triggerKey } from '@/lib/bench';

test('each kind of output has something to press, and those that take words have none', () => {
  expect(outputChoices('relay').map((choice) => choice.value)).toEqual([true, false]);
  expect(outputChoices('pwm').map((choice) => choice.value)).toEqual([0, 0.25, 0.5, 1]);
  expect(outputChoices('led_strip').every((choice) => typeof choice.value === 'string')).toBe(true);
  expect(outputChoices('display')).toEqual([]);
});

test('a sensor says where it is, whether it is there and how often it came on', () => {
  const sensor = { device: 'goal', deviceName: 'Goal', online: true, count: 1, lastOnSec: 0.214 } as BenchSensor;
  expect(sensorDetail(sensor)).toBe('Goal, came on once, last for 0.21 s');
  expect(sensorDetail({ ...sensor, online: false, count: null, lastOnSec: null })).toBe('Goal, Offline');
  expect(seconds(null)).toBe('–');
  expect(triggerKey({ device: 'goal', channel: 'beam', off: true })).toBe('goal/beam/off');
});

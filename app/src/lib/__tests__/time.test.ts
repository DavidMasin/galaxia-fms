import { orAfter } from '../time';

test('waits for an answer only so long', async () => {
  expect(await orAfter(20, 'late', new Promise<string>(() => undefined))).toBe('late');
  expect(await orAfter(1000, 'late', Promise.resolve('soon'))).toBe('soon');
  await expect(orAfter(1000, 'late', Promise.reject(new Error('broken')))).rejects.toThrow('broken');
});

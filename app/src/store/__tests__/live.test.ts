import type { FieldClient } from '@/api/client';
import { LiveField } from '@/store/live';

jest.mock('react-native', () => ({
  AppState: { currentState: 'active', addEventListener: () => ({ remove: () => undefined }) },
  Platform: { OS: 'ios' },
}));

interface FakeSocket {
  readyState: number; onmessage?: (event: { data: string }) => void; onclose?: () => void; send: () => void;
  close: jest.Mock;
}

async function connecting() {
  jest.useFakeTimers();
  const sockets: FakeSocket[] = [];
  const client = {
    sameField: null,
    get: async () => undefined,
    socket: () => {
      const socket: FakeSocket = { readyState: 0, send: () => undefined, close: jest.fn() };
      sockets.push(socket);
      return socket;
    },
  };
  const live = new LiveField(client as unknown as FieldClient);
  const seen: boolean[] = [];
  live.subscribe(() => seen.push(live.online));
  live.start();
  await jest.advanceTimersByTimeAsync(0);
  return { live, sockets, seen };
}

afterEach(() => jest.useRealTimers());

test('a socket that is still being opened does not count as online', async () => {
  const { live, sockets, seen } = await connecting();
  await jest.advanceTimersByTimeAsync(3500);
  expect(live.online).toBe(false);
  expect(live.everOnline).toBe(false);
  expect(sockets).toHaveLength(1);
  sockets[0].readyState = 1;
  sockets[0].onmessage!({ data: '{"type":"ping"}' });
  await jest.advanceTimersByTimeAsync(1500);
  expect(seen).toEqual([true]);

  await jest.advanceTimersByTimeAsync(2000);
  expect(seen).toEqual([true, false]);
  live.stop();
});

test('after a break it is online again only with the first word', async () => {
  const { live, sockets, seen } = await connecting();
  sockets[0].onmessage!({ data: '{"type":"ping"}' });
  sockets[0].onclose!();
  await jest.advanceTimersByTimeAsync(5000);
  expect(sockets).toHaveLength(2);
  expect(seen).toEqual([true, false]);
  sockets[1].onmessage!({ data: '{"type":"ping"}' });
  expect(seen).toEqual([true, false, true]);
  live.stop();
});

test('a socket that never opens is given up and tried again', async () => {
  const { live, sockets } = await connecting();
  await jest.advanceTimersByTimeAsync(8000);
  expect(sockets[0].close).toHaveBeenCalled();
  expect(sockets.length).toBeGreaterThan(1);
  live.stop();
});

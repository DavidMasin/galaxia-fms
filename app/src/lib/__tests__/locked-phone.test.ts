import type { PhoneWays } from '@/api/types-alerts';
import type { LocalPushSettings } from '@modules/local-push';
import { noWays, type PhoneParts, setUpLocked } from '../locked-phone';

function aField(answer: PhoneWays | number) {
  const sent: [string, unknown][] = [];
  return {
    sent, host: '10.0.100.5:8443', cert: 'hash',
    get: async <T>() => {
      if (typeof answer === 'number') {
        throw Object.assign(new Error('no'), { status: answer });
      }
      return answer as T;
    },
    post: async <T>(path: string, body?: unknown) => {
      sent.push([path, body]);
      return { token: `listen-${sent.length}` } as T;
    },
  };
}

function aPhone() {
  const phone = { set: null as LocalPushSettings | null, asked: 0 };
  const parts: PhoneParts = {
    local: {
      mark: async () => phone.set?.mark ?? '',
      configure: async (settings) => { phone.set = settings; },
      clear: async () => { phone.set = null; },
    },
    pushToken: async () => {
      phone.asked++;
      return 'ab12';
    },
  };
  return { phone, parts };
}

test('without a key in the field Apple is asked for nothing, and no token goes anywhere', async () => {
  const field = aField({ apple: false, wifi: [], listens: false });
  const { phone, parts } = aPhone();
  expect(await setUpLocked(field, parts)).toEqual(noWays);
  expect(phone.asked).toBe(0);
  expect(field.sent).toEqual([]);
});

test('with a key the field gets the push token and nothing else', async () => {
  const field = aField({ apple: true, wifi: [], listens: false });
  expect(await setUpLocked(field, aPhone().parts)).toEqual({ wifi: [], apple: true, failed: false });
  expect(field.sent).toEqual([['/api/v1/notices/phone', { token: 'ab12' }]]);
});

test('the phone is set up for the field\'s Wi-Fi once, and again when something changed', async () => {
  const { phone, parts } = aPhone();
  const first = aField({ apple: false, wifi: ['Galaxia'], listens: false });
  expect((await setUpLocked(first, parts)).wifi).toEqual(['Galaxia']);
  expect(phone.set).toMatchObject({ wifi: ['Galaxia'], host: first.host, certificate: 'hash', token: 'listen-1' });
  expect(phone.set?.mark).not.toContain('listen-1');
  expect(phone.set?.text).toContain('{time}');

  const same = aField({ apple: false, wifi: ['Galaxia'], listens: true });
  await setUpLocked(same, parts);
  expect(same.sent).toEqual([]);

  const other = aField({ apple: false, wifi: ['Galaxia', 'Shop'], listens: true });
  await setUpLocked(other, parts);
  expect(other.sent).toEqual([['/api/v1/notices/phone/key', undefined]]);
  await setUpLocked(aField({ apple: false, wifi: [], listens: true }), parts);
  expect(phone.set).toBeNull();
});

test('one way that fails leaves the other', async () => {
  const { parts } = aPhone();
  parts.pushToken = async () => { throw new Error('no internet'); };
  const ways = await setUpLocked(aField({ apple: true, wifi: ['Galaxia'], listens: false }), parts);
  expect(ways).toEqual({ wifi: ['Galaxia'], apple: false, failed: true });
});

test('an older Galaxia, or one without accounts, is no failure', async () => {
  expect(await setUpLocked(aField(404), aPhone().parts)).toEqual(noWays);
  expect(await setUpLocked(aField(403), aPhone().parts)).toEqual(noWays);
  expect((await setUpLocked(aField(0), aPhone().parts)).failed).toBe(true);
  expect(await setUpLocked(aField(0), { local: null, pushToken: null })).toEqual(noWays);
});

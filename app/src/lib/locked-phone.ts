// Sets up how this phone hears of notices while it is locked or the app is closed. There are two ways, and each needs
// something of the field and something of this build of the app: docs/notices.md. Plain TypeScript, without the phone.

import type { PhoneWays } from '@/api/types-alerts';
import type { LocalPushSettings } from '@modules/local-push';
import { alertWords } from '@/strings/alerts';

export interface LockedWays {
  // The Wi-Fi networks on which the phone listens to the field's computer itself.
  wifi: string[];
  // Whether the field has Apple tell this phone.
  apple: boolean;
  // Something that both the field and this build have did not work this time.
  failed: boolean;
}

export const noWays: LockedWays = { wifi: [], apple: false, failed: false };

// What this build of the app has for it; null for what is not in it.
export interface PhoneParts {
  local: {
    mark: () => Promise<string>; configure: (settings: LocalPushSettings) => Promise<void>; clear: () => Promise<void>;
  } | null;
  pushToken: (() => Promise<string>) | null;
}

export interface FieldOfPhone {
  host: string;
  cert: string;
  get: <T>(path: string) => Promise<T>;
  post: <T>(path: string, body?: unknown) => Promise<T>;
}

const path = '/api/v1/notices/phone';

async function listen(field: FieldOfPhone, ways: PhoneWays, local: NonNullable<PhoneParts['local']>): Promise<string[]> {
  if (ways.wifi.length === 0 || field.cert === '') {
    await local.clear();
    return [];
  }
  const settings = {
    wifi: ways.wifi, host: field.host, certificate: field.cert, titles: alertWords.lock, text: alertWords.lockText('{time}'),
  };
  const mark = JSON.stringify(settings);
  if (!ways.listens || (await local.mark()) !== mark) {
    // The field takes back the token it gave before.
    const { token } = await field.post<{ token: string }>(`${path}/key`);
    await local.configure({ ...settings, mark, token });
  }
  return ways.wifi;
}

export async function setUpLocked(field: FieldOfPhone, parts: PhoneParts): Promise<LockedWays> {
  if (parts.local === null && parts.pushToken === null) {
    return noWays;
  }
  let ways: PhoneWays;
  try {
    ways = await field.get<PhoneWays>(path);
  } catch (error) {
    // An older Galaxia has neither way, and a field without accounts cannot tell its phones apart.
    const { status } = error as { status?: number };
    return { ...noWays, failed: status !== 404 && status !== 403 };
  }
  const now = { ...noWays };
  if (parts.local !== null) {
    try {
      now.wifi = await listen(field, ways, parts.local);
    } catch {
      now.failed = true;
    }
  }
  // Without a key in the field nobody asks Apple for anything, this phone's push token too.
  if (parts.pushToken !== null && ways.apple) {
    try {
      await field.post(path, { token: await parts.pushToken() });
      now.apple = true;
    } catch {
      now.failed = true;
    }
  }
  return now;
}

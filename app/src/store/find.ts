// Finds fields on the phone's Wi-Fi, and says what is wrong when a field does not answer.

import { Platform } from 'react-native';
import { FieldClient, FieldError, messageOf } from '@/api/client';
import { usualAddress } from '@/lib/address';
import { orAfter } from '@/lib/time';
import { type Why, whyNoAnswer } from '@/lib/why';
import { t } from '@/strings';
import { fieldLink } from '@modules/field-link';
import { whereIs } from '@/lib/again-at';
import { askField, type FoundField } from './session';
import type { SavedField } from './storage';

const service = '_galaxia-fms._tcp';
// Where a field's computer is when nobody changed anything. Some access points do not pass on what computers announce.
// The last name is what Galaxia Field gives the computer it runs on, which mostly is the same one.
const likelyAddresses = [usualAddress, 'galaxiafms.local:8080', 'join.local:8080'];
const lookForMs = 2500;

export interface FieldNearby { host: string; info: FoundField }

// Something that is wrong, whether the person can put it right in the app's settings, and whether it may get better
// while the app waits.
export interface Trouble {
  text: string;
  settings: boolean;
  waiting: boolean;
  // The way on is the code on the field's own screen.
  scan?: boolean;
}

function look(ms: number): Promise<{ fields: string[]; denied: boolean }> {
  const nothing = { fields: [], denied: false };
  return orAfter(ms + 500, nothing, fieldLink?.look(service, ms).catch(() => nothing) ?? Promise.resolve(nothing));
}

const ownAddress = () => fieldLink?.ownAddress() ?? null;
const hasVpn = () => fieldLink?.hasVpn() ?? false;

function wordsFor(why: Why): Trouble {
  if (why === 'otherNetwork') {
    return { text: t.noAnswer.otherNetwork(ownAddress() ?? ''), settings: false, waiting: true };
  }
  return { text: t.noAnswer[why], settings: why === 'denied', waiting: true };
}

// Whether a computer answers here at once, but does not speak HTTPS.
async function answersWithoutHttps(host: string, known: string): Promise<boolean> {
  if (known === '' || Platform.OS === 'web' || fieldLink === null) { // Without a certificate it was just looked for.
    return false;
  }
  const limitMs = 2000;
  const start = Date.now();
  const cert = await orAfter(limitMs, '', fieldLink.askCertificate(host, limitMs).catch(() => ''));
  if (cert !== '' || Date.now() - start >= limitMs - 100) {
    return false; // It has HTTPS, or is slow, which says nothing about that.
  }
  const open = new FieldClient(host, null, '');
  try {
    await open.get('/api/v1/field', limitMs);
    return true;
  } catch (error) {
    // One from before accounts does not know that, but knows whether it asks for a password.
    return error instanceof FieldError && error.status === 404 &&
      open.get('/api/v1/auth', limitMs).then(() => true, () => false);
  }
}

// What to tell the person about a failure. When nothing answered it looks for the reason, which takes a moment.
// cert is the certificate the field is known by, or '' for an address that was only typed.
export async function explain(error: unknown, host: string, cert = ''): Promise<Trouble> {
  if (!(error instanceof FieldError) || !error.noAnswer) {
    return { text: messageOf(error), settings: false, waiting: false, scan: error instanceof FieldError && error.otherCertificate };
  }
  const [{ denied }, older] = await Promise.all([look(1200), answersWithoutHttps(host, cert)]);
  return wordsFor(whyNoAnswer({ host, own: ownAddress(), denied, vpn: hasVpn(), older }));
}

// Where a field answers that no longer does at its address, or null. It is asked with the certificate the phone knows it by,
// so no other computer can pass for it.
export async function findAgain(field: SavedField): Promise<string | null> {
  if (!field.cert) {
    return null;
  }
  const { fields } = await look(lookForMs);
  return whereIs(field, [...fields, ...likelyAddresses], (host) => askField(host, field.cert, 3000));
}

// One look around: the fields that answer, each once, and what is in the way when there are none.
export async function lookAround(): Promise<{ found: FieldNearby[]; trouble: Trouble | null }> {
  const asking = new Map<string, Promise<FieldNearby | null>>();
  let tooOld: string | null = null;
  const ask = (host: string) => {
    if (!asking.has(host)) {
      asking.set(host, askField(host, '', 3000).then((info) => ({ host, info }), (error) => {
        if (error instanceof FieldError && error.tooOld) {
          tooOld = error.message;
        }
        return null;
      }));
    }
  };
  likelyAddresses.forEach(ask);
  const { fields, denied } = await look(lookForMs);
  fields.forEach(ask);
  const found: FieldNearby[] = [];
  for (const field of await Promise.all(asking.values())) {
    if (field !== null && !found.some((other) => other.info.id === field.info.id)) {
      found.push(field);
    }
  }
  if (found.length === 0 && tooOld !== null) {
    return { found, trouble: { text: tooOld, settings: false, waiting: true } };
  }
  const why = whyNoAnswer({ host: usualAddress, own: ownAddress(), denied, vpn: hasVpn(), older: false });
  return { found, trouble: found.length > 0 || why === 'silent' || why === 'silentWithVpn' ? null : wordsFor(why) };
}

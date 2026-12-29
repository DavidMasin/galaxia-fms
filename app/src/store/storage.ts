// What the app keeps on the phone: the fields it knows, and for each the token of the account that is signed in. All
// of it goes into the phone's keychain, for this phone only. A password is never kept.

import * as SecureStore from 'expo-secure-store';
import { Platform } from 'react-native';
import { type FieldUse, readUse } from '@/lib/field-use';

export interface SavedField {
  id: string;
  name: string;
  host: string;
  usedAt: number;
  // The hash of the field's certificate. A field without one has no accounts, or was saved before there were any.
  cert?: string;
  // The certificate came with a scanned code, not from whoever answered at a typed address.
  scanned?: boolean;
  // What the account signed in here could do when the field last said so; the stop is there before it says so again.
  permissions?: string[];
  // The id of that account's role, for the screen it starts on.
  role?: string;
  // Which of the colours in the theme marks this field on this phone.
  color?: number;
}

const options = { keychainAccessible: SecureStore.WHEN_UNLOCKED_THIS_DEVICE_ONLY };
const memory = new Map<string, string>(); // The browser, used only to develop the app, has no keychain.

async function read(key: string): Promise<string | null> {
  return Platform.OS === 'web' ? (memory.get(key) ?? null) : SecureStore.getItemAsync(key, options);
}

async function write(key: string, value: string | null): Promise<void> {
  if (Platform.OS === 'web') {
    if (value === null) {
      memory.delete(key);
    } else {
      memory.set(key, value);
    }
  } else if (value === null) {
    await SecureStore.deleteItemAsync(key, options);
  } else {
    await SecureStore.setItemAsync(key, value, options);
  }
}

// What the screens of the demo field remember stays apart from what the real ones do, and goes with it.
let apart: Map<string, string> | null = null;
const demoStart: [string, string][] = [['use.demo', 'practice'], ['programming.demo', 'yes']];

export function keepApart(demo: boolean): void {
  apart = demo ? new Map(demoStart) : null;
}

const readOfField = async (key: string) => (apart === null ? read(key) : apart.get(key) ?? null);

async function writeOfField(key: string, value: string | null): Promise<void> {
  if (apart === null) {
    // A screen of the demo may write a moment after it was left.
    return key.endsWith('.demo') ? undefined : write(key, value);
  }
  if (value === null) {
    apart.delete(key);
  } else {
    apart.set(key, value);
  }
}

const tokenKey = (fieldId: string) => `token.${fieldId.replace(/[^A-Za-z0-9._-]/g, '_')}`;

// The keychain can be shut for a moment when iOS starts the app while the phone is still being unlocked. Taking that for
// "no fields" would forget them all with the next one that is added.
async function readPatiently(key: string): Promise<string | null> {
  for (let tries = 1; ; tries++) {
    try {
      return await read(key);
    } catch (error) {
      if (tries === 10) {
        throw error;
      }
      await new Promise((resolve) => setTimeout(resolve, 300));
    }
  }
}

export async function readFields(): Promise<SavedField[]> {
  const text = (await readPatiently('fields')) ?? '[]';
  try {
    const fields = JSON.parse(text) as SavedField[];
    return fields.filter((field) => field.id && field.host).sort((a, b) => b.usedAt - a.usedAt);
  } catch {
    return [];
  }
}

export const writeFields = (fields: SavedField[]) => write('fields', JSON.stringify(fields));
export const readToken = (fieldId: string) => read(tokenKey(fieldId));
export const writeToken = (fieldId: string, token: string | null) => write(tokenKey(fieldId), token);
export const readFlag = async (name: string) => (await readOfField(`flag.${name}`)) === 'yes';
export const setFlag = (name: string) => writeOfField(`flag.${name}`, 'yes');

const fieldUseKey = (fieldId: string) => `use.${fieldId.replace(/[^A-Za-z0-9._-]/g, '_')}`;
export const readFieldUse = async (fieldId: string) => readUse(await readOfField(fieldUseKey(fieldId)));
export const writeFieldUse = (fieldId: string, use: FieldUse) => writeOfField(fieldUseKey(fieldId), use || null);

// Whether this phone tells notices by itself, and the newest one it has told of each field.
export const readNoticesOn = async () => (await read('notices.on')) === 'yes';
export const writeNoticesOn = (on: boolean) => write('notices.on', on ? 'yes' : null);
const toldKey = (fieldId: string) => `notices.told.${fieldId.replace(/[^A-Za-z0-9._-]/g, '_')}`;
export const readNoticesTold = async (fieldId: string) => Number(await readOfField(toldKey(fieldId))) || 0;
export const writeNoticesTold = (fieldId: string, id: number) => writeOfField(toldKey(fieldId), String(id));

const programmingKey = (fieldId: string) => `programming.${fieldId.replace(/[^A-Za-z0-9._-]/g, '_')}`;
export const readHasProgramming = async (fieldId: string) => (await readOfField(programmingKey(fieldId))) === 'yes';
export const writeHasProgramming = (fieldId: string, has: boolean) => writeOfField(programmingKey(fieldId), has ? 'yes' : null);

// What the robot's side screen shows on this phone; null when nobody chose yet.
const sideKey = (fieldId: string) => `side.${fieldId.replace(/[^A-Za-z0-9._-]/g, '_')}`;
export const readSide = (fieldId: string) => readOfField(sideKey(fieldId));
export const writeSide = (fieldId: string, chosen: string) => writeOfField(sideKey(fieldId), chosen);

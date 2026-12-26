// What the app keeps on the phone: the fields it knows, and for each the token of the account that is signed in. All
// of it goes into the phone's keychain, for this phone only. A password is never kept.

import * as SecureStore from 'expo-secure-store';
import { Platform } from 'react-native';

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

const tokenKey = (fieldId: string) => `token.${fieldId.replace(/[^A-Za-z0-9._-]/g, '_')}`;

export async function readFields(): Promise<SavedField[]> {
  try {
    const fields = JSON.parse((await read('fields')) ?? '[]') as SavedField[];
    return fields.filter((field) => field.id && field.host).sort((a, b) => b.usedAt - a.usedAt);
  } catch {
    return [];
  }
}

export const writeFields = (fields: SavedField[]) => write('fields', JSON.stringify(fields));
export const readToken = (fieldId: string) => read(tokenKey(fieldId));
export const writeToken = (fieldId: string, token: string | null) => write(tokenKey(fieldId), token);
export const readFlag = async (name: string) => (await read(`flag.${name}`)) === 'yes';
export const setFlag = (name: string) => write(`flag.${name}`, 'yes');

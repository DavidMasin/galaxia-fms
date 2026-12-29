// The browser, used only to develop the app, has no notices of the phone.

import type { FieldClient } from '@/api/client';
import { type LockedWays, noWays } from './locked-phone';

export type PhoneState = 'on' | 'off' | 'refused' | 'none';

export const phoneState = async (): Promise<PhoneState> => 'none';
export const turnOn = phoneState;
export const turnOff = async (_client: FieldClient) => phoneState();
export const hearLocked = async (_client: FieldClient): Promise<LockedWays> => noWays;
export const openSettings = async () => undefined;
export const shownInApp = async (_count: number) => undefined;
export const leftField = async (_fieldId: string) => undefined;
export const onPressed = (_open: (kind: string) => void) => () => undefined;

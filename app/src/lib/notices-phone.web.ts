// The browser, used only to develop the app, has no notices of the phone.

export type PhoneState = 'on' | 'off' | 'refused' | 'none';

export const phoneState = async (): Promise<PhoneState> => 'none';
export const turnOn = phoneState;
export const turnOff = phoneState;
export const openSettings = async () => undefined;
export const shownInApp = async (_fieldId: string, _count: number, _newest: number) => undefined;
export const clearPhone = async () => undefined;
export const onPressed = (_open: (kind: string) => void) => () => undefined;

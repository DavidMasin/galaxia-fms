// Sets up the part of the app that listens to the field's computer on the field's Wi-Fi while the app is closed: the
// extension in local-push/. iOS starts it on the networks named here, also while the phone is locked.

import { type NativeModule, requireOptionalNativeModule } from 'expo';

export interface LocalPushSettings {
  // What this was made from. Another one means that it has to be set up again.
  mark: string;
  wifi: string[];
  host: string;
  certificate: string;
  // Good for hearing notices and nothing else. It goes into the keychain, all else into iOS's own settings.
  token: string;
  // The words of the lock screen: the titles by kind, and a text with {time} in it.
  titles: Record<string, string>;
  text: string;
}

declare class LocalPushModule extends NativeModule {
  configure(settings: LocalPushSettings): Promise<void>;
  // The mark it is set up with, or '' when it is not.
  mark(): Promise<string>;
  clear(): Promise<void>;
}

// Null in a browser and on Android.
export const localPush = requireOptionalNativeModule<LocalPushModule>('LocalPush');

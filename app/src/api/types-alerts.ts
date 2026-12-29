// The notices of the field's computer: GET /api/v1/notices, and the message "notices" of /api/v1/app/live.

export type NoticeLevel = 'info' | 'warning' | 'problem';

export interface FieldNotice {
  id: number; // Grows with each one that is told.
  key: string; // What it is about. The same thing again has the same key.
  kind: string;
  level: NoticeLevel;
  title: string;
  text: string;
  page: string; // On the FMS's pages, not in the app.
  at: string;
  overAt: string | null; // Null while it is still so.
  count: number;
}

export interface FieldNotices {
  now: string; // The field's clock, by which the times are.
  seen: number; // The newest one this account has looked at. 0 for whoever has no account.
  notices: FieldNotice[]; // Newest first.
}

// How this field can tell a phone whose app is closed: GET /api/v1/notices/phone.
export interface PhoneWays {
  apple: boolean; // Through Apple, as the field has a key for it.
  wifi: string[]; // The field's own Wi-Fi networks, on which a phone can listen by itself.
  listens: boolean; // This phone has a token for that.
}

// What the app makes of the field's notices: which are new, which are worth a word now, and which screen shows the thing.
// Nothing here acts on the field.

import type { FieldNotice, FieldNotices } from '@/api/types-alerts';

export type NoticePage = '/more/programming/computers' | '/more/programming' | '/more/devices' | '/more/notices';

// Older than this, it is in the list and no news any more, as when the app comes back after a while.
const newsForMs = 2 * 60 * 1000;

// Only a page of the app's own, by the kind alone: whatever the field sends, a notice opens no other address.
export function noticePage(kind: string): NoticePage {
  switch (kind) {
    case 'computer':
      return '/more/programming/computers';
    case 'robot':
    case 'battery':
    case 'code':
      return '/more/programming';
    case 'device':
      return '/more/devices';
    default:
      return '/more/notices';
  }
}

export const newestId = (notices: FieldNotice[]) => notices.reduce((newest, notice) => Math.max(newest, notice.id), 0);

// What needs somebody and is new to this person. What is over, or only information, is there for whoever opens the list.
export function unseen(field: FieldNotices, seenHere = 0): FieldNotice[] {
  const seen = Math.max(field.seen, seenHere);
  return field.notices.filter((notice) => notice.id > seen && notice.overAt === null && notice.level !== 'info');
}

// What to say over the stop bar while the app is open: what is new after a notice, and still so.
export function appNews(field: FieldNotices, after: number): FieldNotice[] {
  const now = Date.parse(field.now);
  return unseen({ ...field, seen: after }).filter((notice) => now - Date.parse(notice.at) < newsForMs);
}

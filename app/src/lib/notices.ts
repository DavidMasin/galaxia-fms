// What the app makes of the field's notices: which are new, which are worth a word now, and which screen shows the thing.
// Nothing here acts on the field.

import type { FieldNotice, FieldNotices } from '@/api/types-alerts';
import { alertWords } from '@/strings/alerts';

export type NoticePage = '/more/programming/computers' | '/more/programming' | '/more/devices' | '/more/notices';

// Older than this, it is in the list and no news any more, as when the app comes back after a while.
const newsForMs = 2 * 60 * 1000;
// A phone that looks by itself does so seldom, but what was half an hour ago says little about now.
const phoneNewsForMs = 30 * 60 * 1000;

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

// What is only information counts nowhere: it is there for whoever opens the list.
export function unseen(field: FieldNotices, seenHere = 0): FieldNotice[] {
  const seen = Math.max(field.seen, seenHere);
  return field.notices.filter((notice) => notice.id > seen && notice.level !== 'info');
}

function news(field: FieldNotices, after: number, forMs: number): FieldNotice[] {
  const now = Date.parse(field.now);
  return field.notices.filter((notice) => (
    notice.id > after && notice.overAt === null && notice.level !== 'info' && now - Date.parse(notice.at) < forMs
  ));
}

// What to say over the stop bar while the app is open.
export const appNews = (field: FieldNotices, after: number) => news(field, after, newsForMs);

export interface PhoneNotice { id: string; title: string; body: string; kind: string }

// What the phone itself says after a look at the field. told is the newest one the phone or the app has told already.
export function phoneNews(field: FieldNotices, told: number, timeOf: (iso: string) => string): PhoneNotice[] {
  return news(field, Math.max(told, field.seen), phoneNewsForMs).slice(0, 3).map((notice) => ({
    // The same thing again takes the place of what the phone said about it before.
    id: `notice.${notice.key}`,
    title: alertWords.lock[notice.kind] ?? alertWords.lock.other,
    body: alertWords.lockText(timeOf(notice.at)),
    kind: notice.kind,
  }));
}

export function isNotices(value: unknown): value is FieldNotices {
  return Array.isArray((value as FieldNotices | null | undefined)?.notices);
}

// What the field is used for, as somebody chose on its Practice page. A Galaxia from before 2026-12-29 does not say,
// and then everything is as it was made for an event.

export type FieldUse = 'programming' | 'practice' | 'event' | '';

export function readUse(value: unknown): FieldUse {
  return value === 'programming' || value === 'practice' || value === 'event' ? value : '';
}

// Whether the tournament stands aside.
export function withoutEvent(use: FieldUse): boolean {
  return use === 'programming' || use === 'practice';
}

export type TabId = 'field' | 'match' | 'programming' | 'score' | 'event' | 'more';

export function tabsFor(use: FieldUse, programming: boolean): TabId[] {
  return withoutEvent(use)
    ? ['field', 'match', ...(programming ? ['programming' as const] : []), 'score', 'more']
    : ['field', 'match', 'score', 'event', 'more'];
}

// The tab that a screen belongs to. The tournament without a tab of its own is reached through More.
export function currentTab(segments: string[], tabs: TabId[]): TabId {
  const place = segments[1] ?? 'field';
  if (place === 'more' && segments[2] === 'programming' && tabs.includes('programming')) {
    return 'programming';
  }
  return tabs.find((tab) => tab === place) ?? 'more';
}

// Where the app opens on a field it knows.
export function firstPage(use: FieldUse, programming: boolean): '/field' | '/match' | '/more/programming' {
  return use === 'practice' ? '/match' : use === 'programming' && programming ? '/more/programming' : '/field';
}

import type { FieldNotice, FieldNotices } from '@/api/types-alerts';
import { alertWords } from '@/strings/alerts';
import { isOver, newAlerts } from '../alerts';
import { appNews, isNotices, noticePage, phoneNews, unseen } from '../notices';

const start = Date.parse('2026-12-29T17:00:00Z');
const at = (minutes: number) => new Date(start + minutes * 60000).toISOString();
const notice = (id: number, more: Partial<FieldNotice> = {}): FieldNotice => ({
  id, key: `key.${id}`, kind: 'battery', level: 'warning', title: 'Low', text: 'Change it.', page: '/robot', at: at(0),
  overAt: null, count: 1, ...more,
});
const field = (notices: FieldNotice[], more: Partial<FieldNotices> = {}): FieldNotices => ({ now: at(1), seen: 0, notices, ...more });
const ids = (notices: FieldNotice[]) => notices.map((one) => one.id);

test('new is what came after the last look, without what is only information', () => {
  const now = field([notice(4, { level: 'info' }), notice(3), notice(2), notice(1)], { seen: 1 });
  expect(ids(unseen(now))).toEqual([3, 2]);
  expect(ids(unseen(now, 2))).toEqual([3]);
});

test('the open app tells only what is new, still so and of now', () => {
  expect(ids(appNews(field([notice(3), notice(2, { overAt: at(1) }), notice(1)]), 1))).toEqual([3]);
  expect(appNews(field([notice(3)], { now: at(5) }), 1)).toEqual([]);
  expect(appNews(field([notice(3, { level: 'info' })]), 1)).toEqual([]);
});

test('the phone tells what neither it nor the app has told, for half an hour', () => {
  const told = (more: Partial<FieldNotices>, last = 0) => phoneNews(field([notice(3)], more), last, () => '17:00').length;
  expect(told({ now: at(20) })).toBe(1);
  expect(told({ now: at(31) })).toBe(0);
  expect(told({ now: at(20) }, 3)).toBe(0);
  expect(told({ now: at(20), seen: 3 })).toBe(0);
});

test('the lock screen gets the time and none of the names', () => {
  const [one] = phoneNews(field([notice(1, { kind: 'computer', title: 'Dana asks', text: 'Dana-Laptop, code 1234' })]), 0, () => '17:00');
  expect(one).toEqual({ id: 'notice.key.1', kind: 'computer', title: alertWords.lock.computer, body: alertWords.lockText('17:00') });
  expect(JSON.stringify(one)).not.toMatch(/Dana|1234/);
  expect(phoneNews(field([notice(1, { kind: 'later' })]), 0, () => '')[0].title).toBe(alertWords.lock.other);
});

test('a notice opens only a screen of the app', () => {
  expect(noticePage('computer')).toBe('/more/programming/computers');
  expect(noticePage('https://example.com')).toBe('/more/notices');
});

test('another answer than notices is none', () => {
  expect(isNotices(undefined)).toBe(false);
  expect(isNotices({ notices: null })).toBe(false);
  expect(isNotices(field([]))).toBe(true);
});

test('with notices the app shows those, and no second word on the same', () => {
  const before = { notices: field([notice(1)]), computers: { waiting: 0 }, faults: [] };
  const waiting = notice(2, { key: 'computers.waiting', kind: 'computer' });
  const now = {
    notices: field([waiting, notice(1)]), computers: { waiting: 1 }, faults: [{ device: 'a', binding: 'b', reason: 'c', time: '1' }],
  };
  const alerts = newAlerts(before, now, 0);
  expect(alerts.map((alert) => [alert.key, alert.page])).toEqual([['notice.computers.waiting', '/more/programming/computers']]);
  expect(newAlerts({}, now, 0)).toEqual([]);
  expect(isOver(alerts[0], undefined, undefined, now.notices)).toBe(false);
  expect(isOver(alerts[0], undefined, undefined, field([{ ...waiting, overAt: at(1) }]))).toBe(true);
});

import { isWebPage } from '@/lib/web-pages';

test('a link opens only the pages the app itself leads to', () => {
  expect(isWebPage('/setup/settings')).toBe(true);
  expect(isWebPage('/match_logs/team/5987')).toBe(true);
  for (const path of [undefined, '/logout', '//evil.example', '/setup/teams/generate_wpa_keys', '/setup/settings/../../logout']) {
    expect(isWebPage(path)).toBe(false);
  }
});

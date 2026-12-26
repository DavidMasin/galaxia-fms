// The pages of the FMS that the app opens as they are, because it has no screen of its own for them.

import type { Permission } from '@/lib/permissions';
import { t } from '@/strings';

export const webPages: { path: string; name: string; needs: Permission }[] = [
  { path: '/setup/settings', name: t.more.pages.settings, needs: 'settings' },
  { path: '/setup/games', name: t.more.pages.games, needs: 'settings' },
  { path: '/setup/schedule', name: t.more.pages.schedule, needs: 'settings' },
  { path: '/setup/breaks', name: t.more.pages.breaks, needs: 'settings' },
  { path: '/setup/displays', name: t.more.pages.displays, needs: 'displays' },
  { path: '/setup/lower_thirds', name: t.more.pages.lowerThirds, needs: 'displays' },
  { path: '/setup/sponsor_slides', name: t.more.pages.sponsors, needs: 'settings' },
  { path: '/setup/awards', name: t.more.pages.awards, needs: 'settings' },
  { path: '/setup/judging', name: t.more.pages.judging, needs: 'settings' },
  { path: '/setup/field_testing', name: t.more.pages.fieldTesting, needs: 'settings' },
  { path: '/setup/lighting', name: t.more.pages.lighting, needs: 'lighting' },
  { path: '/setup/obs', name: t.more.pages.obs, needs: 'settings' },
  { path: '/setup/webhooks', name: t.more.pages.webhooks, needs: 'settings' },
];

// Pages that other screens lead to.
const otherPages = ['/setup/devices', '/setup/bindings', '/setup/automation', '/field_control', '/displays/bracket', '/alliance_selection', '/match_review'];

// Any app or web page can send the phone to galaxia://more/web, and some addresses of the FMS do something as soon as
// they are opened, so only the pages that the app itself leads to are opened signed in.
export function isWebPage(path: string | undefined): path is string {
  return path !== undefined && (
    webPages.some((page) => page.path === path) || otherPages.includes(path) || /^\/match_logs\/team\/\d+$/.test(path)
  );
}

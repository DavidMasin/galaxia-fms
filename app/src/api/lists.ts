// Go writes a list that nothing was put into as null. The types say that these lists are always there, so they are made
// empty here, in the one place where every answer comes in, and no screen has to think of it.
const lists = new Set([
  'accounts', 'alliances', 'Alliances', 'breakdown', 'cards', 'channels', 'columns', 'devices', 'edit', 'elements',
  'entries', 'foulTypes', 'fouls', 'games', 'groups', 'invites', 'items', 'Items', 'matches', 'modes', 'panels',
  'permissions', 'phases', 'rankingPoints', 'rankings', 'robots', 'roles', 'rules', 'sessions', 'stations', 'steps',
  'teams', 'values',
]);

export function parseAnswer(text: string): unknown {
  return JSON.parse(text, (key, value) => (value === null && lists.has(key) ? [] : value));
}

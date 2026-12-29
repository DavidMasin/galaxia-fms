// What an account may do, as the field's computer names it. The field checks every request itself; the app only
// uses this to leave out what would be refused.

export type Permission =
  | 'view' | 'run_matches' | 'stop' | 'stop_own' | 'queue' | 'queue_own' | 'displays' | 'devices' | 'lighting'
  | 'field_mode' | 'robot' | 'robot_code' | 'let_in' | 'score' | 'review' | 'referee' | 'settings' | 'accounts';

export function may(permissions: string[] | null, permission: Permission): boolean {
  return permissions !== null && (permissions.includes(permission) || permissions.includes('*'));
}

// The stations whose robots an account may stop: all, only its own team's, or none.
export function stoppableStations(
  permissions: string[] | null, ownTeam: number, teams: Record<string, number>,
): string[] {
  const stations = Object.keys(teams);
  if (may(permissions, 'stop')) {
    return stations;
  }
  if (may(permissions, 'stop_own') && ownTeam > 0) {
    return stations.filter((station) => teams[station] === ownTeam);
  }
  return [];
}

// Puts a practice match on the field in one go: a test match, its teams, and every empty station bypassed, as the
// match would wait for a robot there.

import type { ArenaStatus } from '@/api/types';

export interface PracticeSteps {
  // The number of the match on the field is 0 for a test match.
  match: (command: string, data?: unknown, onMatch?: number) => Promise<unknown>;
  addTeam: (id: number) => Promise<unknown>;
  // The field's own word on which teams it knows.
  knownTeams: () => Promise<number[]>;
}

const places = { R1: 'Red1', R2: 'Red2', R3: 'Red3', B1: 'Blue1', B2: 'Blue2', B3: 'Blue3' } as const;

export function teamNumber(text: string | undefined): number {
  return Number((text ?? '').replace(/\D/g, '')) || 0;
}

// The teams that stand at more than one station.
export function repeated(teams: Record<string, number>): number[] {
  const all = Object.values(teams).filter((team) => team > 0);
  return [...new Set(all.filter((team, index) => all.indexOf(team) !== index))];
}

// What is on the field now, as a start: the next practice match is mostly the last one with a team changed.
export function teamsNow(status: ArenaStatus | undefined, stations: string[]): Record<string, string> {
  return Object.fromEntries(stations.map((station) => {
    const team = status?.AllianceStations[station]?.Team?.Id ?? 0;
    return [station, team > 0 ? String(team) : ''];
  }));
}

export class UnknownTeams extends Error {
  constructor(readonly teams: number[]) {
    super(teams.join(', '));
  }
}

// Fails before anything is changed if the field does not know a team and this account may not add it.
export async function loadPractice(
  steps: PracticeSteps, stations: string[], teams: Record<string, number>, mayAdd: boolean,
): Promise<void> {
  const wanted = stations.map((station) => teams[station] ?? 0).filter((team) => team > 0);
  const known = new Set(wanted.length > 0 ? await steps.knownTeams() : []);
  const unknown = wanted.filter((team) => !known.has(team));
  if (unknown.length > 0 && !mayAdd) {
    throw new UnknownTeams(unknown);
  }
  for (const team of unknown) {
    await steps.addTeam(team);
  }
  await steps.match('load', { MatchId: 0 });
  await steps.match('teams', Object.fromEntries(
    Object.entries(places).map(([station, place]) => [place, stations.includes(station) ? (teams[station] ?? 0) : 0]),
  ), 0);
  // Loading a match has just taken every bypass away, so each of these turns one on.
  for (const station of stations.filter((one) => !((teams[one] ?? 0) > 0))) {
    await steps.match('bypass', station, 0);
  }
}

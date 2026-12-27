// Corrects the stored score of a match on the phone. The field turns the difference between what it has and what it is
// sent into changes with a name and a time, so nothing here has to be told as steps.

import type { AllianceState, GameElement, GameView, RawValue, RealtimeScore } from '@/api/types';

export interface StoredState {
  alliances: Record<string, AllianceState & { bypassed?: Record<string, boolean>; disqualified?: boolean }>;
  field: Record<string, RawValue>;
}

export interface Change {
  alliance: string;
  robot: number;
  element: string;
  op: string;
  value?: unknown;
  bucket?: string;
}

// An empty map comes from the field as null or not at all, and the app's reader makes a list of some of those.
function asMap<T>(value: unknown): Record<string, T> {
  return value === null || value === undefined || Array.isArray(value) ? {} : { ...(value as Record<string, T>) };
}

export function editableState(game: GameView, stored: unknown): StoredState {
  const from = (stored ?? {}) as Partial<StoredState>;
  const alliances = asMap<StoredState['alliances'][string]>(from.alliances);
  return {
    field: asMap(from.field),
    alliances: Object.fromEntries(game.alliances.map(({ id }) => {
      const old = alliances[id] as StoredState['alliances'][string] | undefined;
      return [id, {
        ...old,
        elements: asMap(old?.elements),
        robots: Array.from({ length: game.allianceSize }, (_, index) => asMap<RawValue>(old?.robots?.[index])),
        fouls: Array.isArray(old?.fouls) ? [...old.fouls] : [],
        cards: asMap(old?.cards),
      }];
    })),
  };
}

function changed(element: GameElement, before: RawValue | undefined, change: Change): RawValue {
  const value = { ...before };
  switch (element.type) {
    case 'counter': {
      const phase = change.bucket ?? element.phases.at(-1) ?? '';
      const now = value.counts?.[phase] ?? 0;
      const next = change.op === 'set' ? Number(change.value) : now + (change.op === 'decrement' ? -1 : 1);
      return { ...value, counts: { ...value.counts, [phase]: Math.max(0, next) } };
    }
    case 'boolean':
      // What is off has no part of the match in which it was done.
      return change.value === true
        ? { ...value, bool: true, ...(change.bucket !== undefined && { phase: change.bucket }) } : { ...value, bool: false, phase: undefined };
    case 'enum':
      return { ...value, option: String(change.value), ...(change.bucket !== undefined && { phase: change.bucket }) };
    case 'timer':
      return { ...value, seconds: Number(change.value) };
    default:
      return { ...value, number: Number(change.value) };
  }
}

export function applyChange(game: GameView, state: StoredState, change: Change): StoredState {
  const element = game.elements.find((candidate) => candidate.id === change.element);
  if (element === undefined) {
    return state;
  }
  if (element.scope === 'field') {
    return { ...state, field: { ...state.field, [element.id]: changed(element, state.field[element.id], change) } };
  }
  const alliance = state.alliances[change.alliance];
  if (alliance === undefined) {
    return state;
  }
  const next = element.scope === 'alliance'
    ? { ...alliance, elements: { ...alliance.elements, [element.id]: changed(element, alliance.elements[element.id], change) } }
    : {
      ...alliance,
      robots: alliance.robots.map((robot, index) => (
        index === change.robot - 1 ? { ...robot, [element.id]: changed(element, robot[element.id], change) } : robot
      )),
    };
  return { ...state, alliances: { ...state.alliances, [change.alliance]: next } };
}

type AllianceChange = Partial<StoredState['alliances'][string]>;

export function changeAlliance(state: StoredState, id: string, change: AllianceChange): StoredState {
  return { ...state, alliances: { ...state.alliances, [id]: { ...state.alliances[id], ...change } } };
}

// A foul the field does not have yet needs a number no other foul has; the field gives it its own.
export function addFoul(state: StoredState, id: string, type: string): StoredState {
  const lowest = Math.min(0, ...Object.values(state.alliances).flatMap(({ fouls }) => fouls.map((foul) => foul.id)));
  return changeAlliance(state, id, { fouls: [...state.alliances[id].fouls, { id: lowest - 1, type }] });
}

// The controls of the scoring panels draw a live score, so the stored one is dressed as one.
export function asScore(state: StoredState): RealtimeScore {
  return {
    gameHash: '', seq: 0, winner: '', field: { state: state.field },
    alliances: Object.fromEntries(Object.entries(state.alliances).map(([id, alliance]) => [
      id, { score: 0, foulPoints: 0, breakdown: [], rp: {}, rpTotal: 0, state: alliance },
    ])),
  };
}

// The value without what means nothing: a count of zero, a switch that is off, an empty map.
function meaning(value: unknown): unknown {
  if (Array.isArray(value)) {
    return value.map((each) => meaning(each) ?? null);
  }
  if (value !== null && typeof value === 'object') {
    const kept = Object.entries(value).map(([key, each]) => [key, meaning(each)] as const)
      .filter(([, each]) => each !== undefined).sort(([one], [other]) => (one < other ? -1 : 1));
    return kept.length === 0 ? undefined : Object.fromEntries(kept);
  }
  return value === 0 || value === false || value === '' || value === null ? undefined : value;
}

// Whether nothing would change. A value that was put back counts as unchanged, however it is written down.
export function sameState(a: StoredState, b: StoredState): boolean {
  return JSON.stringify(meaning(a)) === JSON.stringify(meaning(b));
}

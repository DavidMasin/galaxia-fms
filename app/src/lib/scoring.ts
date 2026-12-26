// Which scoring controls a panel shows and what each may do right now. The same rules as the FMS's own panels
// (static/js/score_controls.js); everything comes from the game, and nothing here knows any game.

import type {
  Alliance, AllianceState, Clock, GameElement, GameView, Panel, RawValue, RealtimeScore, ScoreChange,
} from '@/api/types';

export interface PanelSection {
  allianceId: string;
  elements: GameElement[];
}

// The alliances as every page of the FMS puts them beside one another: the game's first one, red, on the right.
export function leftToRight(game: GameView): Alliance[] {
  return [...game.alliances].reverse();
}

export function panelsOf(game: GameView): Panel[] {
  if (game.panels.length > 0) {
    return game.panels;
  }
  const panels: Panel[] = game.alliances.map((alliance) => (
    { id: alliance.id, name: alliance.name, alliances: [alliance.id], groups: [] }
  ));
  if (game.elements.some((element) => element.scope === 'field')) {
    panels.push({ id: 'field', name: 'Field', alliances: [], groups: [] });
  }
  return panels;
}

export function panelSections(game: GameView, panel: Panel): PanelSection[] {
  const groups = panel.groups ?? [];
  const alliances = panel.alliances ?? [];
  const groupShown = (element: GameElement) => groups.length === 0 || groups.includes(element.group);
  const visible = game.elements.filter((element) => !element.hidden).sort((a, b) => a.order - b.order);

  const sections: PanelSection[] = [];
  const fieldElements = visible.filter((element) => (
    element.scope === 'field' && ((alliances.length === 0 && groupShown(element)) || groups.includes(element.group))
  ));
  if (fieldElements.length > 0) {
    sections.push({ allianceId: '', elements: fieldElements });
  }
  const allianceElements = visible.filter((element) => element.scope !== 'field' && groupShown(element));
  if (allianceElements.length > 0) {
    for (const id of alliances.length > 0 ? alliances : game.alliances.map((alliance) => alliance.id)) {
      if (game.alliances.some((alliance) => alliance.id === id)) {
        sections.push({ allianceId: id, elements: allianceElements });
      }
    }
  }
  return sections;
}

// What a referee may change: the field's elements, then each alliance's.
export function refereeSections(game: GameView): PanelSection[] {
  const elements = game.elements.filter((element) => !element.hidden && element.edit.includes('referee'))
    .sort((a, b) => a.order - b.order);
  const sections: PanelSection[] = [];
  const field = elements.filter((element) => element.scope === 'field');
  const alliance = elements.filter((element) => element.scope !== 'field');
  if (field.length > 0) {
    sections.push({ allianceId: '', elements: field });
  }
  if (alliance.length > 0) {
    sections.push(...game.alliances.map(({ id }) => ({ allianceId: id, elements: alliance })));
  }
  return sections;
}

export function rawValue(
  score: RealtimeScore | undefined, element: GameElement, allianceId: string, robot: number,
): RawValue | undefined {
  if (!score) {
    return undefined;
  }
  if (element.scope === 'field') {
    return score.field?.state?.[element.id];
  }
  const state: AllianceState | undefined = score.alliances?.[allianceId]?.state;
  if (element.scope === 'alliance') {
    return state?.elements?.[element.id];
  }
  return state?.robots?.[robot - 1]?.[element.id];
}

// Says whether a person in the role may change an element now: during a phase the element accepts, during the
// grace time after such a phase, and always once the match is over.
export function editable(game: GameView, element: GameElement, role: 'scorer' | 'referee', clock: Clock): boolean {
  if (clock.state === 'post') {
    return true;
  }
  const phase = game.phases[clock.phaseIndex];
  if (clock.state !== 'running' || !element.edit.includes(role) || !phase) {
    return false;
  }
  if (element.phases.includes(phase.id)) {
    return true;
  }
  for (let i = clock.phaseIndex - 1; i >= 0; i--) {
    if (clock.matchTimeSec - game.phases[i + 1].start >= game.scoreGrace) {
      return false;
    }
    // A pause has no grace of its own; that of the phase before it carries on through it.
    if (game.phases[i].robots !== 'disabled') {
      return element.phases.includes(game.phases[i].id);
    }
  }
  return false;
}

// After the match the clock no longer says which phase a change belongs to, so the person does.
export function needsPhase(element: GameElement): boolean {
  return element.type === 'counter' ||
    ((element.type === 'boolean' || element.type === 'enum') && element.phasePoints === true);
}

export function counterTotal(raw: RawValue | undefined): number {
  return Object.values(raw?.counts ?? {}).reduce((sum, count) => sum + count, 0);
}

export function selectedOption(element: GameElement, raw: RawValue | undefined): string {
  return raw?.option || element.options?.[0]?.id || '';
}

export function timerSeconds(raw: RawValue | undefined, matchTimeSec: number): number {
  const seconds = raw?.seconds ?? 0;
  return raw?.running ? seconds + Math.max(0, matchTimeSec - (raw.since ?? 0)) : seconds;
}

export function inGrid(element: GameElement): boolean {
  return element.type === 'boolean' && element.scope !== 'robot' && Boolean(element.row) && Boolean(element.column);
}

export function formatNumber(value: number | undefined): string {
  return value === undefined ? '' : String(Math.round(value * 100) / 100);
}

export function describeChange(game: GameView, change: ScoreChange, teamAt: (a: string, r: number) => number): string {
  const parts: string[] = [];
  const alliance = game.alliances.find((candidate) => candidate.id === change.alliance);
  if (alliance) {
    parts.push(alliance.name);
  }
  if (change.robot && change.robot > 0) {
    parts.push(String(teamAt(change.alliance ?? '', change.robot) || `Robot ${change.robot}`));
  }
  const element = game.elements.find((candidate) => candidate.id === change.element);
  const name = element?.name ?? change.element;
  let value: unknown = change.value;
  if (element?.type === 'enum') {
    value = element.options?.find((option) => option.id === value)?.name ?? value;
  } else if (typeof value === 'boolean') {
    value = value ? 'yes' : 'no';
  }
  switch (change.op) {
    case 'increment':
      parts.push(`${name} +${value ?? 1}`);
      break;
    case 'decrement':
      parts.push(`${name} −${value ?? 1}`);
      break;
    case 'timer_start':
      parts.push(`${name} started`);
      break;
    case 'timer_stop':
      parts.push(`${name} stopped`);
      break;
    default:
      parts.push(`${name}: ${value}`);
  }
  const phase = game.phases.find((candidate) => candidate.id === (change.bucket || change.phase));
  if (phase) {
    parts.push(phase.name);
  }
  return parts.join(' · ');
}

// The card a press on a team's button asks for next. A second yellow is reached through the card's secondBecomes,
// and a card that disqualifies cannot be a team's first.
export function nextCard(game: GameView, current: string, carried: boolean): string {
  const start = game.cards.findIndex((card) => card.id === current);
  for (const card of game.cards.slice(start + 1)) {
    const becomesSecond = Boolean(card.secondBecomes) && (carried || current === card.id);
    if ((becomesSecond ? card.secondBecomes : card.id) === current) {
      continue;
    }
    if (!becomesSecond && card.disqualifies && current === '' && !carried) {
      continue;
    }
    return card.id;
  }
  return '';
}

// The physical station of a robot: R1 to R3 for the game's first alliance and B1 to B3 for its second.
export function stationId(game: GameView, allianceId: string, robot: number): string {
  return ['R', 'B'][game.alliances.findIndex((alliance) => alliance.id === allianceId)] + robot;
}

export function allianceOfStation(game: GameView | undefined, station: string): Alliance | undefined {
  return game?.alliances[station.startsWith('B') ? 1 : 0];
}

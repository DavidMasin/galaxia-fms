// The films of the field's cameras, as the field's computer knows them. No film comes to the phone: it shows which there
// are, and leads to DogLog Studio for those that are there.

import type { FieldClient } from '@/api/client';
import type { FilmComputer, FilmReport } from '@/api/types-recordings';
import type { Recording } from '@/api/types';
import type { Tone } from '@/components/ui';
import { ifThere, isFresh, type SeenRobot } from '@/lib/programming';
import { f } from '@/strings/recordings';

export interface Film extends FilmReport {
  // The name of the computer that has it, and whether that still reports. Its address is nothing for the phone.
  computer: string;
  live: boolean;
  // What people call its cameras.
  cameraNames: string[];
}
export interface Films { computers: FilmComputer[]; films: Film[] }

// Null when the field has nothing that records: an older Galaxia, or no camera computer.
export function filmsOf(answer: { receivers?: FilmComputer[] | null } | null | undefined): Films | null {
  const computers = (answer?.receivers ?? []).filter(({ recorder, recordings }) => recorder === true || (recordings ?? []).length > 0);
  if (computers.length === 0) {
    return null;
  }
  const films = computers.flatMap((computer) => (computer.recordings ?? []).map((film) => ({
    ...film, computer: computer.computer ?? '', live: computer.live,
    // A computer that went silent in the middle of a film says for ever that it goes on.
    goingOn: film.goingOn && computer.live,
    cameraNames: (film.cameras ?? []).map((name) => (computer.cameras ?? []).find((camera) => camera.name === name)?.label || name),
  })));
  return { computers, films: films.sort((a, b) => Date.parse(b.started) - Date.parse(a.started)) };
}

export const loadFilms = (client: FieldClient) => ifThere(() => client.get<{ receivers: FilmComputer[] | null }>('/api/v1/cameras')).then(filmsOf);

export const filmTitle = (film: Pick<FilmReport, 'match' | 'kind'>) => film.match || (Object.hasOwn(f.kinds, film.kind) ? f.kinds[film.kind] : f.one);

const eveningEndsAt = 5; // As on the field's own pages: what is filmed after midnight is of the evening before.

function dayOf(time: number): Date {
  const date = new Date(time);
  return new Date(date.getFullYear(), date.getMonth(), date.getDate() - (date.getHours() < eveningEndsAt ? 1 : 0));
}

// The films by evening, in the order they come.
export function evenings(films: Film[], now = Date.now()): { key: string; title: string; films: Film[] }[] {
  const today = dayOf(now);
  const yesterday = new Date(today.getFullYear(), today.getMonth(), today.getDate() - 1);
  const found: { key: string; title: string; films: Film[] }[] = [];
  for (const film of films) {
    const day = dayOf(Date.parse(film.started));
    const key = day.toDateString();
    if (found[found.length - 1]?.key !== key) {
      const title = key === today.toDateString() ? f.today : key === yesterday.toDateString() ? f.yesterday
        : `${day.getDate()}.${day.getMonth() + 1}.${day.getFullYear()}`;
      found.push({ key, title, films: [] });
    }
    found[found.length - 1].films.push(film);
  }
  return found;
}

// How a film stands with DogLog, or null when there is nothing to say: DogLog is off, or this field knows nothing of it.
export function dogLogWord(film: Pick<FilmReport, 'doglog'>): { text: string; short: string; tone: Tone } | null {
  const state = film.doglog?.state ?? '';
  if (!Object.hasOwn(f.doglog.states, state)) {
    return null;
  }
  return { text: f.doglog.states[state], short: f.doglog.short[state], tone: state === 'registered' ? 'good' : state === 'problem' ? 'warn' : 'muted' };
}

const studioRun = /^https:\/\/doglog\.studio\/runs\/[a-z0-9]{20,64}$/;

// The address comes from a report that anybody who may watch the field can send, so the phone opens only a run in Studio.
export function studioLink(film: Pick<FilmReport, 'doglog'>): string | null {
  const { state, link } = film.doglog ?? {};
  return state === 'registered' && typeof link === 'string' && studioRun.test(link) ? link : null;
}

// Whether a moment can be marked now, and what to say about it. A mark is kept in the robot's recording, as those of the
// FMS's Robot page are, and the camera program takes that beside its film. The referee's own mark goes another way. Without one
// that goes on, the field would put the mark into the one before.
export function marking(robot: SeenRobot | undefined, filming: boolean, now: number): { can: boolean; words: string } {
  if (robot?.resting) {
    return { can: false, words: f.mark.resting };
  }
  if (robot === undefined || !isFresh(robot, now) || robot.enabled === null || robot.enabled === undefined) {
    return { can: false, words: f.mark.notKnown };
  }
  if (!robot.enabled) {
    return { can: false, words: f.mark.disabled };
  }
  if (robot.recording?.goingOn !== true) {
    return { can: false, words: f.mark.notRecorded };
  }
  return { can: true, words: filming ? f.mark.filming : f.mark.robot };
}

export interface Marked { recording: string; at: number }

const sameMomentSec = 2;
const pause = (ms: number) => new Promise<void>((resolve) => { setTimeout(resolve, ms); });

// Marks the moment pressedAt. When the field does not answer, it may have the mark all the same, so its recording is
// looked at before anything is sent again: one press is one mark. The moment stays that of the press.
export async function markMoment(
  client: Pick<FieldClient, 'get' | 'post'>, robot: SeenRobot, pressedAt: number, now = Date.now, wait = pause,
): Promise<Marked> {
  const recording = robot.recording!;
  const known = new Set((recording.marks ?? []).map(({ at }) => at));
  // heardAt is when the robot last said something, and the recording's length is of when the field was asked.
  const expected = recording.seconds + (pressedAt - robot.heardAt! - (robot.age ?? 0) * 1000) / 1000;
  const noAnswer = (error: unknown) => {
    const { status, otherCertificate } = error as { status?: number; otherCertificate?: boolean };
    return status === 0 && otherCertificate !== true;
  };
  let send = true;
  for (let round = 0; round < 3; round++) {
    try {
      if (!send) {
        const { marks } = await client.get<Recording>(`/api/v1/robot/recordings/${encodeURIComponent(recording.id)}`);
        const mine = (marks ?? []).find(({ at }) => !known.has(at) && Math.abs(at - expected) <= sameMomentSec);
        if (mine !== undefined) {
          return { recording: recording.id, at: mine.at };
        }
      }
      return await client.post<Marked>('/api/v1/robot/marks', { text: '', ago: Math.max(0, now() - pressedAt) / 1000 });
    } catch (error) {
      if (!noAnswer(error)) {
        throw error;
      }
      send = false;
      await wait(1000);
    }
  }
  throw new Error(f.mark.unsure);
}

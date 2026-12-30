// The films of the demo field: one of each time its robot was enabled. Nothing is opened from here, so none has a link.

import type { FilmComputer, FilmReport } from '@/api/types-recordings';
import type { DemoField } from './field';

export function demoFilms(field: DemoField): Pick<FilmComputer, 'live' | 'recorder' | 'doglog'> & { recording: boolean; recordings: FilmReport[] } {
  const recordings = field.recordings().map((robot, index): FilmReport => ({
    id: `film ${robot.id}`, kind: 'enable', match: 'Robot enabled', started: robot.started, seconds: robot.seconds, goingOn: robot.goingOn,
    cameras: ['cam1', 'cam2'], robots: [robot.id], kept: robot.starred,
    doglog: robot.goingOn ? { state: 'off' } : index === 0 ? { state: 'waiting' } : { state: 'registered', run: `galaxia-${robot.id}` },
  }));
  const waiting = recordings.filter(({ doglog }) => doglog?.state === 'waiting').length;
  return { live: true, recorder: true, recording: recordings.some(({ goingOn }) => goingOn), recordings, doglog: { connected: true, storage: 'Demo', waiting, problem: '' } };
}

// The films of the field's cameras, as GET /api/v1/cameras tells them. The films themselves stay on the computer that made
// them. What an older camera program or an older Galaxia does not say is left out.

export interface FilmDogLog {
  // off, waiting, copying, registered or problem.
  state: string;
  // The run's name, and the address that opens it in DogLog Studio once that is known.
  run?: string;
  link?: string;
  problem?: string;
}

export interface FilmReport {
  id: string;
  // match, enable, hand or clip.
  kind: string;
  match: string;
  started: string;
  seconds: number;
  goingOn: boolean;
  cameras: string[] | null;
  // The field's recordings of the robot that go with it.
  robots?: string[] | null;
  kept?: boolean;
  doglog?: FilmDogLog | null;
}

export interface FilmComputer {
  address: string;
  computer?: string;
  live: boolean;
  // It records, and it does so now.
  recorder?: boolean;
  recording?: boolean;
  cameras: { name: string; label?: string }[] | null;
  recordings?: FilmReport[] | null;
  doglog?: { connected?: boolean; storage?: string; waiting?: number; problem?: string } | null;
}

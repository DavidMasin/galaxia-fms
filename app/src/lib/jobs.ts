// What a channel of a field device does: the jobs the field offers for it, and the few questions each asks. The rules
// are those of the FMS's Devices page (static/js/device_jobs.js).

export interface JobOption { id: string; name: string; needs?: string[] | null }
export interface JobQuestion {
  id: string;
  kind: 'choice' | 'many' | 'number' | 'text' | 'yes_no' | 'calibrate';
  label: string;
  help?: string;
  optional?: boolean;
  default?: unknown;
  onDemand?: boolean;
  options?: JobOption[] | null;
}
export interface DeviceJob {
  id: string;
  group: string;
  title: string;
  about: string;
  warning?: string;
  suggested: boolean;
  questions: JobQuestion[] | null;
}
export type Answers = Record<string, unknown>;

export function firstAnswers(job: DeviceJob): Answers {
  return Object.fromEntries((job.questions ?? []).flatMap((question) => (
    question.default === undefined || question.default === null ? [] : [[question.id, question.default]]
  )));
}

// Some questions only follow from the answer to another one.
export function askedNow(job: DeviceJob, answers: Answers): JobQuestion[] {
  const questions = job.questions ?? [];
  return questions.filter((question) => !question.onDemand || questions.some((other) => (
    (other.options ?? []).some((option) => option.id === String(answers[other.id]) && (option.needs ?? []).includes(question.id))
  )));
}

export function answered(answers: Answers, id: string, value: unknown): Answers {
  const next = { ...answers };
  if (value === '' || value === undefined) {
    delete next[id];
  } else {
    next[id] = value;
  }
  return next;
}

// The question that still has to be answered before the job can be saved.
export function unanswered(job: DeviceJob, answers: Answers): JobQuestion | undefined {
  return askedNow(job, answers).find((question) => {
    const answer = answers[question.id];
    return !question.optional && question.kind !== 'calibrate' && question.kind !== 'yes_no'
      && (answer === undefined || answer === '' || (Array.isArray(answer) && answer.length === 0));
  });
}

const rounded = (value: number) => Number(value.toPrecision(6));

// Two readings, one of nothing and one of something known, give what a reading is worth.
export function calibration(zero: number, known: number, worth: number): { scale: number; offset: number } | null {
  const span = known - zero;
  return span === 0 || worth === 0 || !Number.isFinite(worth)
    ? null : { scale: rounded(worth / span), offset: rounded(-zero * worth / span) };
}

import { type Href, router } from 'expo-router';
import { type FieldClient, FieldError } from '@/api/client';
import type { Account } from '@/api/types';
import { readFieldUse, readHasProgramming, writeFieldUse, writeHasProgramming } from '@/store/storage';
import { readUse } from './field-use';
import { firstScreen, type FirstScreen } from './first-screen';
import { may } from './permissions';
import { hasProgramming } from './programming';
import { orAfter } from './time';

// As the phone remembers the field: asking it would keep the app closed until it answers.
export async function rememberedFirst(field: { id: string; role?: string }): Promise<FirstScreen> {
  try {
    return firstScreen(field.role, await readFieldUse(field.id), await readHasProgramming(field.id));
  } catch {
    return '/field';
  }
}

// Somebody who has just signed in should not land on a screen that is not theirs, so the field is asked what it is for. The
// sign-in is done by then: an answer that takes longer than this is not waited for.
const learnForMs = 1500;

export async function learnField(id: string, client: FieldClient, { permissions }: Account): Promise<void> {
  const use = client.get<{ use?: string }>('/api/v1/field-use', learnForMs).then(
    (answer) => writeFieldUse(id, readUse(answer?.use)),
    (error) => (error instanceof FieldError && error.status === 404 ? writeFieldUse(id, '') : undefined),
  );
  const programming = hasProgramming(client, may(permissions, 'robot'), may(permissions, 'let_in'))
    .then((has) => writeHasProgramming(id, has));
  await orAfter(learnForMs, undefined, Promise.allSettled([use, programming]));
}

// Goes to the field's own screens and leaves the ones that led there: nobody goes back to a sign-in they have done.
export async function enterField(field: { id: string; role?: string }): Promise<void> {
  const first = await rememberedFirst(field);
  if (router.canDismiss()) {
    router.dismissAll();
  }
  router.replace(first as Href);
}

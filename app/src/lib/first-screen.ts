// Which screen a person sees first: what the field is used for decides, and for some roles what they came to do.

import { type FieldUse, firstPage, withoutEvent } from './field-use';

export type FirstScreen = '/field' | '/match' | '/more/programming' | '/score';

// role is the id of the account's role, or undefined if the phone does not know it. An older Galaxia does not have all of
// these, and a newer one may have others: whoever has none of them starts where the field's use says.
export function firstScreen(role: string | undefined, use: FieldUse, programming: boolean): FirstScreen {
  switch (role) {
    case 'programmer':
      return programming ? '/more/programming' : firstPage(use, programming);
    case 'driver':
      return withoutEvent(use) ? '/match' : '/field';
    case 'scorer':
    case 'referee':
      return withoutEvent(use) ? firstPage(use, programming) : '/score';
    default:
      return firstPage(use, programming);
  }
}

// A user name to begin with, from the name on an invitation. Names in other letters than these give none.
export function suggestedUsername(name: string): string {
  const parts = name.trim().toLowerCase().normalize('NFD').replace(/[\u0300-\u036f]/g, '').split(/\s+/);
  return parts.every((part) => /^[a-z0-9._'-]+$/.test(part)) ? parts.join('.').replace(/'/g, '').slice(0, 40) : '';
}

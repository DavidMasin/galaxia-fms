import type { FieldClient } from '@/api/client';
import type { Access, AccessChoice, AccessDevice, AccessReach, AccessThing, Account, Role } from '@/api/types';

// Who can reach what, or null when the field's computer runs a Galaxia that cannot say yet.
export async function loadAccess(client: FieldClient): Promise<Access | null> {
  try {
    return await client.get<Access>('/api/v1/access');
  } catch (error) {
    if ((error as { status?: number }).status === 404) {
      return null;
    }
    throw error;
  }
}

// No account is asked for these: the field decides the first three for a device, and anybody may join the queue. A
// switch for them would do nothing.
const notAsked = ['network', 'internet', 'share', 'queue_own'];

// What nobody can lose: everyone who is signed in may watch, and whoever may stop a robot keeps the stop.
const kept = ['view', 'stop', 'stop_own'];

export interface Right { id: string; name: string; on: boolean; fromRole: boolean; fixed: boolean }

// What an account of this kind may do. canTake: this Galaxia can also take away what comes with the kind.
export function rightsOf(
  names: { id: string; name: string }[], role: Role | undefined, account: Pick<Account, 'extra' | 'withheld'> | undefined,
  changed: Record<string, boolean>, canTake: boolean,
): Right[] {
  return names.filter(({ id }) => !notAsked.includes(id)).map(({ id, name }) => {
    const fromRole = role?.permissions.includes(id) ?? false;
    const now = (fromRole || (account?.extra ?? []).includes(id)) && !(account?.withheld ?? []).includes(id);
    return { id, name, fromRole, on: changed[id] ?? now, fixed: fromRole && (!canTake || kept.includes(id)) };
  });
}

// The added permissions as an older Galaxia takes them: the whole list. What the app does not show stays as it is.
export function extraAfter(extra: string[] | null | undefined, changed: Record<string, boolean>): string[] {
  const added = new Set(extra ?? []);
  for (const [id, on] of Object.entries(changed)) {
    if (on) {
      added.add(id);
    } else {
      added.delete(id);
    }
  }
  return [...added];
}

export function reachOf(device: AccessDevice, thing: string): AccessReach | undefined {
  return (device.reach ?? []).find((reach) => reach.thing === thing);
}

// The choices somebody can still make. Closing Galaxia or the field to a computer the field needs is refused there.
export function choicesFor(device: AccessDevice, thing: AccessThing): AccessChoice[] {
  if (device.fixed) {
    return [];
  }
  const guarded = Boolean(device.needed) && ['galaxia', 'field'].includes(thing.id);
  const now = reachOf(device, thing.id)?.choice ?? '';
  return (thing.choices ?? []).filter((choice) => choice.value === now || !(choice.old || (guarded && choice.closes)));
}

// Whether a choice, that closes nothing, lets a device in without anybody signing in on it.
export function opensWithoutSignIn(thing: string, value: string): boolean {
  return ['galaxia', 'field'].includes(thing) && !['', 'blocked'].includes(value);
}

// Whether to show who may open this computer: not where nothing could keep others out.
export function showsOpenedBy(device: AccessDevice): boolean {
  const opened = device.openedBy;
  return Boolean(opened && (opened.setup || opened.guarded || reachOf(device, 'computers')?.choice));
}

// The computers that could open this one.
export function otherComputers(devices: AccessDevice[], device: AccessDevice): AccessDevice[] {
  const from = device.openedBy?.from ?? [];
  return inOrder(devices.filter((other) => (
    !other.fixed && other.mac !== device.mac && (['computer', 'ds'].includes(other.kind) || from.includes(other.mac))
  )));
}

// Devices that are there now first, then by name.
export function inOrder(devices: AccessDevice[]): AccessDevice[] {
  return [...devices].sort((a, b) => Number(b.online) - Number(a.online) || deviceName(a).localeCompare(deviceName(b)));
}

export function deviceName(device: AccessDevice): string {
  return device.name || device.vendor || device.ip || device.mac;
}

// Names come from the devices themselves, so a long one must not push everything else off the screen.
export function short(text: string, most = 48): string {
  const line = text.replace(/\s+/g, ' ').trim();
  const letters = [...line];
  return letters.length > most ? `${letters.slice(0, most - 1).join('')}…` : line;
}

// Whether this Galaxia lets an account end by itself.
export function knowsEnds(access: Access | null | undefined): boolean {
  return access?.people?.some((person) => person.endsAt !== undefined) ?? false;
}

const months = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];

// By the phone's clock: "28 Dec, 5:00".
export function moment(iso: string): string {
  const at = new Date(iso);
  return `${at.getDate()} ${months[at.getMonth()]}, ${at.getHours()}:${String(at.getMinutes()).padStart(2, '0')}`;
}

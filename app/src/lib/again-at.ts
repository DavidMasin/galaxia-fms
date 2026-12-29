// A field whose computer got another address is still the same field, and the phone finds it again by itself. Only the
// certificate it is known by proves that: anybody can say to be a field, with its name and its id.

export interface Known { id: string; host: string; cert?: string }
export interface Answering { host: string; info: { id: string; cert: string } }

export const isSame = (known: Known, answering: Answering) => (
  known.cert !== undefined && known.cert !== '' && known.id === answering.info.id && known.cert === answering.info.cert
);

// Where each known field answers now, by its id, and which of those that answer the phone does not know. One that only says
// to be a known field is among the second, and connecting to it says what is wrong.
export function sortNearby<A extends Answering>(known: Known[], answering: A[]): { here: Map<string, string>; others: A[] } {
  const here = new Map<string, string>();
  const others: A[] = [];
  for (const one of answering) {
    const field = known.find((each) => isSame(each, one) || (!each.cert && each.id === one.info.id && each.host === one.host));
    if (field === undefined) {
      others.push(one);
    } else {
      here.set(field.id, one.host);
    }
  }
  return { here, others };
}

// Asks the addresses all at once whether the field is there. ask fails where it is not, or where the certificate is another.
export async function whereIs(
  known: Known, hosts: string[], ask: (host: string) => Promise<Answering['info']>,
): Promise<string | null> {
  const elsewhere = [...new Set(hosts)].filter((host) => host !== known.host);
  const found = await Promise.all(elsewhere.map((host) => ask(host).then((info) => isSame(known, { host, info }), () => false)));
  return elsewhere.find((_, index) => found[index]) ?? null;
}

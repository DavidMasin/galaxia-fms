import { sortNearby, whereIs } from '@/lib/again-at';
import { firstScreen, suggestedUsername } from '@/lib/first-screen';
import { untilRead } from '@/lib/until-read';

test('each role starts where its work is', () => {
  expect(firstScreen('programmer', 'practice', true)).toBe('/more/programming');
  expect(firstScreen('programmer', 'practice', false)).toBe('/match');
  expect(firstScreen('driver', 'programming', true)).toBe('/match');
  expect(firstScreen('driver', 'event', true)).toBe('/field');
  expect(firstScreen('scorer', 'event', false)).toBe('/score');
  expect(firstScreen('referee', 'practice', false)).toBe('/match');
});

test('everybody else starts where the use of the field says, as before', () => {
  for (const role of ['admin', 'operator', 'mentor', 'something new', undefined]) {
    expect(firstScreen(role, 'programming', true)).toBe('/more/programming');
    expect(firstScreen(role, 'practice', true)).toBe('/match');
    expect(firstScreen(role, 'event', true)).toBe('/field');
    expect(firstScreen(role, '', false)).toBe('/field');
  }
});

test('a user name is suggested only from a name that can be one', () => {
  expect(suggestedUsername('Dana')).toBe('dana');
  expect(suggestedUsername('  Zoë  O\'Neil ')).toBe('zoe.oneil');
  for (const none of ['', '   ', 'דנה', 'Dana דנה', 'Dana 😀']) {
    expect(suggestedUsername(none)).toBe('');
  }
  expect(suggestedUsername('a'.repeat(60))).toHaveLength(40);
});

const known = { id: 'field-a', host: '10.0.100.5:8080', cert: 'aa' };
const at = (host: string, id: string, cert: string) => ({ host, info: { id, cert } });

test('a known field is found at another address by its certificate, never by its name or id alone', () => {
  const same = at('10.0.100.77:8080', 'field-a', 'aa');
  const pretender = at('10.0.100.66:8080', 'field-a', 'bb');
  const other = at('10.0.100.5:8080', 'field-b', 'cc');
  const { here, others } = sortNearby([known], [pretender, other, same]);
  expect([...here]).toEqual([['field-a', '10.0.100.77:8080']]);
  expect(others).toEqual([pretender, other]);
  // Somebody else at the very address of the field is not it either.
  expect(sortNearby([known], [at(known.host, 'field-a', 'bb')]).here.size).toBe(0);
});

test('two fields with the same address are two fields', () => {
  const second = { id: 'field-b', host: known.host, cert: 'cc' };
  expect([...sortNearby([known, second], [at(known.host, 'field-b', 'cc')]).here.keys()]).toEqual(['field-b']);
});

test('a lost field is looked for elsewhere, and only it is taken', async () => {
  const answers: Record<string, { id: string; cert: string }> = {
    'one:8080': { id: 'field-a', cert: 'bb' }, 'two:8080': { id: 'field-b', cert: 'cc' }, 'three:8080': { id: 'field-a', cert: 'aa' },
  };
  const asked: string[] = [];
  const ask = async (host: string) => {
    asked.push(host);
    if (!(host in answers)) {
      throw new Error('no answer');
    }
    return answers[host];
  };
  expect(await whereIs(known, [known.host, 'one:8080', 'none:8080', 'two:8080', 'three:8080', 'three:8080'], ask)).toBe('three:8080');
  expect(asked).toEqual(['one:8080', 'none:8080', 'two:8080', 'three:8080']);
  expect(await whereIs(known, ['one:8080', 'two:8080'], ask)).toBeNull();
  expect(await whereIs({ ...known, cert: '' }, ['three:8080'], ask)).toBeNull();
});

test('fields that cannot be read are not known yet, never none', async () => {
  let shut = 3;
  const written: string[][] = [];
  const read = async () => {
    if (shut-- > 0) {
      throw new Error('the keychain is shut');
    }
    return ['school', 'event'];
  };
  const failed = jest.fn();
  let known: string[] | undefined;
  const start = untilRead(read, async () => {
    expect(known).toBeUndefined(); // While it waits there is no list that anything could be added to.
  }, failed).then((fields) => {
    known = fields;
  });
  await start;
  written.push([...known!, 'new']);
  expect(failed).toHaveBeenCalledTimes(3);
  expect(written).toEqual([['school', 'event', 'new']]);
});

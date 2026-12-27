import { parseAnswer } from '@/api/lists';

test('a list that the field left empty is a list', () => {
  const answer = parseAnswer('{"StationChecks":{"R1":{"Light":"off","Items":null}},"teams":null}');
  expect(answer).toEqual({ StationChecks: { R1: { Light: 'off', Items: [] } }, teams: [] });
});

test('what may really be missing stays missing', () => {
  const text = '{"Team":null,"DsConn":null,"result":null,"startedAt":null,"data":null,"change":null}';
  expect(parseAnswer(text)).toEqual(JSON.parse(text));
});

test('a list with something in it is left alone', () => {
  expect(parseAnswer('{"items":[{"code":null}],"count":0}')).toEqual({ items: [{ code: null }], count: 0 });
});

import { fieldColors, freeColor } from '@/theme/field-colors';

test('each field gets a colour that no other one has, while there are some left', () => {
  const used: number[] = [];
  for (const _ of fieldColors) {
    used.push(freeColor(used));
  }
  expect(new Set(used).size).toBe(fieldColors.length);
  expect(freeColor([1, undefined, 0])).toBe(2);
  expect(freeColor([...used, 0])).toBe(1);
});

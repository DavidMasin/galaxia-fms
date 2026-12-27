// The colours that tell the fields on this phone apart. None of them means anything else in the app: red and blue are
// the alliances, and green, amber and red say how something is.
export const fieldColors = ['#8f63e8', '#d1549a', '#1f9c94', '#a07a4f', '#6f7f99'];

// The first colour that no other field has, or one that few have.
export function freeColor(used: (number | undefined)[]): number {
  const times = fieldColors.map((_, index) => used.filter((color) => color === index).length);
  return times.indexOf(Math.min(...times));
}

export const fieldColor = (color: number | undefined) => fieldColors[(color ?? 0) % fieldColors.length];

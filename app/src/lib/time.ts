// What the promise gives, or instead after ms, also if the phone never lets go of it.
export function orAfter<T>(ms: number, instead: T, promise: Promise<T>): Promise<T> {
  let timer: ReturnType<typeof setTimeout>;
  const late = new Promise<T>((resolve) => {
    timer = setTimeout(() => resolve(instead), ms);
  });
  return Promise.race([promise, late]).finally(() => clearTimeout(timer));
}

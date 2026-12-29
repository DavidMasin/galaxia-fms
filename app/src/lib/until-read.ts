// Reads something that the phone may not give out yet, again and again until it does. onFail hears of each failure, so that
// nobody takes "not known yet" for "nothing there": what is written after that would replace what could not be read.
export async function untilRead<T>(read: () => Promise<T>, pause: () => Promise<void>, onFail: () => void): Promise<T> {
  for (;;) {
    try {
      return await read();
    } catch {
      onFail();
      await pause();
    }
  }
}

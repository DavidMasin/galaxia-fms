// Whether the field at an address is still the one a token is from. Every field's computer usually has the same address, so
// a phone that comes to another field finds that one where the first was, and must not hand it the first one's token.

// For how long a stop still trusts the last answer after the connection broke: asking first could cost the one answer
// that gets through a bad Wi-Fi. Nobody carries a phone to another field in that time.
export const stopTrustsForMs = 15000;

export class SameField {
  private sure = false;
  private other = false;
  private confirmedAt = 0;
  private asking: Promise<boolean> | null = null;

  // ask gets the id of the field that answers, and fails if none does.
  constructor(private ask: () => Promise<boolean>, private now: () => number = Date.now) {}

  // The connection broke: whoever answers next may be another one.
  unsure(): void {
    this.sure = false;
  }

  // Asks, also if it was sure. It fails if nobody answers.
  confirm(): Promise<boolean> {
    this.asking ??= this.ask().then((same) => {
      this.sure = same;
      this.other = !same;
      this.confirmedAt = same ? this.now() : 0;
      return same;
    }).finally(() => {
      this.asking = null;
    });
    return this.asking;
  }

  async mayTell(isStop: boolean): Promise<boolean> {
    if (this.sure || (isStop && !this.other && this.confirmedAt > 0 && this.now() - this.confirmedAt < stopTrustsForMs)) {
      return true;
    }
    return this.confirm();
  }
}

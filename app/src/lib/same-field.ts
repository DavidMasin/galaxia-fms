// Whether the field at an address is still the one a token is from. Every field's computer usually has the same address, so
// a phone that comes to another field finds that one where the first was, and must not hand it the first one's token.

// For how long after a break a stop still trusts what was sure until then: asking first could cost the one answer
// that gets through a bad Wi-Fi. Nobody carries a phone to another field in that time.
export const stopTrustsForMs = 15000;

export class SameField {
  private sure = false;
  private other = false;
  // When it was last sure; a break starts the time in which a stop may still go.
  private sureUntil: number | null = null;
  private asking: Promise<boolean> | null = null;

  // ask gets the id of the field that answers, and fails if none does.
  constructor(private ask: () => Promise<boolean>, private now: () => number = Date.now) {}

  // The connection broke: whoever answers next may be another one.
  unsure(): void {
    if (this.sure) {
      this.sureUntil = this.now();
    }
    this.sure = false;
  }

  // Asks, also if it was sure. It fails if nobody answers.
  confirm(): Promise<boolean> {
    this.asking ??= this.ask().then((same) => {
      this.sure = same;
      this.other = !same;
      if (!same) {
        this.sureUntil = null;
      }
      return same;
    }).finally(() => {
      this.asking = null;
    });
    return this.asking;
  }

  async mayTell(isStop: boolean): Promise<boolean> {
    if (this.sure || (isStop && !this.other && this.sureUntil !== null && this.now() - this.sureUntil < stopTrustsForMs)) {
      return true;
    }
    return this.confirm();
  }
}

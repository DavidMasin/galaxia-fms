// Whether the field at an address is still the one a token is from. Every field's computer usually has the same address, so
// a phone that comes to another field finds that one where the first was, and must not hand it the first one's token.

// For how long after a break a stop still trusts what was sure until then: asking first could cost the one answer
// that gets through a bad Wi-Fi. Nobody carries a phone to another field in that time.
export const stopTrustsForMs = 15000;

// For how long anything else trusts the last word of the field. The live connection hears from it more often than that,
// so while it holds nothing has to be asked. A phone that slept, or lost the field without noticing yet, asks.
export const trustsForMs = 1000;

export class SameField {
  private other = false;
  // When the field was last known to be the same one.
  private heardAt: number | null = null;
  private broken = false;
  private breaks = 0;
  private asking: Promise<boolean> | null = null;
  // What to do at a break with requests that are on their way: iOS sends some of them again by itself, to whoever
  // answers then.
  onBreak: () => void = () => undefined;

  // ask gets the id of the field that answers, and fails if none does.
  constructor(private ask: () => Promise<boolean>, private now: () => number = Date.now) {}

  // The connection broke: whoever answers next may be another one.
  unsure(): void {
    this.breaks++;
    this.broken = true;
    this.onBreak();
  }

  // Something came over the live connection, which was opened to this field and has held since.
  heard(): void {
    if (!this.broken && !this.other && this.heardAt !== null) {
      this.heardAt = this.now();
    }
  }

  // Asks, also if it was sure. It fails if nobody answers.
  confirm(): Promise<boolean> {
    this.asking ??= this.askNow().finally(() => {
      this.asking = null;
    });
    return this.asking;
  }

  private async askNow(): Promise<boolean> {
    const breaks = this.breaks;
    const same = await this.ask();
    if (same && breaks !== this.breaks) {
      // The answer is from before the break.
      throw new Error('the connection broke');
    }
    this.other = !same;
    this.broken = !same;
    this.heardAt = same ? this.now() : null;
    return same;
  }

  async mayTell(isStop: boolean): Promise<boolean> {
    const since = this.heardAt === null || this.other ? Infinity : this.now() - this.heardAt;
    if (isStop ? since < stopTrustsForMs : !this.broken && since < trustsForMs) {
      return true;
    }
    return this.confirm();
  }
}

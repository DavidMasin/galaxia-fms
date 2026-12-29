// SPDX-License-Identifier: MIT

package galaxia;

/**
 * Counts how many shots go in, by a beam in the field's goal. Call fired() at each shot and periodic() in every loop.
 * Use it in test mode: without the field every shot counts as "not known", and nothing waits for it.
 */
public final class ShotTest {
  private static final double FLIGHT = 2.0; // [s] A ball that takes longer has missed.

  private final Field.Sensor beam = Field.sensor("goal/beam");
  private final Field.Counter goals = beam.counter();
  private final Field.Lamp strip = Field.lamp("goal/strip");
  private long firedAt; // [ns] 0 without a ball in the air.
  private int shots;
  private int scored;
  private int unknown;

  /** One ball left the shooter. The next one is fired once this one is decided. */
  public void fired() {
    Field.mark("shot"); // A stopwatch from this mark to the beam measures the flight.
    goals.reset();
    firedAt = System.nanoTime();
  }

  /** Whether a ball is still in the air. It ends by itself after two seconds, also without the field. */
  public boolean isWaiting() {
    return firedAt != 0;
  }

  public void periodic() {
    if (!isWaiting()) {
      return;
    }
    boolean isIn = goals.get() > 0;
    if (!isIn && System.nanoTime() - firedAt < FLIGHT * 1e9) {
      return;
    }
    firedAt = 0;
    if (!isIn && !beam.isOnline()) {
      unknown++;
    } else {
      shots++;
      scored += isIn ? 1 : 0;
      strip.show(isIn ? "green" : "red");
    }
    System.out.println(result());
  }

  /** Such as "7 of 10 shots went in". */
  public String result() {
    return scored + " of " + shots + " shots went in"
        + (unknown > 0 ? ", " + unknown + " not known without the field" : "");
  }
}

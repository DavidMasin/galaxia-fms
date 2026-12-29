// SPDX-License-Identifier: MIT

package galaxia;

/**
 * Prints every cycle that a stopwatch of the field measured, such as from the intake to the goal, and says whether it was
 * the best since the program started. Call periodic() in every loop.
 */
public final class CycleTimer {
  private final Field.Result stopwatch;
  private final Field.Lamp display;
  private double best = Double.POSITIVE_INFINITY;

  /** The stopwatch's id and a display's name, both as they stand on the Programming page. */
  public CycleTimer(String stopwatch, String display) {
    this.stopwatch = Field.stopwatch(stopwatch);
    this.display = Field.lamp(display);
  }

  public void periodic() {
    if (!stopwatch.isNew()) {
      return;
    }
    double seconds = stopwatch.last(0);
    boolean isBest = seconds < best;
    best = Math.min(best, seconds);
    String text = String.format(java.util.Locale.ROOT, "%.2f s%s", seconds, isBest ? " best" : "");
    display.show(text);
    System.out.println("Cycle: " + text);
  }
}

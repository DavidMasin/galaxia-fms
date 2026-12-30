// SPDX-License-Identifier: MIT

package frc.robot;

import dev.doglog.DogLog;
import org.wpilib.hardware.led.AddressableLED;
import org.wpilib.hardware.led.AddressableLEDBuffer;
import org.wpilib.system.Timer;

/**
 * A light that a camera sees and the log knows, to check that a film and a log are lined up. It flashes white for a third
 * of a second, and Moment/Light is true in the log for just as long. In the film the light has to come on where the value
 * turns true, or one or two pictures later: the program's loop, the strip and the camera each take a little.
 *
 * <p>It is a light and nothing that moves, so it may flash at any time.
 */
public final class Moment {
  /** Long enough for ten pictures of a camera with 30 a second. */
  public static final double SECONDS = 0.33;

  private final AddressableLED strip;
  private final AddressableLEDBuffer dark;
  private final AddressableLEDBuffer bright;
  private double endsAt;
  private boolean lit;

  /**
   * @param port The SmartIO port that the strip is on
   * @param length How many lights the strip has
   */
  public Moment(int port, int length) {
    strip = new AddressableLED(port);
    strip.setLength(length);
    dark = new AddressableLEDBuffer(length);
    bright = new AddressableLEDBuffer(length);
    for (int light = 0; light < length; light++) {
      bright.setRGB(light, 255, 255, 255);
    }
    strip.setData(dark);
  }

  /** Lets the light flash once, from the next {@link #periodic} on. */
  public void flash() {
    endsAt = Timer.getMonotonicTimestamp() + SECONDS;
  }

  /** Call this in robotPeriodic. The light and the value change here, in the same loop. */
  public void periodic() {
    boolean light = Timer.getMonotonicTimestamp() < endsAt;
    if (light != lit) {
      lit = light;
      strip.setData(light ? bright : dark);
    }
    DogLog.log("Moment/Light", light);
  }
}

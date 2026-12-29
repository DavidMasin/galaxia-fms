package frc.robot.lib;

import java.util.HashMap;
import java.util.Map;
import org.wpilib.networktables.BooleanPublisher;
import org.wpilib.networktables.BooleanSubscriber;
import org.wpilib.networktables.DoublePublisher;
import org.wpilib.networktables.DoubleSubscriber;
import org.wpilib.networktables.IntegerSubscriber;
import org.wpilib.networktables.NetworkTableInstance;
import org.wpilib.networktables.NetworkTablesJNI;
import org.wpilib.networktables.PubSubOption;
import org.wpilib.networktables.StringPublisher;
import org.wpilib.networktables.StringSubscriber;

/**
 * The field's sensors and lights for robot code, while the robot is worked on (Galaxia FMS, docs/programming.md). The
 * names, such as "goal/beam", stand on the Programming page of Galaxia.
 *
 * <p>For tests only. The field may be silent at any time, and at a competition there is nothing here at all, so the
 * robot must play without it. Never make a motor wait for one of these sensors without a limit of its own.
 */
public final class GalaxiaField {
  private static final double SILENCE = 1.5; // [s]
  private static final String ROOT = "/Galaxia/";

  private static final NetworkTableInstance nt = NetworkTableInstance.getDefault();
  // Every change arrives, and at once.
  private static final PubSubOption[] fast = {PubSubOption.periodic(0.01), PubSubOption.SEND_ALL};

  private static final IntegerSubscriber heartbeat = nt.getIntegerTopic(ROOT + "Heartbeat").subscribe(-1);
  private static final BooleanSubscriber stopped = nt.getBooleanTopic(ROOT + "Stopped").subscribe(false);

  private static final Map<String, BooleanSubscriber> switches = new HashMap<>();
  private static final Map<String, IntegerSubscriber> counts = new HashMap<>();
  private static final Map<String, DoubleSubscriber> numbers = new HashMap<>();
  private static final Map<String, StringSubscriber> texts = new HashMap<>();
  private static final Map<String, BooleanPublisher> flagsOut = new HashMap<>();
  private static final Map<String, DoublePublisher> numbersOut = new HashMap<>();
  private static final Map<String, StringPublisher> textsOut = new HashMap<>();

  private GalaxiaField() {}

  /** Whether the field spoke in the last moment. Without it every sensor reads as nothing. */
  public static boolean isConnected() {
    var last = heartbeat.getAtomic();
    return last.value >= 0 && NetworkTablesJNI.now() - last.timestamp < SILENCE * 1e6;
  }

  /** Whether a sensor's device is connected to the field now. */
  public static boolean isOnline(String sensor) {
    return isConnected() && flag("Field/" + sensor.split("/")[0] + "/Online").get();
  }

  /** Whether a sensor is on; false also when its device is away. */
  public static boolean isOn(String sensor) {
    return isOnline(sensor) && flag("Field/" + sensor).get();
  }

  /** What a counter or a measuring sensor says, or otherwise when its device is away. */
  public static double value(String sensor, double otherwise) {
    return isOnline(sensor) ? numbers.computeIfAbsent(sensor,
        name -> nt.getDoubleTopic(ROOT + "Field/" + name).subscribe(0, fast)).get(otherwise) : otherwise;
  }

  /** The last text a reader read, or "" when its device is away. */
  public static String text(String sensor) {
    return isOnline(sensor) ? texts.computeIfAbsent(sensor,
        name -> nt.getStringTopic(ROOT + "Field/" + name).subscribe("", fast)).get() : "";
  }

  /**
   * How often a sensor came on since Galaxia was started. It also counts what passed between two loops of the robot;
   * compare it with an earlier value. Call it once at the start, so that the first value is there in time.
   */
  public static long count(String sensor) {
    return counts.computeIfAbsent(sensor,
        name -> nt.getIntegerTopic(ROOT + "Count/" + name).subscribe(0, fast)).get();
  }

  /** Whether a stop of the field is pressed. It is news, and no safety: only the Driver Station stops a robot. */
  public static boolean isStopPressed() {
    return isConnected() && stopped.get();
  }

  /** Switches a lamp. Somebody has to allow it on the Programming page first. */
  public static void ask(String output, boolean on) {
    flagOut("Ask/" + output).set(on);
  }

  /** Sets a level from 0 to 1, or shows a number. */
  public static void ask(String output, double value) {
    numbersOut.computeIfAbsent(output, name -> nt.getDoubleTopic(ROOT + "Ask/" + name).publish(fast)).set(value);
  }

  /**
   * Lights, a text or a sound: "green", "blink red 200", "progress blue 0.5", "off"; "Hello"; "buzzer". An empty text
   * gives the output back to the field.
   */
  public static void ask(String output, String words) {
    textsOut.computeIfAbsent(output, name -> nt.getStringTopic(ROOT + "Ask/" + name).publish(fast)).set(words);
  }

  /** A moment of the program that a stopwatch of the Programming page can go by, such as "shoot". */
  public static void mark(String name, boolean on) {
    flagOut("Mark/" + name).set(on);
  }

  private static BooleanSubscriber flag(String name) {
    return switches.computeIfAbsent(name, key -> nt.getBooleanTopic(ROOT + key).subscribe(false, fast));
  }

  private static BooleanPublisher flagOut(String name) {
    return flagsOut.computeIfAbsent(name, key -> nt.getBooleanTopic(ROOT + key).publish(fast));
  }
}

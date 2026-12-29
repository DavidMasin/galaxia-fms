// The field's library for robot code. Put this file into the robot project as src/main/java/galaxia/Field.java, also when
// the robot is written in Kotlin. Nothing in it has to be changed. Guide: docs/programming.md of Galaxia FMS.
// SPDX-License-Identifier: MIT

package galaxia;

import java.io.InputStreamReader;
import java.nio.charset.StandardCharsets;
import java.util.HashMap;
import java.util.Map;
import java.util.Properties;
import java.util.function.Supplier;
import org.wpilib.networktables.BooleanPublisher;
import org.wpilib.networktables.BooleanSubscriber;
import org.wpilib.networktables.DoublePublisher;
import org.wpilib.networktables.DoubleSubscriber;
import org.wpilib.networktables.GenericSubscriber;
import org.wpilib.networktables.IntegerSubscriber;
import org.wpilib.networktables.NetworkTableInstance;
import org.wpilib.networktables.NetworkTablesJNI;
import org.wpilib.networktables.PubSubOption;
import org.wpilib.networktables.Publisher;
import org.wpilib.networktables.StringPublisher;
import org.wpilib.networktables.StringSubscriber;

/**
 * The practice field's sensors and lamps for robot code, while the robot is worked on. The names, such as "goal/beam",
 * stand on the Programming page of Galaxia.
 *
 * <pre>{@code
 * private final Field.Sensor beam = Field.sensor("goal/beam");
 * private final Field.Counter shots = beam.counter();
 *
 * Field.lamp("goal/strip").show(beam.isOn() ? "green" : "blink red");
 * Field.mark("shot");
 * }</pre>
 *
 * <p>Without a field, at a competition or at home, every sensor reads as nothing, lamps and marks do nothing, and
 * nothing here throws or waits. So the robot has to play without it: a sensor of the field must never be the only
 * thing that ends a movement. Nothing here can move a part of the field or stop a robot.
 */
public final class Field {
  private static final double SILENCE = 1.5; // [s] Galaxia speaks twice a second.
  private static final String ROOT = "/Galaxia/";
  private static final PubSubOption FAST = PubSubOption.periodic(0.01);

  // Null where NetworkTables cannot be had, such as a unit test without WPILib's native libraries.
  private static final NetworkTableInstance nt = orNull(NetworkTableInstance::getDefault);
  private static final IntegerSubscriber heartbeat =
      orNull(() -> nt.getIntegerTopic(ROOT + "Heartbeat").subscribe(-1));
  private static final BooleanSubscriber stopped = orNull(() -> nt.getBooleanTopic(ROOT + "Stopped").subscribe(false));
  private static final StringSubscriber problem = orNull(() -> nt.getStringTopic(ROOT + "Problem").subscribe(""));

  private static final long startNanos = System.nanoTime();
  private static final long startTicks = nt == null ? 0 : NetworkTablesJNI.now();
  private static double ticksPerSecond;

  private static final Map<String, Sensor> sensors = new HashMap<>();
  private static final Map<String, Lamp> lamps = new HashMap<>();
  private static final Map<String, Result> results = new HashMap<>();
  private static final Map<String, StringPublisher> texts = new HashMap<>();
  private static final Map<String, BooleanPublisher> marks = new HashMap<>();
  private static final Map<String, String> uses = new HashMap<>();

  static {
    publishCode();
  }

  private Field() {}

  /**
   * Tells the field which code this is, from the file that galaxia-build.gradle puts into the program. Using anything
   * else here does the same, so only a program that uses nothing else needs it, once in its Robot constructor.
   */
  public static void start() {}

  /** Whether the field spoke in the last moment. Without it every sensor reads as nothing. */
  public static boolean isConnected() {
    if (heartbeat == null) {
      return false;
    }
    var last = heartbeat.getAtomic();
    return last.value >= 0 && NetworkTablesJNI.now() - last.timestamp < SILENCE * ticksPerSecond();
  }

  /**
   * NetworkTables counts its time in microseconds up to the alphas of WPILib 2027 and in nanoseconds since its betas.
   * Both have the same names, so this looks at how fast it runs.
   */
  private static synchronized double ticksPerSecond() {
    if (ticksPerSecond == 0) {
      long real = System.nanoTime() - startNanos;
      long ticks = NetworkTablesJNI.now() - startTicks;
      if (real < 20_000_000) {
        return 1e9; // Too early to tell, and too early for the field to have fallen silent.
      }
      ticksPerSecond = ticks > real / 30 ? 1e9 : 1e6;
    }
    return ticksPerSecond;
  }

  /**
   * Whether a stop of the field is pressed, as far as the field is heard: false also means "not known". It is news and
   * no safety. Only the Driver Station stops the robot.
   */
  public static boolean isStopPressed() {
    return isConnected() && stopped != null && stopped.get();
  }

  /** Why the field did not do the last thing it refused, such as a lamp that nobody has allowed yet, or "". */
  public static String problem() {
    return isConnected() && problem != null ? problem.get() : "";
  }

  /** A sensor of the field by its name, such as "goal/beam". */
  public static synchronized Sensor sensor(String name) {
    return sensors.computeIfAbsent(clean(name, "Field/", "Count/"), Sensor::new);
  }

  /**
   * A lamp, light strip or display of the field by its name, such as "goal/strip". It lights once somebody has allowed
   * it on the Programming page. Anything that could move is refused there.
   */
  public static synchronized Lamp lamp(String name) {
    return lamps.computeIfAbsent(clean(name, "Ask/"), Lamp::new);
  }

  /** Plays a sound once, such as {@code play("goal/horn", "buzzer")}. Call it at the moment, not in every loop. */
  public static synchronized void play(String output, String sound) {
    String name = clean(output, "Ask/");
    use(name, "sound");
    StringPublisher out = text("Ask/" + name);
    if (out != null && sound != null) {
      out.set(sound);
      out.set(""); // Otherwise it would play again whenever Galaxia connects again.
    }
  }

  /** What a stopwatch of the Programming page measured, by its id, such as "line-to-goal". */
  public static synchronized Result stopwatch(String id) {
    return results.computeIfAbsent("Stopwatch/" + clean(id, "Stopwatch/"), Result::new);
  }

  /** What any measurement of the Programming page gave, by its id. Galaxia 1.3.0 has only stopwatches. */
  public static synchronized Result measurement(String id) {
    return results.computeIfAbsent("Measure/" + clean(id, "Measure/"), Result::new);
  }

  /** Marks this moment, such as "shot", for the stopwatches and in the field's recording of the robot. */
  public static synchronized void mark(String name) {
    mark(name, true);
    mark(name, false);
  }

  /** Marks something that lasts: when it begins and when it ends. It may be called in every loop. */
  public static synchronized void mark(String name, boolean on) {
    BooleanPublisher out = marks.computeIfAbsent(
        clean(name, "Mark/").replaceAll("[^A-Za-z0-9_-]", "-"),
        key -> orNull(() -> nt.getBooleanTopic(ROOT + "Mark/" + key).publish(FAST, PubSubOption.SEND_ALL)));
    if (out != null) {
      out.set(on);
    }
  }

  /** Tells the field a fact about this code, such as {@code code("GitSHA", BuildConstants.GIT_SHA)}. */
  public static synchronized void code(String fact, String value) {
    StringPublisher out = value == null || value.isBlank() ? null : text("Code/" + clean(fact, "Code/"));
    if (out != null) {
      out.set(value);
    }
  }

  /** One sensor of the field. */
  public static final class Sensor {
    private final String name;
    private final BooleanSubscriber online;
    private BooleanSubscriber isOn;
    private DoubleSubscriber number;
    private StringSubscriber words;
    private IntegerSubscriber count;
    private GenericSubscriber counted;

    private Sensor(String name) {
      this.name = name;
      String device = name.split("/", 2)[0];
      online = orNull(() -> nt.getBooleanTopic(ROOT + "Field/" + device + "/Online").subscribe(false, FAST));
    }

    /** Whether the field is there and this sensor's device is connected to it. */
    public boolean isOnline() {
      return isConnected() && online != null && online.get();
    }

    /** Whether it is on, such as a beam that something breaks. False also when its device is away. */
    public synchronized boolean isOn() {
      if (isOn == null) {
        use(name, "switch");
        isOn = orNull(() -> nt.getBooleanTopic(ROOT + "Field/" + name).subscribe(false, FAST));
      }
      return isOnline() && isOn != null && isOn.get();
    }

    /** What it measures or has counted, or otherwise when its device is away. */
    public synchronized double value(double otherwise) {
      if (number == null) {
        use(name, "number");
        number = orNull(() -> nt.getDoubleTopic(ROOT + "Field/" + name).subscribe(0, FAST));
      }
      return isOnline() && number != null ? number.get(otherwise) : otherwise;
    }

    /** The last text a reader read, or "" when its device is away. */
    public synchronized String text() {
      if (words == null) {
        use(name, "text");
        words = orNull(() -> nt.getStringTopic(ROOT + "Field/" + name).subscribe("", FAST));
      }
      return isOnline() && words != null ? words.get() : "";
    }

    /**
     * Counts how often it comes on from now on, also what passed between two loops. Make it once, as a field of the
     * class, and not at the moment of the shot: the field's first count takes a moment to arrive.
     */
    public Counter counter() {
      return new Counter(this);
    }

    /** The field's own count since Galaxia started, or -1 as long as none has come. */
    private synchronized long total() {
      if (count == null) {
        use(name, "count");
        count = orNull(() -> nt.getIntegerTopic(ROOT + "Count/" + name).subscribe(-1, FAST));
        // A device that counts by itself says its count as its value.
        counted = orNull(() -> nt.getTopic(ROOT + "Field/" + name).genericSubscribe(FAST));
      }
      long total = count == null ? -1 : count.get();
      if (total < 0 && counted != null) {
        total = (long) counted.getDouble(-1);
      }
      // The field says every count it has before its first sign of life, so this sensor has none yet.
      return total < 0 && isOnline() ? 0 : total;
    }
  }

  /** Counts a sensor for one part of the code. Two of them do not disturb each other. */
  public static final class Counter {
    private final Sensor sensor;
    private long seen = -1;
    private long counted;

    private Counter(Sensor sensor) {
      this.sensor = sensor;
      get();
    }

    /** How often the sensor came on since the counter was made or set to zero. */
    public synchronized long get() {
      long total = sensor.total();
      if (total >= 0) {
        if (seen >= 0) {
          counted += total >= seen ? total - seen : total; // Less than before: Galaxia started again.
        }
        seen = total;
      }
      return counted;
    }

    public synchronized void reset() {
      get();
      counted = 0;
    }
  }

  /** One lamp, light strip or display of the field. Every method may be called in every loop. */
  public static final class Lamp {
    private final String name;
    private Publisher out;
    private Object shown;

    private Lamp(String name) {
      this.name = name;
    }

    /** Switches a lamp on. */
    public void on() {
      set(true);
    }

    /** Switches a lamp off. It stays off for the field's own signals too, until {@link #giveBack}. */
    public void off() {
      set(false);
    }

    public void set(boolean on) {
      ask(on);
    }

    /** Sets a brightness from 0 to 1, or shows a number on a display. */
    public void set(double value) {
      if (Double.isFinite(value)) {
        ask(value);
      }
    }

    /** Lights or a text: "green", "blink red 200", "progress blue 0.5", "off"; "Hello" on a display. */
    public void show(String words) {
      if (words != null) {
        ask(words);
      }
    }

    /** Gives it back to the field, which shows on it what it would without robot code. */
    public synchronized void giveBack() {
      if (shown != null) {
        ask("");
      }
    }

    private synchronized void ask(Object value) {
      if (value.equals(shown)) {
        return;
      }
      use(name, "lamp");
      // A topic has one type as long as somebody publishes it.
      if (out != null && shown.getClass() != value.getClass()) {
        out.close();
        out = null;
      }
      String topic = ROOT + "Ask/" + name;
      if (value instanceof Boolean on) {
        out = out != null ? out : orNull(() -> nt.getBooleanTopic(topic).publish(FAST));
        if (out != null) {
          ((BooleanPublisher) out).set(on);
        }
      } else if (value instanceof Double level) {
        out = out != null ? out : orNull(() -> nt.getDoubleTopic(topic).publish(FAST));
        if (out != null) {
          ((DoublePublisher) out).set(level);
        }
      } else {
        out = out != null ? out : orNull(() -> nt.getStringTopic(topic).publish(FAST));
        if (out != null) {
          ((StringPublisher) out).set((String) value);
        }
      }
      shown = value;
    }
  }

  /** The results of a stopwatch or another measurement of the Programming page. */
  public static final class Result {
    private final DoubleSubscriber value;
    private long seen;

    private Result(String topic) {
      value = orNull(() -> nt.getDoubleTopic(ROOT + topic).subscribe(0, FAST, PubSubOption.KEEP_DUPLICATES));
    }

    /** The last result, in seconds for a stopwatch, or otherwise when there is none. */
    public double last(double otherwise) {
      return isConnected() && value != null ? value.get(otherwise) : otherwise;
    }

    /** True once after each new result. */
    public synchronized boolean isNew() {
      long at = value == null ? 0 : value.getAtomic().timestamp;
      boolean isNew = at > seen;
      seen = Math.max(at, seen);
      return isNew && isConnected();
    }
  }

  /** Tells the field what this code uses, so that its page can say when there is no such thing. */
  private static synchronized void use(String name, String as) {
    String before = uses.get(name);
    // Everything that turns on can be counted, so a count says the least about a sensor.
    if (as.equals(before) || before != null && as.equals("count")) {
      return;
    }
    uses.put(name, as);
    StringPublisher out = text("Uses/" + name);
    if (out != null) {
      out.set(as);
    }
  }

  private static synchronized StringPublisher text(String topic) {
    return texts.computeIfAbsent(topic,
        key -> orNull(() -> nt.getStringTopic(ROOT + key).publish(FAST, PubSubOption.SEND_ALL)));
  }

  /** A name as it stands on the page, also when a whole topic was copied from there. */
  private static String clean(String name, String... folders) {
    String cleaned = name == null ? "" : name.strip();
    for (String folder : folders) {
      if (cleaned.startsWith(ROOT + folder)) {
        cleaned = cleaned.substring(ROOT.length() + folder.length());
      }
    }
    return cleaned;
  }

  private static void publishCode() {
    try (var file = Field.class.getResourceAsStream("/galaxia-code.properties")) {
      if (file != null) {
        var facts = new Properties();
        facts.load(new InputStreamReader(file, StandardCharsets.UTF_8));
        for (String fact : facts.stringPropertyNames()) {
          code(fact, facts.getProperty(fact));
        }
      }
    } catch (Exception | LinkageError unreadable) {
      // The field then does not know which code this is, and everything else works.
    }
  }

  private static <T> T orNull(Supplier<T> make) {
    try {
      return make.get();
    } catch (RuntimeException | LinkageError noNetworkTables) {
      return null;
    }
  }
}

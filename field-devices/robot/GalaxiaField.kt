package frc.robot.lib

import org.wpilib.networktables.BooleanPublisher
import org.wpilib.networktables.BooleanSubscriber
import org.wpilib.networktables.DoublePublisher
import org.wpilib.networktables.DoubleSubscriber
import org.wpilib.networktables.IntegerSubscriber
import org.wpilib.networktables.NetworkTableInstance
import org.wpilib.networktables.NetworkTablesJNI
import org.wpilib.networktables.PubSubOption
import org.wpilib.networktables.StringPublisher
import org.wpilib.networktables.StringSubscriber

/**
 * The field's sensors and lights for robot code, while the robot is worked on
 * (Galaxia FMS, docs/programming.md). The names, such as "goal/beam", stand on
 * the Programming page of Galaxia.
 *
 * For tests only. The field may be silent at any time, and at a competition
 * there is nothing here at all, so the robot must play without it. Never make a
 * motor wait for one of these sensors without a limit of its own.
 */
object GalaxiaField {
    private const val SILENCE = 1.5 // [s]
    private const val ROOT = "/Galaxia/"

    private val nt = NetworkTableInstance.getDefault()
    // Every change arrives, and at once.
    private val fast =
        arrayOf(PubSubOption.periodic(0.01), PubSubOption.SEND_ALL)

    private val heartbeat =
        nt.getIntegerTopic(ROOT + "Heartbeat").subscribe(-1)
    private val stopped = nt.getBooleanTopic(ROOT + "Stopped").subscribe(false)

    private val switches = mutableMapOf<String, BooleanSubscriber>()
    private val counts = mutableMapOf<String, IntegerSubscriber>()
    private val numbers = mutableMapOf<String, DoubleSubscriber>()
    private val texts = mutableMapOf<String, StringSubscriber>()
    private val flagsOut = mutableMapOf<String, BooleanPublisher>()
    private val numbersOut = mutableMapOf<String, DoublePublisher>()
    private val textsOut = mutableMapOf<String, StringPublisher>()

    /**
     * Whether the field spoke in the last moment. Without it every sensor reads
     * as nothing.
     */
    val isConnected: Boolean
        get() {
            val last = heartbeat.atomic
            return last.value >= 0 &&
                NetworkTablesJNI.now() - last.timestamp < SILENCE * 1e6
        }

    /**
     * Whether a stop of the field is pressed. It is news, and no safety: only
     * the Driver Station stops a robot.
     */
    val isStopPressed: Boolean
        get() = isConnected && stopped.get()

    /** Whether a sensor's device is connected to the field now. */
    fun isOnline(sensor: String) =
        isConnected && flag("Field/${sensor.substringBefore('/')}/Online").get()

    /** Whether a sensor is on; false also when its device is away. */
    fun isOn(sensor: String) = isOnline(sensor) && flag("Field/$sensor").get()

    /** What a counter or a measuring sensor says, or null without its device. */
    fun value(sensor: String): Double? {
        val last =
            numbers.getOrPut(sensor) {
                nt.getDoubleTopic(ROOT + "Field/$sensor")
                    .subscribe(Double.NaN, *fast)
            }
        return last.get().takeUnless { it.isNaN() || !isOnline(sensor) }
    }

    /** The last text a reader read, or null without its device. */
    fun text(sensor: String): String? {
        val last =
            texts.getOrPut(sensor) {
                nt.getStringTopic(ROOT + "Field/$sensor").subscribe("", *fast)
            }
        return last.get().takeIf { isOnline(sensor) }
    }

    /**
     * How often a sensor came on since Galaxia was started. It also counts what
     * passed between two loops of the robot; compare it with an earlier value.
     * Call it once at the start, so that the first value is there in time.
     */
    fun count(sensor: String): Long =
        counts
            .getOrPut(sensor) {
                nt.getIntegerTopic(ROOT + "Count/$sensor").subscribe(0, *fast)
            }
            .get()

    /** Switches a lamp. Somebody allows it on the Programming page first. */
    fun ask(output: String, on: Boolean) = flagOut("Ask/$output").set(on)

    /** Sets a level from 0 to 1, or shows a number. */
    fun ask(output: String, value: Double) =
        numbersOut
            .getOrPut(output) {
                nt.getDoubleTopic(ROOT + "Ask/$output").publish(*fast)
            }
            .set(value)

    /**
     * Lights, a text or a sound: "green", "blink red 200", "progress blue 0.5",
     * "off"; "Hello"; "buzzer". An empty text gives the output back to the
     * field.
     */
    fun ask(output: String, words: String) =
        textsOut
            .getOrPut(output) {
                nt.getStringTopic(ROOT + "Ask/$output").publish(*fast)
            }
            .set(words)

    /**
     * A moment of the program that a stopwatch of the Programming page can go
     * by, such as "shoot".
     */
    fun mark(name: String, on: Boolean) = flagOut("Mark/$name").set(on)

    private fun flag(name: String) =
        switches.getOrPut(name) {
            nt.getBooleanTopic(ROOT + name).subscribe(false, *fast)
        }

    private fun flagOut(name: String) =
        flagsOut.getOrPut(name) {
            nt.getBooleanTopic(ROOT + name).publish(*fast)
        }
}

package frc.robot.lib

import frc.robot.drive
import frc.robot.lib.commands.invoke
import kotlin.math.abs
import kotlin.math.hypot
import org.wpilib.command3.Command
import org.wpilib.command3.Scheduler
import org.wpilib.command3.Trigger
import org.wpilib.driverstation.RobotState
import org.wpilib.math.kinematics.ChassisVelocities
import org.wpilib.networktables.NetworkTableInstance
import org.wpilib.networktables.PubSubOption
import org.wpilib.system.Timer

/**
 * Lets the field cameras' program (galaxia-fms, field-devices/follow) drive the
 * robot, only in teleop and only while a button on the driver's controller is
 * held. Letting go, moving a stick, or a quarter of a second without news from
 * the program stops it.
 *
 * NetworkTables, in m, m/s and rad:
 * - `Follow/robot`, sent: x, y, heading of the odometry, 1 while the program may
 *   drive, a counter.
 * - `Follow/velocity`, received: forward, left, counterclockwise, a counter.
 * - `Follow/elevator`, received: a level's name and a counter.
 */
object CameraDrive {
    private const val MAX_SPEED = 1.0 // [m/s]
    private const val MAX_OMEGA = 1.5 // [rad/s]
    private const val SILENCE = 0.25 // [s]

    private val table = NetworkTableInstance.getDefault().getTable("Follow")
    private val fast =
        arrayOf(PubSubOption.periodic(0.01), PubSubOption.SEND_ALL)
    private val robot = table.getDoubleArrayTopic("robot").publish(*fast)
    private val velocity =
        table
            .getDoubleArrayTopic("velocity")
            .subscribe(doubleArrayOf(), *fast)
    private val elevator =
        table.getStringArrayTopic("elevator").subscribe(arrayOf())

    private var loops = 0.0
    private var lastCount = Double.NaN
    private var lastNews = Double.NEGATIVE_INFINITY
    private var asked = ChassisVelocities()
    private var lastElevator: String? = null
    private var elevatorCommand: Command? = null
    private var mayDrive = false

    /**
     * Call once, from RobotContainer.
     *
     * @param button Held while the cameras' program may drive.
     * @param elevatorLevels What "high", "mid" and "close" do, if anything.
     * @param holdElevator Stops the elevator where it is, for when the button
     *   is let go while it moves.
     */
    fun bind(
        button: Trigger,
        elevatorLevels: Map<String, () -> Command> = emptyMap(),
        holdElevator: (() -> Command)? = null,
    ) {
        Scheduler.getDefault().addPeriodic {
            update(button.asBoolean, elevatorLevels, holdElevator)
        }
        button.whileTrue(
            drive {
                    while (true) {
                        val driver = DriverInput.fieldVelocities()
                        drive.runVelocity(
                            if (driver.isMoving())
                                driver.toRobotRelative(drive.rotation)
                            else if (mayDrive && isFresh()) asked
                            else ChassisVelocities()
                        )
                        yield()
                    }
                }
                .named("CameraDrive")
        )
    }

    private fun isFresh() = Timer.getMonotonicTimestamp() - lastNews < SILENCE

    private fun ChassisVelocities.isMoving() =
        hypot(vx, vy) > 1e-3 || abs(omega) > 1e-3

    private fun update(
        held: Boolean,
        elevatorLevels: Map<String, () -> Command>,
        holdElevator: (() -> Command)?,
    ) {
        mayDrive =
            held &&
                RobotState.isTeleopEnabled() &&
                !DriverInput.fieldVelocities().isMoving()

        val news = velocity.get()
        if (news.size == 4 && news[3] != lastCount) {
            // What was there before this program began is not news.
            if (!lastCount.isNaN()) lastNews = Timer.getMonotonicTimestamp()
            lastCount = news[3]
            asked = limited(news[0], news[1], news[2])
        }

        updateElevator(elevatorLevels, holdElevator)

        val pose = drive.odometryPose
        robot.set(
            doubleArrayOf(
                pose.x,
                pose.y,
                pose.rotation.radians,
                if (mayDrive) 1.0 else 0.0,
                loops++,
            )
        )
    }

    private fun updateElevator(
        levels: Map<String, () -> Command>,
        hold: (() -> Command)?,
    ) {
        val scheduler = Scheduler.getDefault()
        val order = elevator.get().joinToString(" ")
        if (order != (lastElevator ?: order) && mayDrive) {
            levels[order.substringBefore(" ")]?.invoke()?.let {
                elevatorCommand = it
                scheduler.schedule(it)
            }
        }
        lastElevator = order
        val moving = elevatorCommand ?: return
        if (!scheduler.isScheduledOrRunning(moving)) {
            elevatorCommand = null
        } else if (!mayDrive) {
            elevatorCommand = null
            scheduler.cancel(moving)
            hold?.let { scheduler.schedule(it()) }
        }
    }

    private fun limited(
        vx: Double,
        vy: Double,
        omega: Double,
    ): ChassisVelocities {
        if (!vx.isFinite() || !vy.isFinite() || !omega.isFinite()) {
            return ChassisVelocities()
        }
        val scale = MAX_SPEED / hypot(vx, vy).coerceAtLeast(MAX_SPEED)
        return ChassisVelocities(
            vx * scale,
            vy * scale,
            omega.coerceIn(-MAX_OMEGA, MAX_OMEGA),
        )
    }
}

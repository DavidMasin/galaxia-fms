// SPDX-License-Identifier: MIT

package frc.robot;

import dev.doglog.DogLog;
import dev.doglog.DogLogOptions;
import galaxia.Field;
import org.wpilib.driverstation.DriverStation;
import org.wpilib.driverstation.Gamepad;
import org.wpilib.framework.TimedRobot;
import org.wpilib.system.RobotController;

/** A robot that only logs, the way Galaxia's recordings and DogLog Studio get the most out of it. It moves nothing. */
public class Robot extends TimedRobot {
  private static final int LIGHT_PORT = 0; // The SmartIO port of the light strip,
  private static final int LIGHTS = 30; //    and how many lights it has.

  private final Gamepad driver = DriverStation.getGamepad(0);
  private final Moment moment = new Moment(LIGHT_PORT, LIGHTS);
  private boolean wasEnabled;

  public Robot() {
    // The joysticks go into the robot's own file too. Everything else that is worth having is on by itself.
    DogLog.setOptions(new DogLogOptions().withCaptureDs(true));
    // Which code this is, for the Robot page and for the file.
    Field.start();
  }

  @Override
  public void robotPeriodic() {
    long began = System.nanoTime();

    // CommandScheduler.getInstance().run() stands here in a program with commands.

    boolean enabled = isEnabled();
    if (enabled && !wasEnabled || driver.getStartButtonPressed()) {
      moment.flash();
    }
    wasEnabled = enabled;
    moment.periodic();

    DogLog.log("SystemStats/BatteryVoltage", RobotController.getBatteryVoltage(), "volts");
    DogLog.log("SystemStats/BrownedOut", RobotController.isBrownedOut());
    DogLog.log("LoopMs", (System.nanoTime() - began) / 1e6, "ms"); // The last line of robotPeriodic.
  }

  // WPILib prints a reminder for each of these that is missing.
  @Override
  public void disabledPeriodic() {}

  @Override
  public void autonomousPeriodic() {}

  @Override
  public void teleopPeriodic() {}

  @Override
  public void utilityPeriodic() {}

  @Override
  public void simulationPeriodic() {}
}

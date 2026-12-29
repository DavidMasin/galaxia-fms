// SPDX-License-Identifier: MIT

package frc.robot;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertNotEquals;
import static org.junit.jupiter.api.Assertions.assertNotNull;
import static org.junit.jupiter.api.Assertions.assertTrue;

import java.io.File;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.function.BooleanSupplier;
import org.junit.jupiter.api.Test;
import org.wpilib.datalog.DataLogReader;
import org.wpilib.hardware.hal.HAL;
import org.wpilib.hardware.hal.RobotMode;
import org.wpilib.networktables.NetworkTableInstance;
import org.wpilib.simulation.AddressableLEDSim;
import org.wpilib.simulation.DriverStationSim;
import org.wpilib.system.DataLogManager;

/**
 * Runs the whole program in WPILib's simulation, with a field attached, and looks at both ways its values leave it: over the
 * network, as Galaxia's Robot page reads them, and in the file that it writes on the robot. What docs/programming.md says of
 * DogLog stands on this, so when it fails after an update of DogLog or WPILib, that page needs a look.
 */
class RobotTest {
  private static final String LIGHT = "/Telemetry/Moment/Light";

  /** A Driver Station speaks fifty times a second. The program and its file go by that. */
  private static void drive(double seconds, BooleanSupplier until) throws InterruptedException {
    long end = System.nanoTime() + (long) (seconds * 1e9);
    while (System.nanoTime() < end && !until.getAsBoolean()) {
      DriverStationSim.notifyNewData();
      Thread.sleep(20);
    }
  }

  @Test
  void valuesLeaveTheRobotBothWaysWithAFieldAttached() throws Exception {
    assertTrue(HAL.initialize());
    var robot = new Robot();
    var program = new Thread(robot::startCompetition);
    program.start();
    var laptop = NetworkTableInstance.create();
    var light = laptop.getBooleanTopic(LIGHT).subscribe(false);
    var volts = laptop.getDoubleTopic("/Telemetry/SystemStats/BatteryVoltage").subscribe(-1);
    var code = laptop.getStringTopic("/Galaxia/Code/ProjectName").subscribe("");
    laptop.startClient("laptop");
    laptop.setServer("127.0.0.1");

    DriverStationSim.setDsAttached(true);
    DriverStationSim.setFmsAttached(true);
    drive(20, () -> volts.get() > 0 && !code.get().isEmpty());
    assertTrue(volts.get() > 0, "no value came over the network with a field attached");
    assertEquals("robot-doglog", code.get());
    assertFalse(light.get());
    // The file has its lasting name a second after the Driver Station came.
    var files = new File(DataLogManager.getLogDir());
    drive(20, () -> named(files) != null);
    assertNotNull(named(files), "the file kept its name for the time without a Driver Station");

    DriverStationSim.setRobotMode(RobotMode.TELEOPERATED);
    DriverStationSim.setEnabled(true);
    drive(5, light::get);
    assertTrue(light.get(), "the light did not flash when the robot was enabled");
    assertNotEquals(0, new AddressableLEDSim(0).getData()[0], "the log says light, and the strip is dark");
    drive(5, () -> !light.get());
    assertFalse(light.get());
    DriverStationSim.setEnabled(false);
    drive(0.5, () -> false);

    DataLogManager.getLog().flush();
    Thread.sleep(500);
    robot.endCompetition();
    program.join();
    laptop.close();
    readFile(named(files));
  }

  private static File named(File folder) {
    var files = folder.listFiles((dir, name) -> name.matches("WPILIB_\\d{8}_\\d{6}\\.wpilog"));
    return files == null || files.length == 0 ? null : files[files.length - 1];
  }

  private static void readFile(File file) throws Exception {
    Map<Integer, String> names = new HashMap<>();
    Map<String, String> kinds = new HashMap<>();
    List<Long> lit = new ArrayList<>();
    List<Long> dark = new ArrayList<>();
    List<Long> controls = new ArrayList<>();
    for (var record : new DataLogReader(file.getPath())) {
      if (record.isStart()) {
        var start = record.getStartData();
        names.put(start.entry, start.name);
        kinds.put(start.name, start.type);
      } else if (!record.isControl()) {
        switch (names.getOrDefault(record.getEntry(), "")) {
          case "NT:" + LIGHT -> (record.getBoolean() ? lit : dark).add(record.getTimestamp());
          case "NT:/DriverStation/ControlWord" -> controls.add(record.getTimestamp());
          default -> {}
        }
      }
    }
    // A value is written when it changes, and not in every loop.
    assertEquals(1, lit.size());
    assertEquals(2, dark.size());
    assertEquals(Moment.SECONDS, (dark.get(1) - lit.get(0)) / 1e9, 0.1);
    assertTrue(controls.stream().anyMatch(at -> Math.abs(lit.get(0) - at) < 100_000_000),
        "the light did not come on where the file says that the robot was enabled");
    assertEquals("double", kinds.get("NT:/Telemetry/SystemStats/BatteryVoltage"));
    assertEquals("int64", kinds.get("systemTime"));
    assertTrue(kinds.containsKey("NT:/Galaxia/Code/ProjectName"));
    assertTrue(kinds.containsKey("DS:joystick0/axes"), "withCaptureDs(true) did not bring the joysticks");
    assertFalse(kinds.containsKey("Moment/Light"));
  }
}

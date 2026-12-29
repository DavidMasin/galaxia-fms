# Cycle timer

Robot code that prints how long each cycle took, as the field measured it, and shows it on a display of the field.

1. On Run → Programming add a stopwatch, such as "Intake to goal", from a sensor at the intake to the beam in the goal. Its id
   is `intake-to-goal`.
2. Put [Field.java](../../sdk/robot/java/galaxia/Field.java) and [CycleTimer.java](CycleTimer.java) into the robot project, both
   in `src/main/java/galaxia/`.
3. Make one and call it in every loop:

   ```java
   private final CycleTimer cycles = new CycleTimer("intake-to-goal", "goal/screen");

   @Override
   public void robotPeriodic() {
     cycles.periodic();
   }
   ```

No sensor at the intake? `Field.mark("intake")` in the code, when the game piece is in, starts a stopwatch as well.

At home, `tools/pretend-field` has stopwatches too.

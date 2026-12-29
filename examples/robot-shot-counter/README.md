# Shot counter

Robot code that counts how many of its shots go in, by a beam break in the goal ([beam-break-counter](../beam-break-counter/)
or a ready-made sensor), and shows green or red on the goal's light strip.

1. Put [Field.java](../../sdk/robot/java/galaxia/Field.java) and [ShotTest.java](ShotTest.java) into the robot project, both
   in `src/main/java/galaxia/`. Change `goal/beam` and `goal/strip` to the names on Run → Programming.
2. Use it in a test routine:

   ```java
   private final ShotTest test = new ShotTest();

   @Override
   public void testPeriodic() {
     test.periodic();
     if (shooter.isReady() && !test.isWaiting()) {
       shooter.feedOne();
       test.fired();
     }
   }
   ```

3. Try it at home: start `tools/pretend-field` and the simulator. On the page, under **Change** of `goal/beam`, let it come on
   by itself 0.8 seconds after the mark `shot`, 70 percent of the times. The test then runs by itself.

A stopwatch from the mark `shot` to the beam shows how long the ball flies.

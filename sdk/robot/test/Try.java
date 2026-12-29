// A robot program for robot_test.go: it uses the library on WPILib's own NetworkTables server. Each line on its input is
// something the code does, and it prints what it sees whenever that changes.

import galaxia.Field;
import java.io.BufferedReader;
import java.io.InputStreamReader;
import org.wpilib.networktables.NetworkTableInstance;

public class Try {
  public static void main(String[] arguments) throws Exception {
    var beam = Field.sensor("goal/beam");
    var distance = Field.sensor("goal/dist");
    var tag = Field.sensor("goal/tag");
    var watch = Field.stopwatch("shot-to-goal");
    Field.Counter shots = beam.counter();
    Field.Counter balls = Field.sensor("goal/balls").counter();
    if (arguments.length > 0) {
      NetworkTableInstance.getDefault().startServer("", "127.0.0.1", "", Integer.parseInt(arguments[0]));
    }
    var input = new BufferedReader(new InputStreamReader(System.in));
    int runs = 0;
    String said = "";
    while (true) {
      while (input.ready()) {
        String[] words = input.readLine().split(" ", 3);
        switch (words[0]) {
          case "switch" -> Field.lamp(words[1]).set(Boolean.parseBoolean(words[2]));
          case "level" -> Field.lamp(words[1]).set(Double.parseDouble(words[2]));
          case "show" -> Field.lamp(words[1]).show(words[2]);
          case "back" -> Field.lamp(words[1]).giveBack();
          case "play" -> Field.play(words[1], words[2]);
          case "mark" -> Field.mark(words[1]);
          case "reset" -> shots.reset();
          case "odd" -> {
            Field.sensor(null).isOn();
            Field.sensor("").counter().get();
            Field.lamp(null).show(null);
            Field.lamp("a/b/c").set(Double.NaN);
            Field.lamp("never/used").giveBack();
            Field.play(null, null);
            Field.mark("a b/ü");
            Field.mark(null);
            Field.code(null, null);
            Field.stopwatch(null).last(0);
          }
          default -> System.exit(0);
        }
      }
      runs += watch.isNew() ? 1 : 0;
      String now = String.format(java.util.Locale.ROOT,
          "field=%b on=%b shots=%d balls=%d dist=%.1f tag=%s stop=%b run=%b runs=%d problem=%s", Field.isConnected(),
          beam.isOn(), shots.get(), balls.get(), distance.value(-1), tag.text(), Field.isStopPressed(),
          watch.last(-1) > 0, runs, Field.problem());
      if (!now.equals(said)) {
        System.out.println(now);
        said = now;
      }
      Thread.sleep(20);
    }
  }
}

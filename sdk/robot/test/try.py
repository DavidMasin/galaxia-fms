# The same robot program as Try.java, with the Python library.
import pathlib
import queue
import sys
import threading
import time

sys.path.insert(0, str(pathlib.Path(__file__).parent.parent / "python"))
import galaxia_field as field

beam, distance, tag = field.sensor("goal/beam"), field.sensor("goal/dist"), field.sensor("goal/tag")
watch, shots, balls = field.stopwatch("shot-to-goal"), beam.counter(), field.sensor("goal/balls").counter()
field.start()
if len(sys.argv) > 1:
    import ntcore

    ntcore.NetworkTableInstance.get_default().start_server("", "127.0.0.1", "", int(sys.argv[1]))
lines = queue.Queue()
threading.Thread(target=lambda: [lines.put(line) for line in sys.stdin], daemon=True).start()
runs, said = 0, ""
while True:
    while not lines.empty():
        words = lines.get().rstrip("\n").split(" ", 2)
        match words[0]:
            case "switch":
                field.lamp(words[1]).set(words[2] == "true")
            case "level":
                field.lamp(words[1]).set(float(words[2]))
            case "show":
                field.lamp(words[1]).show(words[2])
            case "back":
                field.lamp(words[1]).give_back()
            case "play":
                field.play(words[1], words[2])
            case "mark":
                field.mark(words[1])
            case "reset":
                shots.reset()
            case "odd":
                field.sensor(None).is_on()
                field.sensor("").counter().get()
                field.lamp(None).show(None)
                field.lamp("a/b/c").set(float("nan"))
                field.lamp("a/b/c").set(None)
                field.lamp("never/used").give_back()
                field.play(None, None)
                field.mark("a b/ü")
                field.mark(None)
                field.code(None, None)
                field.stopwatch(None).last()
            case _:
                sys.exit(0)
    runs += watch.is_new()
    now = (
        f"field={field.is_connected()} on={beam.is_on()} shots={shots.get()} balls={balls.get()} "
        f"dist={distance.value(-1):.1f} tag={tag.text()} stop={field.is_stop_pressed()} run={watch.last(-1) > 0} "
        f"runs={runs} problem={field.problem()}"
    ).replace("True", "true").replace("False", "false")
    if now != said:
        print(now, flush=True)
        said = now
    time.sleep(0.02)

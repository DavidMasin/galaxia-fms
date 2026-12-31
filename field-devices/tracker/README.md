# The field in 3D

Shows where the robot and the balls are on the field, live or in a recording, worked out from the [field cameras](../camera/).
Open it with **3D field** on the cameras page, or at `http://localhost:8791/field3d`, on the driver station PC.

It only looks. It reads the camera program on the same computer, writes the path of each run into a file, and sends nothing to
the robot, the FMS or the internet. The [follow program](../follow/), which can drive the robot, is something else: this
uses two of its files that find things in pictures, and does not start it.

**Tried only with pretend pictures.** Never with real cameras, a real robot or on the driver station PC.

## Set up

1. The cameras' places are measured, and the page has them: on the cameras page, **Aim the cameras**, **Measured places**,
   `positions.json` and `field-map.json`. *Measure places* gives the first by itself. Whenever a camera moves, measure again.
   Without `field-map.json` the page shows the floor that the cameras see in place of the field.
2. Press **Set it up and turn it on**. That needs Python 3.12 or newer and downloads about 100 MB, once.
3. Try a recording first, with the list at the bottom, and compare it with the film.
4. Then the live cameras, while somebody watches the Task Manager. **Turn off** ends it.

Once turned on, it starts with the camera program. It runs at a lower priority than everything else.

With two or more robots the page asks which is which: press **Name 1234**, then click that robot. When two robots touched, their
names get a question mark, as they may have changed places.

## What it can do, measured on pretend pictures

`python test_tracker.py`, two cameras, pictures 0.12 to 0.3 s late:

| Case | Robot found | Middle error | Worst tenth over |
|------|-------------|--------------|------------------|
| 1 robot, 1.5 m/s | 100% | 10 cm | 18 cm |
| 1 robot, 3 m/s | 100% | 23 cm | 37 cm |
| 2 or 3 robots, 2 m/s, passing at 2 m | 100% | 13 cm | 25 cm |
| 1 robot, 150 balls | 100% | 14 cm | 26 cm |

Balls in clear view were all found, 2 cm off. Real pictures are not as clean, and the cameras' places are known to about 35 cm, so
expect worse. It takes about half of one processor core for two cameras.

## What it cannot do

- **Which way the robot looks.** It is drawn round for that reason.
- **People.** Somebody who walks on the field can show up as a second robot.
- **Balls in the air** are drawn at a wrong place on the floor, and balls in or beside the robot are often not seen.
- **Count points.**

## A new game

A game is a file, and choosing it on the page is enough: put `2027.json` into the folder `tracker\games` in the camera
program's folder of pictures (`Documents\field-cameras`), and choose it under **Game**. Start from [games/2026.json](games/2026.json):

- `piece`: `diameter` in metres, `colour` for the page, `hsv_low` and `hsv_high` for finding it, in OpenCV's scale (hue 0 to 179). Red
  goes round the end: the low hue is the larger one then. Read them from a real picture of the field. Leave `piece` out for a game
  without balls.
- `field`, `elements`: boxes `{x, y, z, w, d, h, turn, colour, clear}`, or ramps with `"ramp": true`. Metres, from the corner of the drawing.
- `robot`: `radius` and `height`. With `mesh`, a name, the page draws your own robot from `tracker\robots\<name>.json` and `.bin`.

A game piece that is no ball, or has no colour of its own, needs a trained finder, which is not here.

## Files

| File | What |
|------|------|
| `field_tracker.py` | The program. `--help` shows how to run it by itself |
| `web/` | The page. The camera program serves it (`camera/tracker.go`) |
| `test_tracker.py` | The bar for changes, with pytest, and the numbers above |
| `make_films.py`, `try.py` | Films of a pretend field, and a try of everything from the first press to the end. `tracker.yml` runs it on Windows and Linux |

To see it without any camera, with `av`, `numpy` and `opencv-contrib-python-headless` installed:

```
python field-devices/tracker/make_films.py films
galaxia-camera demo -videos films/demo-1.mp4,films/demo-2.mp4
```

Then give the page `films/positions.json` and `films/field-map.json` as in *Set up*. **Show an example** on the page needs nothing at all.

What each run leaves is in `tracker\runs\<time>.json`: each robot's path, metres, speed, and the phases of the match.

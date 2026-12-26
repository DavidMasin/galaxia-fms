# Where the cameras are

Works out where the field cameras are relative to each other, which way each looks and how high it hangs. The cameras must
not move afterwards; when one does, do it again. The cameras page tells when one has moved.

## The easy way

Run `measure.bat` on the driver station PC. Its page, <http://localhost:8795>, says all the time what to
do next: one person walks and stands still in a few places, and the same points of the floor are clicked in the pictures.
It says out loud when a place is noted, shows how sure each camera's place is, and saves `person\positions.json`, which the
follow program reads. What is collected is kept, so it can be closed and gone on with. Measure the cameras' heights and
the distances between the lenses with a tape first; they make the result much better.

With these places the cameras page also says which way to tilt each camera to see more of the field (*Aim the cameras*, in
[the guide](../../../docs/cameras.md#tilt-the-cameras-to-see-the-most-of-the-field)). It gets them when they are saved.

The map on the internet gets new positions from Claude: say that they are there.

## With tags

More exact, from boards with an AprilTag on each side.

1. **Tags.** FRC field tags (36h11, black square 165.1 mm) work up to about 7 m from the cameras. For further away, print
   [tags.pdf](tags.pdf) at 100 % (8 sheets of A4: cut along the dashed lines, 4 sheets make a side), 360 mm.
2. **Boards.** Fix two tags back to back on something stiff and flat, one right behind the other and both upright, each
   with a white edge around the black. Different numbers on every tag. Two to four boards make the work shorter.
3. **Collect.** With the cameras running, on the PC that receives the pictures:
   `python positions.py collect --pair 1,2 --pair 3,4`, with the tags of each board. Stand the boards on the floor where
   at least two cameras see each, about upright, with a side towards the cameras, and leave them still for about 8
   seconds, until the program names the spots and the cameras that saw them. Then move them. Do 8 to 12 spots in all,
   spread over the floor and not on one line, turned a little differently each time. Ctrl+C ends it.
4. **Solve.** Measure the thickness from tag to tag, and from the black square down to the floor, and run
   `python positions.py solve --thickness 5 --below 51` (and `--size 360` for tags.pdf). It prints the positions and draws `positions.png`.

Every camera needs a few spots that it shares with another one. A tag under about 20 pixels wide is hard to read: bring
the board nearer to the cameras. A lens whose view across is known, such as `--fov pi=60`, makes the result better.

`python test_positions.py` tests it on a pretend field. It needs `pip install opencv-contrib-python-headless numpy scipy`.

## The easy way without its page

`person.py` does what the page does. One person is less exact than tags, but is seen from much further away. Measure the
distances from lens to lens and each camera's height first; they make it much better.

1. `python person.py watch`, with nobody in view for 10 seconds.
2. One person alone stands upright and still for about 6 seconds in 10 to 12 places that two or more cameras see, spread
   over the floor. Each place's picture, with the feet and the head marked, goes to the folder `person`; look them over.
3. `python person.py solve --height 1.80 --up pi=2.10 --apart field-pc,pi=6.40`, with the height with shoes in metres,
   and `--up` and `--apart` for every camera and pair that was measured. `--without 7` leaves out a bad place.

Few places are enough when the floor has clear points, such as crosses of tape, that several cameras see. Add them to
`person/person.json` by hand: `{"camera": "pi", "spot": 100, "mark": true, "foot": [564.3, 552.8], "head": null}`, with
the same spot number in every camera, the pixel counted from the top left. `--between 99,100=1.195` gives a measured
distance between two of them. On David's field, 7 places alone left more than 1 m of doubt; 19 crosses made it 35 cm.

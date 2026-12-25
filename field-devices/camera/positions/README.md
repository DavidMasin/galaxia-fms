# Where the cameras are

Works out where the field cameras are relative to each other, which way each looks and how high it hangs, from boards
with an AprilTag on each side. The cameras must not move afterwards; when one does, do it again.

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

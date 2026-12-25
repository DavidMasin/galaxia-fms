# Where the cameras are

Works out where the field cameras are relative to each other, which way each looks and how high it hangs, from a board
with an AprilTag on each side. The cameras must not move afterwards; when one does, do it again.

1. **Print [tags.pdf](tags.pdf)** at 100 % (actual size), 8 sheets of A4. The line on each sheet has to measure 100 mm.
2. **Make the board.** Cut the four FRONT sheets along the dashed lines and join them into one black square of 36 cm on
   a stiff, flat, white board of at least 42 x 48 cm, with the sheets' lower edge on the board's lower edge. Do the same
   with BACK on the other side, right behind it, also upright.
3. **Collect.** With the cameras running, on the PC that receives the pictures:
   `python positions.py collect`. Stand the board on the floor where at least two cameras see it, about upright, with a
   side towards each of them, and leave it still for about 8 seconds, until the program names the spot and the cameras
   that saw it. Hold it only by its edges, or lean it on something. Do 8 to 12 spots spread over the floor, not on one
   line, and turn it a little differently each time. Ctrl+C ends it.
4. **Solve.** Measure the black square (360 mm) and the thickness from paper to paper, and run
   `python positions.py solve --size 360 --thickness 5`. It prints the positions and draws `positions.png`.

Every camera needs a few spots that it shares with another one. A tag under about 25 pixels wide is hard to read: bring
the board nearer to the cameras. A lens whose view across is known, such as `--fov pi=60`, makes the result better.

`python test_positions.py` tests it on a pretend field. It needs `pip install opencv-contrib-python-headless numpy scipy`.

"""Printable cases for the field device kits. Parametric; all sizes in mm. Nothing here has been printed yet.

    pip install cadquery trimesh
    python cases.py OUTPUT_FOLDER      writes one STL per part, already lying the way it prints, and cases.step

Every part is built in its working position, checked (one valid closed solid, fits the printer, clears the
parts it holds), and only then turned onto the bed.
"""

import sys
from pathlib import Path

import cadquery as cq

BED = 256.0

# Fits and hardware
GAP = 0.3                 # per side, between two printed parts that slide together
WALL = 3.0
FLOOR = 3.0
LID = 4.0                 # 22 mm controls clamp on 1-6 mm
M3 = 3.4                  # hole that an M3 screw passes through
M3_HEAD = 6.4             # button head
M3_INSERT = 4.0           # hole for an M3 heat-set insert, 4.6 outside; for self-tapping screws use 2.7
INSERT_DEPTH = 7.0
M5, M5_NUT, M5_NUT_HIGH = 5.4, 8.3, 4.6
GLAND = 12.8              # PG7 cable gland

# Controls in the lid
HOLE_22 = 22.5            # Schneider recommends 22.5 (22.3 +0.4)
NOTCH_TOP = 24.3          # from the bottom of the hole to the top of the notch (24.1 +0.4)
NOTCH_WIDE = 3.4          # 3.2 +0.2
HOLE_12 = 12.3
CONTROL_DEEP = 43.0       # from the panel's front to the end of one layer of contact blocks
CONTROL_BODY = (30.0, 44.0)
HEAD = 40.0

# Boards. They are held by their two short ends, because the pin headers fill the long edges.
BOARD_LONG = (50.0, 61.0)  # what the sliding clamp reaches
BOARD_WIDE = 29.2         # the widest board (28.2 to 28.5) and some air
BOARD_THICK = 2.1         # the groove, for a 1.6 board
BOARD_HIGH = 24.0         # room for the pins and the jumper wire connectors below the board
GRIP = 1.6                # how far the groove reaches over the board's end
INSERT_AT = BOARD_LONG[1] + 8.5
USB = (13.0, 9.0)         # the plug's plastic body has to go in
RJ45 = (18.0, 17.0)       # the socket is about 16 x 13.5

# Inside sizes of the two boxes: a small one for sensors and lights, a deep one for panel controls
NODE = (95.0, 58.0, 43.0)
PANEL = (130.0, 96.0, 83.0)

# Beam sensor (Adafruit 2167 / 2168: 20 x 10 x 8)
SENSOR = (20.6, 10.6, 8.4)
JAW_GAP = 22.0            # the clamp takes edges up to about 18
TUBE_GAP = 30.0           # and the field clamp a 1 inch (25.4) tube

# 32x8 matrix (FC-16 with four blocks: 128 x 32-33 x 15)
MATRIX = (129.0, 33.6, 15.0)
MATRIX_VIEW = (128.0, 32.0)

# Big digit: WS2812B strip, 60 LEDs per metre, 10 wide
LEDS = 3
PITCH = 1000 / 60
CELL = 12.4               # inside width of a segment
CELL_LONG = LEDS * PITCH + 2
RIB = 2.0
NODE_STEP = CELL_LONG + CELL + 2 * RIB   # between the corners of the 8
DIGIT = (100.0, 170.0, 20.0)
COLON_WIDE = 40.0


def box(x0, x1, y0, y1, z0, z1):
    return cq.Workplane("XY").box(x1 - x0, y1 - y0, z1 - z0, centered=False).translate((x0, y0, z0))


def rod(x, y, z0, z1, d):
    return cq.Workplane("XY").circle(d / 2).extrude(z1 - z0).translate((x, y, z0))


def rod_x(x0, x1, y, z, d):
    return cq.Workplane("YZ").circle(d / 2).extrude(x1 - x0).translate((x0, y, z))


def slot(x0, x1, y, z0, z1, wide):
    """A slot whose round ends are centred on x0 and x1."""
    return rod(x0, y, z0, z1, wide).union(rod(x1, y, z0, z1, wide)).union(box(x0, x1, y - wide / 2, y + wide / 2, z0, z1))


def corners(size):
    long, wide, _ = size
    return [(x, y) for x in (4.5, long - 4.5) for y in (-wide / 2 + 4.5, wide / 2 - 4.5)]


# ---- boxes -------------------------------------------------------------------------------------------

def base(size, network):
    """x = 0 is the inside of the wall with the USB or network opening; z = 0 is the inside of the floor."""
    long, wide, high = size
    out = box(-WALL, long + WALL, -wide / 2 - WALL, wide / 2 + WALL, -FLOOR, high)
    out = out.edges("|Z").fillet(5).faces("<Z").chamfer(0.6)
    out = out.cut(box(0, long, -wide / 2, wide / 2, 0, high).edges("|Z").fillet(2))
    for x, y in corners(size):
        out = out.union(box(max(x - 5, -1), min(x + 5, long + 1), max(y - 5, -wide / 2 - 1), min(y + 5, wide / 2 + 1), -1, high))
    for x, y in corners(size):
        out = out.cut(rod(x, y, high - INSERT_DEPTH, high, M3_INSERT))

    # The board's front end: a ledge below it, a lip above it and a cheek beside it, at both corners.
    half = BOARD_WIDE / 2
    top = BOARD_HIGH + BOARD_THICK
    for side in (-1, 1):
        def corner(x1, inner, outer, z0, z1):
            a, b = sorted((side * inner, side * outer))
            return box(-1, x1, a, b, z0, z1)
        out = out.union(corner(6, half, half + 2.4, -1, top + 2.5))
        out = out.union(corner(GRIP, half - 5, half + 1, -1, BOARD_HIGH))
        out = out.union(corner(1.2, half - 5, half + 1, top, top + 2.5))

    face = BOARD_HIGH + 1.6
    if network:
        out = out.cut(box(-WALL - 1, 0, -RJ45[0] / 2, RJ45[0] / 2, face - 2, face - 2 + RJ45[1]))
    else:
        middle = face + 1.6
        out = out.cut(box(-WALL - 1, 0, -USB[0] / 2, USB[0] / 2, middle - USB[1] / 2, middle + USB[1] / 2)
                      .edges("|X").fillet(2))

    # The clamp for the board's other end is screwed onto this.
    out = out.union(box(INSERT_AT - 6, INSERT_AT + 6, -half, half, -1, 4))
    for y in (-9, 9):
        out = out.cut(rod(INSERT_AT, y, -1.5, 4, M3_INSERT))

    # Cables: glands in the back wall, and beside each a bridge for a cable tie when there is no gland.
    glands = [0] if wide < 80 else [-28, 0, 28]
    for y in glands:
        out = out.cut(rod_x(long - 1, long + WALL + 1, y, 20, GLAND))
    for y in (-15, 15):
        out = out.union(box(long - 9, long - 1.5, y - 3, y + 3, -1, 6))
        out = out.cut(box(long - 7.8, long - 2.8, y - 4, y + 4, 1, 3.6))

    # Two holes in the floor, for the field clamp or for wood screws.
    for y in (-15, 15):
        out = out.cut(rod(35, y, -FLOOR - 1, 1, M3))
    return out


def board_clamp(end=BOARD_LONG[0]):
    """Holds the board's far end, wherever it is: loosen, push against the board, tighten."""
    half = BOARD_WIDE / 2
    top = BOARD_HIGH + BOARD_THICK
    foot = INSERT_AT - BOARD_LONG[0] + 5
    out = box(0, foot, -half, half, 4, 7).union(box(0, 4, -half, half, 4, top + 2.5))
    rib = cq.Workplane("XZ").polyline([(3, 6), (foot, 6), (foot, 7), (3, BOARD_HIGH)]).close().extrude(2.5, both=True)
    out = out.union(rib)
    for side in (-1, 1):
        a, b = sorted((side * (half - 6), side * half))
        # The ledge grows out of the post at 45 degrees, so that it prints without support.
        ledge = (cq.Workplane("XZ").polyline([(1, BOARD_HIGH), (-GRIP, BOARD_HIGH), (-GRIP, BOARD_HIGH - 1), (1, BOARD_HIGH - 3.6)])
                 .close().extrude(-(b - a)).translate((0, a, 0)))
        a, b = sorted((side * (half - 3.8), side * half))
        out = out.union(ledge).union(box(-GRIP, 1, a, b, top, top + 2.5))
        out = out.cut(slot(INSERT_AT - BOARD_LONG[1], INSERT_AT - BOARD_LONG[0], side * 9, 3, 8, M3))
    return out.translate((end, 0, 0))


def lid(size, holes=(), diameter=0.0):
    long, wide, high = size
    out = box(-WALL, long + WALL, -wide / 2 - WALL, wide / 2 + WALL, high, high + LID)
    out = out.edges("|Z").fillet(5).faces(">Z").chamfer(0.6)
    # Four strips that go inside the walls, between the corner posts.
    deep = high - 2.5
    for side in (-1, 1):
        y0, y1 = sorted((side * (wide / 2 - GAP), side * (wide / 2 - GAP - 2)))
        out = out.union(box(11, long - 11, y0, y1, deep, high + 1))
    for x0 in (GAP, long - GAP - 2):
        out = out.union(box(x0, x0 + 2, -wide / 2 + 11, wide / 2 - 11, deep, high + 1))
    for x, y in corners(size):
        out = out.cut(rod(x, y, high - 1, high + LID + 1, M3)).cut(rod(x, y, high + LID - 2, high + LID + 1, M3_HEAD))
    for x, y in holes:
        out = out.cut(rod(long / 2 + x, y, high - 1, high + LID + 1, diameter))
        if diameter == HOLE_22:
            out = out.cut(box(long / 2 + x - NOTCH_WIDE / 2, long / 2 + x + NOTCH_WIDE / 2,
                              y, y - HOLE_22 / 2 + NOTCH_TOP, high - 1, high + LID + 1))
    return out


ONE = [(0, 0)]
TWO = [(-31, 0), (31, 0)]
FOUR = [(-25, 23.5), (25, 23.5), (-25, -23.5), (25, -23.5)]


def gland_plug():
    """Closes a gland hole that is not used. Three thin ribs do the holding."""
    out = rod(0, 0, 0, 2, 17).faces("<Z").chamfer(0.5).union(rod(0, 0, 1, 7, GLAND - 0.8))
    for angle in (0, 120, 240):
        out = out.union(box(GLAND / 2 - 1.5, GLAND / 2 + 0.1, -0.6, 0.6, 1, 6).rotate((0, 0, 0), (0, 0, 1), angle))
    return out


# ---- on the field ------------------------------------------------------------------------------------

def jaw(gap, back, wide):
    """A C clamp that opens towards -x, with an M5 screw from below. y is the direction it is printed in."""
    arm, thick = 28.0, 9.0
    out = box(-arm, back, 0, wide, -thick, gap + thick).edges("|Y").chamfer(1.5)
    out = out.cut(box(-arm - 1, 0, -1, wide + 1, 0, gap))
    out = out.cut(rod(-arm / 2, wide / 2, -thick - 1, 1, M5))
    nut = cq.Workplane("XY").polygon(6, M5_NUT / 0.866).extrude(M5_NUT_HIGH + 1).translate((-arm / 2, wide / 2, -M5_NUT_HIGH))
    out = out.cut(nut)
    # Or screwed on instead: two holes in the upper jaw.
    for y in (8, wide - 8):
        out = out.cut(rod(-arm / 2, y, gap - 1, gap + thick + 1, 4.4))
    return out


def beam_holder():
    long, wide, deep = SENSOR
    back, tall = deep + 5, 38.0
    out = jaw(JAW_GAP, back, tall)
    y0, z0 = (tall - long) / 2, (JAW_GAP - wide) / 2
    out = out.cut(box(back - deep, back + 1, y0, y0 + long, z0, z0 + wide))
    out = out.cut(box(back - deep, back + 1, -1, y0 + 1, JAW_GAP / 2 - 2.5, JAW_GAP / 2 + 2.5))     # the cable
    for y, z in BEAM_SCREWS:
        out = out.cut(rod_x(back - INSERT_DEPTH, back + 1, y, z, M3_INSERT))
    return out


BEAM_SCREWS = [(11, -3.5), (27, JAW_GAP + 3.5)]


def beam_cover():
    """Keeps the sensor in its pocket and leaves the LED free, whichever end it is at."""
    back, tall = SENSOR[2] + 5, 38.0
    out = box(back, back + 2.4, 1, tall - 1, -7, JAW_GAP + 7).edges("|X").fillet(3)
    middle = JAW_GAP / 2
    out = out.cut(box(back - 1, back + 4, tall / 2 - 8.6, tall / 2 + 8.6, middle - 3.6, middle + 3.6).edges("|X").fillet(3.5))
    for y, z in BEAM_SCREWS:
        out = out.cut(rod_x(back - 1, back + 4, y, z, M3))
    return out


def field_clamp():
    """Carries a box on a 1 inch tube or on an edge; the box is screwed on through its floor."""
    back, tall = 10.0, 42.0
    out = jaw(TUBE_GAP, back, tall)
    for y in (tall / 2 - 15, tall / 2 + 15):
        out = out.cut(rod_x(back - INSERT_DEPTH, back + 1, y, TUBE_GAP / 2, M3_INSERT))
    return out


# ---- 32x8 matrix -------------------------------------------------------------------------------------

FRAME = (160.0, 43.0, 25.0)
FRAME_SCREWS = [(x, y) for x in (-75, 75) for y in (-16.5, 16.5)]


def matrix_frame():
    """z = 0 is the front. The screen lies in first, then the module, then the back."""
    long, wide, deep = FRAME
    out = box(-long / 2, long / 2, -wide / 2, wide / 2, 0, deep).edges("|Z").fillet(4).faces("<Z").chamfer(0.8)
    out = out.cut(box(-MATRIX_VIEW[0] / 2, MATRIX_VIEW[0] / 2, -MATRIX_VIEW[1] / 2, MATRIX_VIEW[1] / 2, -1, 3))
    pocket = MATRIX[0] + 1.6, MATRIX[1] + 0.6
    out = out.cut(box(-pocket[0] / 2, pocket[0] / 2, -pocket[1] / 2, pocket[1] / 2, 1.6, deep + 1))
    out = out.cut(box(-70.5, 70.5, -13, 13, 10, deep + 1))          # the pin headers at both ends
    for x, y in FRAME_SCREWS:
        out = out.cut(rod(x, y, deep - INSERT_DEPTH, deep + 1, M3_INSERT))
    return out


def matrix_screen():
    return box(-(MATRIX[0] + 1) / 2, (MATRIX[0] + 1) / 2, -MATRIX[1] / 2, MATRIX[1] / 2, 1.6, 2.4)


def matrix_back():
    long, wide, deep = FRAME
    out = box(-long / 2, long / 2, -wide / 2, wide / 2, deep, deep + 3).edges("|Z").fillet(4).faces(">Z").chamfer(0.6)
    # Two ribs that press on the module; foam tape takes up the rest.
    for x in (-40, 40):
        out = out.union(box(x - 2, x + 2, -13, 13, 2.4 + MATRIX[2] + 1.5, deep + 1))
    out = out.cut(box(-68, -56, -7, 7, deep - 1, deep + 4)).cut(box(56, 68, -7, 7, deep - 1, deep + 4))
    for x in (-25, 25):                                             # hangs on two screws
        out = out.cut(rod(x, 0, deep - 1, deep + 4, 8)).cut(slot_y(x, 0, 8, deep - 1, deep + 4, 4.2))
    for x, y in FRAME_SCREWS:
        out = out.cut(rod(x, y, deep - 1, deep + 4, M3))
    return out


def slot_y(x, y0, y1, z0, z1, wide):
    return slot(y0, y1, 0, z0, z1, wide).rotate((0, 0, 0), (0, 0, 1), 90).translate((x, 0, 0))


def matrix_foot():
    """Two of these stand the frame on a table, leaning back 10 degrees. Extruded, so it prints flat."""
    thick = FRAME[2] + 3 + 2 * GAP
    out = cq.Workplane("XY").polyline([(-40, 0), (40, 0), (40, 6), (26, 26), (-26, 26), (-40, 6)]).close().extrude(12)
    out = out.edges("|Z").fillet(2)
    cut = box(-thick / 2, thick / 2, 0, 60, -1, 13).rotate((0, 0, 0), (0, 0, 1), 10).translate((0, 8, 0))
    return out.cut(cut)


# ---- big digit ---------------------------------------------------------------------------------------

HALF = NODE_STEP / 2
# In the order in which the strip runs, as in clock_face.h: middle, x, y, and whether it lies flat.
SEGMENTS = [("g", 0, 0, True), ("b", HALF, HALF, False), ("a", 0, NODE_STEP, True), ("f", -HALF, HALF, False),
            ("e", -HALF, -HALF, False), ("d", 0, -NODE_STEP, True), ("c", HALF, -HALF, False)]
FACE_SCREWS_Y = DIGIT[1] / 2 - 6


def bar(x, y, flat, z0, z1, grow=0.0):
    long, wide = CELL_LONG / 2 + grow, CELL / 2 + grow
    if not flat:
        long, wide = wide, long
    return box(x - long, x + long, y - wide, y + wide, z0, z1).edges("|Z").chamfer(2)


def tray(wide):
    out = box(-wide / 2, wide / 2, -DIGIT[1] / 2, DIGIT[1] / 2, 0, DIGIT[2])
    out = out.cut(box(-wide / 2 + 2.4, wide / 2 - 2.4, -DIGIT[1] / 2 + 2.4, DIGIT[1] / 2 - 2.4, 2, DIGIT[2] + 1))
    return out


def face_screws(wide):
    return [(x, y) for x in (-wide / 2 + 6, wide / 2 - 6) for y in (-FACE_SCREWS_Y, FACE_SCREWS_Y)]


def finish_tray(out, wide):
    for x, y in face_screws(wide):
        a, b = sorted((x - 4, x + 4))
        out = out.union(box(max(a, -wide / 2 + 1), min(b, wide / 2 - 1), y - 4, y + 4, 1, DIGIT[2]))
    for x, y in face_screws(wide):
        out = out.cut(rod(x, y, DIGIT[2] - INSERT_DEPTH, DIGIT[2] + 1, M3_INSERT))
    # The strip goes from digit to digit in the middle; M3 screws hold neighbours together.
    out = out.cut(box(-wide, wide, -8, 8, 2, 10).intersect(
        box(-wide, -wide / 2 + 3, -8, 8, 0, 30).union(box(wide / 2 - 3, wide, -8, 8, 0, 30))))
    for y in (-55, 55):
        for x in (-wide / 2 - 1, wide / 2 - 3):
            out = out.cut(rod_x(x, x + 4, y, 11, M3))
    return out


def digit_body():
    out = tray(DIGIT[0])
    for _, x, y, flat in SEGMENTS:
        out = out.union(bar(x, y, flat, 1, DIGIT[2], RIB))
    for _, x, y, flat in SEGMENTS:
        out = out.cut(bar(x, y, flat, 2, DIGIT[2] + 1))
    # At the six corners the wires pass under the light walls.
    for x in (-HALF, HALF):
        for y in (-NODE_STEP, 0, NODE_STEP):
            out = out.cut(box(x - 10, x + 10, y - 10, y + 10, 2, 5))
    out = finish_tray(out, DIGIT[0])
    out = out.cut(rod(0, HALF - 6, -1, 3, 9)).cut(slot_y(0, HALF - 6, HALF + 4, -1, 3, 4.4))
    return out.cut(rod(0, -HALF, -1, 3, 4.4))


def colon_body():
    out = tray(COLON_WIDE)
    for y in (-HALF, HALF):
        out = out.union(box(-9.5, 9.5, y - 9.5, y + 9.5, 1, DIGIT[2]))
    for y in (-HALF, HALF):
        out = out.cut(box(-7.5, 7.5, y - 7.5, y + 7.5, 2, DIGIT[2] + 1)).cut(box(-10, 10, y - 5, y + 5, 2, 5))
    return finish_tray(out, COLON_WIDE)


def windows(wide, z0, z1, grow):
    if wide == COLON_WIDE:
        return [box(-6 - grow, 6 + grow, y - 6 - grow, y + 6 + grow, z0, z1) for y in (-HALF, HALF)]
    return [bar(x, y, flat, z0, z1, grow - 0.7) for _, x, y, flat in SEGMENTS]


def screen(wide):
    """White: a thin sheet with the segments standing on it."""
    z = DIGIT[2]
    out = box(-wide / 2, wide / 2, -DIGIT[1] / 2, DIGIT[1] / 2, z, z + 0.6)
    for window in windows(wide, z + 0.3, z + 1.6, 0):
        out = out.union(window)
    for x, y in face_screws(wide):
        out = out.cut(rod(x, y, z - 1, z + 3, M3))
    return out


def mask(wide):
    """Black: lies on the white sheet, and the segments come up through it flush."""
    z = DIGIT[2] + 0.6
    out = box(-wide / 2, wide / 2, -DIGIT[1] / 2, DIGIT[1] / 2, z, z + 1)
    for window in windows(wide, z - 1, z + 2, 0.2):
        out = out.cut(window)
    for x, y in face_screws(wide):
        out = out.cut(rod(x, y, z - 1, z + 3, M3))
    return out


def fit_test():
    """Print this first: every hole that has to fit bought hardware, and the board's groove."""
    out = box(0, 72, 0, 34, 0, LID).edges("|Z").fillet(3)
    out = out.cut(rod(16, 15, -1, 9, HOLE_22)).cut(box(16 - NOTCH_WIDE / 2, 16 + NOTCH_WIDE / 2, 15, 15 - HOLE_22 / 2 + NOTCH_TOP, -1, 9))
    out = out.cut(rod(39, 23, -1, 9, GLAND)).cut(rod(39, 8, -1, 9, HOLE_12))
    out = out.cut(rod(52, 8, -1, 9, M3))
    out = out.union(box(50, 58, 18, 26, 1, 9)).cut(rod(54, 22, 1, 10, M3_INSERT))
    out = out.union(box(63, 70, 5, 29, 1, 14)).cut(box(62, 63 + GRIP, 4, 30, 9, 9 + BOARD_THICK))
    return out.cut(box(62, 63 + GRIP, 4, 30, LID, 7))


# ---- the parts: name, solid in its place, the turn onto the bed ---------------------------------------

FLIP = ((1, 0, 0), 180)
ON_SIDE = ((1, 0, 0), 90)
FACE_DOWN = ((0, 1, 0), 90)


def parts():
    return {
        "node_base_esp32": (base(NODE, False), None),
        "node_base_wt32": (base(NODE, True), None),
        "node_lid": (lid(NODE), FLIP),
        "panel_base_esp32": (base(PANEL, False), None),
        "panel_base_wt32": (base(PANEL, True), None),
        "panel_lid_plain": (lid(PANEL), FLIP),
        "panel_lid_1x22": (lid(PANEL, ONE, HOLE_22), FLIP),
        "panel_lid_2x22": (lid(PANEL, TWO, HOLE_22), FLIP),
        "panel_lid_4x22": (lid(PANEL, FOUR, HOLE_22), FLIP),
        "panel_lid_4x12": (lid(PANEL, FOUR, HOLE_12), FLIP),
        "board_clamp": (board_clamp(), None),
        "gland_plug": (gland_plug(), None),
        "beam_holder": (beam_holder(), ON_SIDE),
        "beam_cover": (beam_cover(), FACE_DOWN),
        "field_clamp": (field_clamp(), ON_SIDE),
        "matrix_frame": (matrix_frame(), None),
        "matrix_screen": (matrix_screen(), None),
        "matrix_back": (matrix_back(), FLIP),
        "matrix_foot": (matrix_foot(), None),
        "digit_body": (digit_body(), None),
        "digit_screen": (screen(DIGIT[0]), None),
        "digit_mask": (mask(DIGIT[0]), FLIP),
        "colon_body": (colon_body(), None),
        "colon_screen": (screen(COLON_WIDE), None),
        "colon_mask": (mask(COLON_WIDE), FLIP),
        "fit_test": (fit_test(), None),
    }


def on_bed(solid, turn):
    if turn:
        solid = solid.rotate((0, 0, 0), *turn)
    b = solid.val().BoundingBox()
    return solid.translate((-(b.xmin + b.xmax) / 2, -(b.ymin + b.ymax) / 2, -b.zmin))


# ---- checks ------------------------------------------------------------------------------------------

def overlap(a, b):
    return sum(s.Volume() for s in a.intersect(b).solids().vals())


def boards(network):
    """Stand-ins for the boards at their extreme sizes: the board, its pins and connectors, what is on top."""
    sizes = [(60.0, 26.0)] if network else [(51.8, 28.2), (52.0, 25.5), (55.0, 28.4)]
    for long, wide in sizes:
        z = BOARD_HIGH
        out = box(0.05, long, -wide / 2, wide / 2, z + 0.1, z + 1.7)
        pins = 38.0 if long < 51.9 or network else 48.4
        for side in (-1, 1):
            y0, y1 = sorted((side * (wide / 2 - 0.1), side * (wide / 2 - 2.7)))
            out = out.union(box((long - pins) / 2, (long + pins) / 2, y0, y1, z - 17, z + 1))
        if network:
            out = out.union(box(-2, 20, -8, 8, z + 1, z + 1.7 + 13.7))
        else:
            out = out.union(box(-1, 6, -4.6, 4.6, z + 1, z + 4.9)).union(box(long - 25, long, -9, 9, z + 1, z + 4.9))
        yield long, out


def check(made):
    wrong = []

    def need(ok, what):
        if not ok:
            wrong.append(what)

    for name, (solid, turn) in made.items():
        need(solid.solids().size() == 1 and solid.val().isValid(), f"{name}: not one valid solid")
        b = on_bed(solid, turn).val().BoundingBox()
        need(max(b.xlen, b.ylen, b.zlen) < BED - 10, f"{name}: too big for the printer")

    def clear(a, b, what):
        volume = overlap(a, b)
        need(volume < 0.01, f"{what}: {volume:.1f} mm3 in each other")

    for kind, size in (("node", NODE), ("panel", PANEL)):
        for chip, network in (("esp32", False), ("wt32", True)):
            house = made[f"{kind}_base_{chip}"][0]
            for cover in [n for n in made if n.startswith(f"{kind}_lid")]:
                clear(house, made[cover][0], f"{kind}_base_{chip} and {cover}")
            for long, board in boards(network):
                clear(house, board, f"{kind}_base_{chip} and a board of {long}")
                clear(board_clamp(long), board, f"board_clamp and a board of {long} ({chip})")
                clear(board_clamp(long), house, f"board_clamp at {long} and {kind}_base_{chip}")
                clear(board, made[f"{kind}_lid" if kind == "node" else "panel_lid_plain"][0], f"board and lid of {kind}_{chip}")
                if kind == "panel":
                    for holes in (ONE, TWO, FOUR):
                        blocks = None
                        for x, y in holes:
                            x += PANEL[0] / 2
                            b = box(x - CONTROL_BODY[0] / 2, x + CONTROL_BODY[0] / 2, y - CONTROL_BODY[1] / 2, y + CONTROL_BODY[1] / 2,
                                    PANEL[2] + LID - CONTROL_DEEP, PANEL[2])
                            blocks = b if blocks is None else blocks.union(b)
                        clear(blocks, house, f"contact blocks and panel_base_{chip}")
                        clear(blocks, board, f"contact blocks and a board of {long}")
                        clear(blocks, board_clamp(long), f"contact blocks and board_clamp at {long}")
                        clear(blocks, made[f"panel_lid_{len(holes)}x22"][0].intersect(box(-9, 999, -99, 99, 0, PANEL[2])),
                              f"contact blocks and the lid's strips, {len(holes)} controls")
    need(TWO[1][0] - TWO[0][0] - HEAD >= 20, "less than a finger between two mushroom heads")

    clear(made["matrix_frame"][0], made["matrix_screen"][0], "matrix frame and screen")
    clear(made["matrix_frame"][0], made["matrix_back"][0], "matrix frame and back")
    module = box(-MATRIX[0] / 2, MATRIX[0] / 2, -16.5, 16.5, 2.4, 2.4 + MATRIX[2])
    for name in ("matrix_frame", "matrix_back", "matrix_screen"):
        clear(made[name][0], module, f"{name} and the module")
    for kind in ("digit", "colon"):
        clear(made[f"{kind}_body"][0], made[f"{kind}_screen"][0], f"{kind} body and screen")
        clear(made[f"{kind}_mask"][0], made[f"{kind}_screen"][0], f"{kind} mask and screen")
    for name, x, y, flat in SEGMENTS:
        long, wide = (LEDS * PITCH / 2, 5.0) if flat else (5.0, LEDS * PITCH / 2)
        strip = box(x - long, x + long, y - wide, y + wide, 2.01, 5)
        clear(made["digit_body"][0], strip, f"strip in {name}")
    sensor = box(5.2, 13.2, 9, 29, JAW_GAP / 2 - 5, JAW_GAP / 2 + 5)
    clear(made["beam_holder"][0], sensor, "beam holder and sensor")
    clear(made["beam_holder"][0], made["beam_cover"][0], "beam holder and cover")
    return wrong


def main():
    folder = Path(sys.argv[1] if len(sys.argv) > 1 else "out")
    folder.mkdir(parents=True, exist_ok=True)
    made = parts()
    wrong = check(made)

    import trimesh
    together = cq.Assembly()
    for name, (solid, turn) in made.items():
        flat = on_bed(solid, turn)
        file = folder / f"{name}.stl"
        cq.exporters.export(flat, str(file), tolerance=0.05, angularTolerance=0.2)
        mesh = trimesh.load(file)
        if not (mesh.is_watertight and mesh.is_winding_consistent and mesh.body_count == 1):
            wrong.append(f"{name}: the STL is not one closed body")
        b = flat.val().BoundingBox()
        print(f"{name:18} {b.xlen:6.1f} x {b.ylen:6.1f} x {b.zlen:5.1f} mm  {flat.val().Volume() / 1000:6.1f} cm3  {file.stat().st_size // 1024:4} KB")
        together.add(flat, name=name)
    together.export(str(folder / "cases.step"))
    for line in wrong:
        print("WRONG:", line)
    print(f"{len(made)} parts, {len(wrong)} problems")
    return bool(wrong)


if __name__ == "__main__":
    sys.exit(main())

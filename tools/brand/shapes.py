"""The shapes of the Galaxia mark and of the programs' icons, on a 256 by 256 square.

They follow the logo of FRC team 5987, Galaxia: a planet drawn as one thick ring, cut by a tilted orbit that is heavy
at the lower left and fine at the upper right. The FMS and the phone app have the planet itself. In the other programs
something else takes the planet's place, and the orbit stays the same.
"""

import math

from shapely import affinity
from shapely.geometry import LineString, Point, Polygon, box
from shapely.ops import unary_union

CENTRE = 128
ORBIT_TILT = -31


def rounded(x, y, width, height, radius):
    return box(x + radius, y + radius, x + width - radius, y + height - radius).buffer(radius, 32)


def fillet(shape, radius):
    """Rounds the inside corners."""
    return shape.buffer(radius, 32).buffer(-radius, 32)


def ellipse(left, top, right, bottom):
    middle = ((left + right) / 2, (top + bottom) / 2)
    return affinity.scale(Point(middle).buffer(1, 256), (right - left) / 2, (bottom - top) / 2, origin=middle)


def orbit(heavy, fine):
    """One ellipse taken out of another. The orbit is heavy where they lie far apart."""
    outer = ellipse(-138, -38, 131, 38)
    inner = ellipse(-138 + heavy, -36, 131 - fine, 38 - (heavy + fine) / 2)
    shape = outer.difference(inner)
    # The far side is cut away. Both lower corners lie in the opening, so the cuts cross only the two tips. A heavy
    # orbit gets a shorter tip, to stay clear of the planet.
    tip = [(-104, -8), (-130, -44)] if heavy > 25 else [(-104, -15), (-122, -44)]
    shape = shape.difference(Polygon(tip + [(99, -44), (99, -8)]))
    shape = shape.buffer(-3.6, 32)
    if hasattr(shape, "geoms"):
        shape = max(shape.geoms, key=lambda piece: piece.area)
    shape = shape.buffer(3.6, 32)  # Round tips.
    return affinity.translate(affinity.rotate(shape, ORBIT_TILT, origin=(0, 0)), CENTRE, CENTRE)


def planet(bold):
    middle, radius, width = Point(CENTRE, CENTRE), 86 if bold else 84, 24 if bold else 19
    return middle.buffer(radius + width / 2, 128).difference(middle.buffer(radius - width / 2, 128))


def arc(middle, radius, start, end, width):
    points = [(middle[0] + radius * math.cos(math.radians(degrees)), middle[1] + radius * math.sin(math.radians(degrees)))
              for degrees in range(start, end + 1, 2)]
    return LineString(points).buffer(width / 2, 32)


def radio_mast(bold):
    """The field app: it runs the field's radio and network."""
    top, foot, width = (128, 78) if bold else (128, 56), 222 if bold else 214, 24 if bold else 15
    parts = [Point(top).buffer(24 if bold else 22, 64)]
    parts += [LineString([top, (x, foot)]).buffer(width / 2, 32) for x in (72, 184)]
    if not bold:
        parts.append(LineString([(94, 151), (162, 151)]).buffer(width / 2, 32))
    for radius in (60,) if bold else (48, 80):
        parts += [arc(top, radius, middle - 38, middle + 38, width) for middle in (0, 180)]
    return unary_union(parts)


def joystick(bold):
    """The driver station app. The stick leans, or it would be a rubber stamp."""
    stick = LineString([(92, 68), (136, 172)]).buffer(17 if bold else 13)
    socket = Point(136, 176).buffer(38, 64).intersection(box(0, 0, 256, 180))
    base = fillet(unary_union([rounded(30, 170, 196, 46, 18), socket]), 6)
    return unary_union([Point(92, 68).buffer(40, 64), stick, base])


def camera(bold):
    hump = Polygon([(82, 90), (98, 48), (158, 48), (174, 90)]).buffer(-6).buffer(6, 32)
    body = fillet(unary_union([rounded(26, 76, 204, 130, 22), hump]), 6)
    return body.difference(Point(128, 138).buffer(40, 64))


def play(bold):
    """The live stream."""
    return Polygon([(58, 28), (58, 216), (224, 122)]).buffer(-16).buffer(16, 32)


def mark(body, bold=False, lower=0):
    """A body cut by the orbit, and the orbit, which can hang lower. Bold is for small pictures."""
    ring = affinity.translate(orbit(30, 13) if bold else orbit(25, 10), 0, lower)
    left = body(bold).difference(ring.buffer(10 if bold else 8, 32))
    left = left.buffer(-3.5, 32).buffer(3.5, 32)  # Round ends where the orbit cut, as in the team's logo.
    pieces = left.geoms if hasattr(left, "geoms") else [left]
    return unary_union([piece for piece in pieces if piece.area > 400]), ring

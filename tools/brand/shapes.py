"""The shapes of the Galaxia mark and of the programs' icons, on a 256 by 256 square.

They follow the logo of FRC team 5987, Galaxia: a planet drawn as one thick ring, cut by a tilted orbit that is heavy
at the lower left and fine at the upper right. The FMS and the phone app have the planet itself. In the other programs
something else takes the planet's place, and the orbit stays the same.
"""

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


def stack_light(bold):
    """The field app: the signal tower beside a field. The orbit takes the place of its lowest light."""
    gap = 17 if bold else 12
    dome = Point(128, 58).buffer(48, 64).intersection(box(0, 0, 256, 58)).union(box(80, 57, 176, 78))
    lights = [dome.buffer(-5).buffer(5, 32), box(80, 78 + gap, 176, 158).buffer(-5).buffer(5, 32)]
    return unary_union(lights + [rounded(48, 176 + gap, 160, 238 - 176 - gap, 11)])


def joystick(bold):
    """The driver station app."""
    stem = 16 if bold else 13
    base = rounded(44, 164, 168, 54, 18)
    return fillet(unary_union([Point(128, 60).buffer(43, 64), box(128 - stem, 70, 128 + stem, 180), base]), 10)


def camera(bold):
    hump = Polygon([(82, 90), (98, 48), (158, 48), (174, 90)]).buffer(-6).buffer(6, 32)
    body = fillet(unary_union([rounded(26, 76, 204, 130, 22), hump]), 6)
    return body.difference(Point(128, 138).buffer(40, 64))


def play(bold):
    """The live stream."""
    return Polygon([(58, 28), (58, 228), (228, 128)]).buffer(-16).buffer(16, 32)


def mark(body, bold=False):
    """A body cut by the orbit, and the orbit. Bold is for pictures of 32 pixels and less."""
    ring = orbit(30, 13) if bold else orbit(25, 10)
    left = body(bold).difference(ring.buffer(10 if bold else 8, 32))
    left = left.buffer(-4, 32).buffer(4, 32)  # Round ends where the orbit cut, as in the team's logo.
    pieces = left.geoms if hasattr(left, "geoms") else [left]
    return unary_union([piece for piece in pieces if piece.area > 400]), ring

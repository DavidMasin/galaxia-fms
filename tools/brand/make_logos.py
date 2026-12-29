"""Draws every Galaxia logo and icon: the programs' icons, the FMS's logos and favicon, and the phone app's icons.

The logos in static/img keep the names and pixel sizes the pages and stylesheets expect. Edit shapes.py or the colours
below, then from the repository root:

    pip install shapely pillow fonttools
    python tools/brand/make_logos.py [folder for the phone app's icons and the loose files]
    (cd tools/winres && go run .)
"""

import os
import sys

from fontTools.pens.recordingPen import DecomposingRecordingPen
from fontTools.ttLib import TTFont
from fontTools.varLib.instancer import instantiateVariableFont
from PIL import Image, ImageDraw
from shapely import affinity
from shapely.geometry import Polygon, box

import shapes

INK, BLUE, WHITE = "#0b1013", "#2999ba", "#ffffff"
DEEP, LIGHT_BLUE = "#14566b", "#5cc4e2"
EDGE_ON_DARK, EDGE_ON_LIGHT = "#2b3a42", "#c3ced3"
FONT = os.path.join(os.path.dirname(os.path.abspath(__file__)), "fonts", "Rubik.ttf")
IMAGES = os.path.join("static", "img")
ICO_SIZES = (16, 20, 24, 32, 40, 48, 64, 128, 256)
BOLD_UP_TO = 40  # Pixels. Up to here only the FMS keeps its orbit: across the other shapes it would be noise.
LETTERS_FROM = 64

# Name: what takes the planet's place, the tile, the body, the orbit, and a thin edge where the tile could vanish.
ICONS = {
    "fms": (shapes.planet, INK, WHITE, BLUE, EDGE_ON_DARK),
    "field": (shapes.radio_mast, BLUE, WHITE, INK, None),
    "ds": (shapes.joystick, WHITE, INK, BLUE, EDGE_ON_LIGHT),
    "camera": (shapes.camera, DEEP, WHITE, LIGHT_BLUE, None),
    "stream": (shapes.play, WHITE, BLUE, INK, EDGE_ON_LIGHT),
}

# A picture is a list of (colour, shape), drawn in order.


def place(picture, scale, x, y, origin=(shapes.CENTRE, shapes.CENTRE)):
    """Scales a picture and puts its origin at x, y."""
    return [(colour, affinity.translate(affinity.scale(shape, scale, scale, origin=origin), x - origin[0], y - origin[1]))
            for colour, shape in picture]


def mark(body, body_colour, orbit_colour, bold=False):
    cut, ring = shapes.mark(body, bold)
    return [(body_colour, cut), (orbit_colour, ring)]


def fms_mark(ring_colour, orbit_colour):
    """The mark with "FMS" where the team's logo has its name: in the planet, along the orbit."""
    ((_, letters),), _ = text("FMS", 700, 52, ring_colour)
    left, top, right, bottom = letters.bounds
    letters = affinity.rotate(letters, shapes.ORBIT_TILT, origin=((left + right) / 2, (top + bottom) / 2))
    letters = affinity.translate(letters, 113 - (left + right) / 2, 103 - (top + bottom) / 2)
    return mark(shapes.planet, ring_colour, orbit_colour) + [(ring_colour, letters)]


def tile(name, bold, letters=False):
    body, ground, body_colour, orbit_colour, edge = ICONS[name]
    outline = shapes.rounded(0, 0, 256, 256, 56)
    picture = [(ground, outline)]
    if edge:
        picture = [(edge, outline), (ground, outline.buffer(-10 if bold else -3, 32))]
    if name == "fms":
        content = fms_mark(body_colour, orbit_colour) if letters else mark(body, body_colour, orbit_colour, bold)
        return picture + place(content, 0.98 if bold else 0.94, 128, 128)
    if bold:
        return picture + place([(body_colour, body(True))], 0.9, 128, 128)
    if name == "field":  # The mast is tall, so the orbit passes its foot.
        cut, ring = shapes.mark(body, lower=30)
        return picture + place([(body_colour, cut), (orbit_colour, ring)], 0.85, 128, 129)
    return picture + place(mark(body, body_colour, orbit_colour), 0.88, 128, 128)


def text(words, weight, size, colour):
    """Words as shapes, with the baseline at 0 and the left edge at 0. Returns the picture and its width."""
    font = instantiateVariableFont(TTFont(FONT), {"wght": weight})
    glyphs, names = font.getGlyphSet(), font.getBestCmap()
    x, outlines = 0, []
    for letter in words:
        name, pen = names[ord(letter)], DecomposingRecordingPen(glyphs)
        glyphs[name].draw(pen)
        points = []
        for verb, arguments in pen.value:
            if verb == "moveTo":
                points = [arguments[0]]
            elif verb == "lineTo":
                points.append(arguments[0])
            elif verb == "qCurveTo":
                controls = list(arguments[:-1])
                for i, control in enumerate(controls):
                    start, end = points[-1], arguments[-1]
                    if i + 1 < len(controls):
                        end = ((control[0] + controls[i + 1][0]) / 2, (control[1] + controls[i + 1][1]) / 2)
                    for step in range(1, 13):
                        t = step / 12
                        points.append(tuple((1 - t) ** 2 * a + 2 * t * (1 - t) * b + t * t * c
                                            for a, b, c in zip(start, control, end)))
            elif verb in ("closePath", "endPath"):
                outlines.append(affinity.translate(Polygon(points).buffer(0), x, 0))
        x += glyphs[name].width
    # A counter (the hole of an "a") lies inside its letter, so it is taken out of it.
    shape = Polygon()
    for outline in sorted(outlines, key=lambda o: -o.area):
        shape = shape.difference(outline) if shape.contains(outline.representative_point()) else shape.union(outline)
    scale = size / font["head"].unitsPerEm
    shape = affinity.scale(shape, scale, -scale, origin=(0, 0))
    left, _, right, _ = shape.bounds
    return [(colour, affinity.translate(shape, -left, 0))], right - left


def render(picture, width, height, ground=None):
    """Draws large and scales down, for smooth edges."""
    over = 8 if max(width, height) <= 256 else 4 if max(width, height) <= 1100 else 3
    image = Image.new("RGB" if ground else "RGBA", (width * over, height * over), ground or (0, 0, 0, 0))
    for colour, shape in picture:
        layer = Image.new("L", image.size, 0)
        draw = ImageDraw.Draw(layer)
        for piece in shape.geoms if hasattr(shape, "geoms") else [shape]:
            draw.polygon([(x * over, y * over) for x, y in piece.exterior.coords], fill=255)
            for hole in piece.interiors:
                draw.polygon([(x * over, y * over) for x, y in hole.coords], fill=0)
        image.paste(Image.new(image.mode, image.size, colour), (0, 0), layer)
    # Lanczos overshoots at an edge, which muddies a picture of a few pixels.
    return image.resize((width, height), Image.BOX if width <= BOLD_UP_TO else Image.LANCZOS)


def svg(picture, width, height, label):
    def number(value):
        return ("%.2f" % value).rstrip("0").rstrip(".")
    paths = []
    for colour, shape in picture:
        shape, lines = shape.simplify(0.04), []
        for piece in shape.geoms if hasattr(shape, "geoms") else [shape]:
            for ring in [piece.exterior, *piece.interiors]:
                lines.append("M" + "L".join(number(x) + " " + number(y) for x, y in list(ring.coords)[:-1]) + "Z")
        paths.append('  <path fill="%s" fill-rule="evenodd" d="%s"/>\n' % (colour, "".join(lines)))
    return ('<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %s %s" role="img" aria-label="%s">\n%s</svg>\n'
            % (number(width), number(height), label, "".join(paths)))


def icon_image(name, size):
    return render(place(tile(name, size <= BOLD_UP_TO, size >= LETTERS_FROM), size / 256, size / 2, size / 2), size, size)


def save_ico(name, path):
    images = [icon_image(name, size) for size in ICO_SIZES]
    images[-1].save(path, sizes=[(size, size) for size in ICO_SIZES], append_images=images[:-1])


def upright_logo(width, height, ink=INK, quiet="#4b5d66"):
    """The mark over the name, for a light ground unless other colours are given."""
    unit = min(width, height * 0.8)
    scale = unit * 0.92 / 256
    name, name_width = text("Galaxia", 600, 100, ink)
    line, line_width = text("Field Management System", 500, 100, quiet)
    name_scale, line_scale = unit * 0.76 / name_width, unit * 0.76 / line_width
    total = 200 * scale + 95 * name_scale + 120 * line_scale
    top = (height - total) / 2
    picture = place(mark(shapes.planet, ink, BLUE), scale, width / 2, top + 100 * scale)
    baseline = top + 200 * scale + 95 * name_scale
    picture += place(name, name_scale, width / 2 - unit * 0.38, baseline, origin=(0, 0))
    return picture + place(line, line_scale, width / 2 - unit * 0.38, baseline + 105 * line_scale, origin=(0, 0))


def wordmark(ink):
    """The mark beside the name. Returns the picture, its width and its height."""
    name, name_width = text("Galaxia", 600, 150, ink)
    fms, fms_width = text("FMS", 400, 150, ink)
    picture = place(mark(shapes.planet, ink, BLUE), 0.94, 122, 112)
    picture += place(name, 1, 262, 166, origin=(0, 0)) + place(fms, 1, 262 + name_width + 34, 166, origin=(0, 0))
    return picture, 262 + name_width + 34 + fms_width + 8, 224


def fitted(picture, picture_width, picture_height, width, height):
    scale = min(width * 0.96 / picture_width, height * 0.9 / picture_height)
    return place(picture, scale, width / 2, height / 2, origin=(picture_width / 2, picture_height / 2))


def backdrop(width, height):
    """What closes over the audience display between matches: ink, with the planet and its orbit very large."""
    page = box(0, 0, width, height)
    picture = place(mark(shapes.planet, "#131b20", "#143642"), 7.4, width / 2, height / 2)
    return [(INK, page)] + [(colour, shape.intersection(page)) for colour, shape in picture]


def write_svg(path, picture, width, height, label):
    with open(path, "w", encoding="utf-8", newline="\n") as file:
        file.write(svg(picture, width, height, label))
    print("wrote", path)


def main():
    if not os.path.isdir(IMAGES):
        sys.exit("Run this from the repository root.")
    icons = os.path.join("tools", "winres", "icons")
    for name in ICONS:
        save_ico(name, os.path.join(icons, name + ".ico"))
    save_ico("fms", os.path.join(IMAGES, "favicon.ico"))
    for name, path in {
        "fms": os.path.join(IMAGES, "icon.svg"),
        "field": os.path.join("cmd", "galaxia-field", "ui", "icon.svg"),
        "ds": os.path.join("cmd", "galaxia-ds", "ui", "icon.svg"),
        "camera": os.path.join("camera", "static", "icon.svg"),
        "stream": os.path.join("stream", "static", "icon.svg"),
    }.items():
        write_svg(path, tile(name, True), 256, 256, "")
    square = [(INK, box(0, 0, 256, 256))]
    phone = square + place(fms_mark(WHITE, BLUE), 0.9, 128, 128)

    pictures = {
        "blinds-logo.png": (upright_logo(995, 1443), 995, 1443),
        "alliance-station-logo.png": (upright_logo(995, 1443), 995, 1443),
        "lower-third-logo.png": (place(mark(shapes.planet, INK, BLUE), 3.3, 959 / 2, 360), 959, 720),
        "game-logo.png": (fitted(*wordmark(INK), 2343, 922), 2343, 922),
        "endofmatch-bg.png": (backdrop(1920, 1080), 1920, 1080),
        "panel-icon.png": (place(phone, 2, 256, 256), 512, 512),
        "apple-icon.png": (place(phone, 0.5, 64, 64), 128, 128),
    }
    for name, (picture, width, height) in pictures.items():
        image = render(picture, width, height)
        if name in ("endofmatch-bg.png", "panel-icon.png", "apple-icon.png"):
            image = image.convert("RGB")
        image.save(os.path.join(IMAGES, name), optimize=True)
        print("wrote", os.path.join(IMAGES, name), image.size)

    for suffix, ink in (("", WHITE), ("-on-light", INK)):
        write_svg(os.path.join(IMAGES, "galaxia-mark%s.svg" % suffix), mark(shapes.planet, ink, BLUE), 256, 256, "Galaxia")
        write_svg(os.path.join(IMAGES, "galaxia-wordmark%s.svg" % suffix), *wordmark(ink), "Galaxia FMS")

    write_svg(os.path.join(IMAGES, "galaxia-logo.svg"), upright_logo(256, 372, WHITE, "#a3b4bc"), 256, 372, "Galaxia")

    if len(sys.argv) > 1:
        loose_files(sys.argv[1], phone)


def loose_files(folder, phone):
    """The phone app's pictures, and every icon as SVG and PNG."""
    os.makedirs(folder, exist_ok=True)
    see_through = place(fms_mark(WHITE, BLUE), 0.9, 128, 128)
    for name, picture, ground in (
        ("iphone-icon-1024.png", phone, INK),
        ("iphone-icon-dark-1024.png", see_through, None),
        ("iphone-icon-tinted-1024.png", place(fms_mark(WHITE, "#b4b4b4"), 0.9, 128, 128), "#000000"),
        ("android-foreground-1024.png", place(fms_mark(WHITE, BLUE), 0.6, 128, 128), None),
        ("splash-mark-on-dark-1024.png", mark(shapes.planet, WHITE, BLUE), None),
        ("splash-mark-on-light-1024.png", mark(shapes.planet, INK, BLUE), None),
    ):
        render(place(picture, 4, 512, 512), 1024, 1024, ground).save(os.path.join(folder, name), optimize=True)
        print("wrote", os.path.join(folder, name))
    for name in ICONS:
        write_svg(os.path.join(folder, name + ".svg"), tile(name, False, True), 256, 256, "")
        write_svg(os.path.join(folder, name + "-small.svg"), tile(name, True), 256, 256, "")
        icon_image(name, 512).save(os.path.join(folder, name + "-512.png"), optimize=True)


if __name__ == "__main__":
    main()

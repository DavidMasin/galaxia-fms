"""Draws the documentation site's pictures: the logo in the header, the favicon, the phone icon and the picture a chat
shows beside a shared link.

From the repository root, with the packages that make_logos.py needs:

    python tools/brand/make_site_pictures.py
"""

import os
import sys

from shapely.geometry import box

import make_logos as logos
import shapes

SITE = os.path.join("docs", "assets", "site")
QUIET = "#a3b4bc"


def social():
    """1200 by 630: the mark and the name on ink, with the very large planet of the audience display behind."""
    width, height = 1200, 630
    page = box(0, 0, width, height)
    behind = logos.place(logos.mark(shapes.planet, "#10181c", "#123038"), 3.6, 1000, 330)
    picture = [(logos.INK, page)] + [(colour, shape.intersection(page)) for colour, shape in behind]
    picture += logos.place(logos.wordmark(logos.WHITE)[0], 0.92, 62, 128, origin=(0, 0))
    for line, baseline, size, colour in (
        ("Run any game on your practice field,", 420, 44, logos.WHITE),
        ("with field electronics that plug in and work.", 478, 44, logos.WHITE),
        ("Guides for FRC teams", 556, 32, QUIET),
    ):
        words, _ = logos.text(line, 400, size, colour)
        picture += logos.place(words, 1, 88, baseline, origin=(0, 0))
    return logos.render(picture, width, height, logos.INK)


def main():
    if not os.path.isdir(SITE):
        sys.exit("Run this from the repository root.")
    # The header is ink in the dark and in the light look, so one white mark serves both.
    logos.write_svg(os.path.join(SITE, "logo.svg"), logos.mark(shapes.planet, logos.WHITE, logos.BLUE), 256, 256, "Galaxia")
    logos.write_svg(os.path.join(SITE, "favicon.svg"), logos.tile("fms", True), 256, 256, "")
    square = [(logos.INK, box(0, 0, 256, 256))]
    phone = logos.place(square + logos.place(logos.fms_mark(logos.WHITE, logos.BLUE), 0.9, 128, 128), 180 / 256, 90, 90)
    for name, image in (("touch-icon.png", logos.render(phone, 180, 180, logos.INK)), ("social.png", social())):
        image.save(os.path.join(SITE, name), optimize=True)
        print("wrote", os.path.join(SITE, name), image.size)


if __name__ == "__main__":
    main()

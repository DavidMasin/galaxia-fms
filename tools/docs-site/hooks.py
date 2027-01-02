"""Gives a title and a description to the pages that can have no front matter, and writes robots.txt (MkDocs runs this,
see mkdocs.yml).

The FMS shows the handbook itself and would print the front matter, and a release's notes are also the text of the
release on GitHub.
"""
import re
from pathlib import Path


def on_page_markdown(markdown, page, config, files):
    release = re.fullmatch(r"releases/v([\d.]+)\.md", page.file.src_uri)
    if page.file.src_uri == "handbook.md":
        page.meta.setdefault(
            "description",
            "From installing Galaxia FMS to an evening of matches and closing up, in simple words with pictures.",
        )
    elif release:
        page.meta.setdefault("search", {"boost": 0.5})  # A guide comes before an old release that names the same.
        page.meta.setdefault("title", f"Version {release[1]}")
        page.meta.setdefault("description", f"What is new in version {release[1]} of Galaxia FMS.")


def on_post_build(config):
    """Search engines read robots.txt at the top of a domain. It names the sitemap by the address in mkdocs.yml."""
    text = f"User-agent: *\nAllow: /\n\nSitemap: {config.site_url}sitemap.xml\n"
    Path(config.site_dir, "robots.txt").write_text(text, encoding="utf-8")

"""Gives a title and a description to the pages that can have no front matter, sets the
order of the search, and writes robots.txt (MkDocs runs this,
see mkdocs.yml).

The FMS shows the handbook itself and would print the front matter, and a release's notes are also the text of the
release on GitHub.
"""
import re
from pathlib import Path

# The order of the search, by page: what helps somebody at a field comes before reference lists and old releases.
# The first line that fits counts; every other page has 1. Here and not in the pages, as some can have no front matter.
SEARCH_ORDER = (
    (0.6, r"(app/)?notices\.md"),
    (0.3, r"(api|milestones|releases|develop)/.*|sdk/.*-reference\.md|PLAN\.md|architecture\.md|games/keys\.md"),
    (3, r"help/.*"),
    (2, r"(run|setup)/.*|(handbook|practice|installing|accounts)\.md"),
)


def on_page_markdown(markdown, page, config, files):
    for boost, pages in SEARCH_ORDER:
        if re.fullmatch(pages, page.file.src_uri):
            page.meta.setdefault("search", {}).setdefault("boost", boost)
            break
    release = re.fullmatch(r"releases/v([\d.]+)\.md", page.file.src_uri)
    if page.file.src_uri == "handbook.md":
        page.meta.setdefault(
            "description",
            "From installing Galaxia FMS to an evening of matches and closing up, in simple words with pictures.",
        )
    elif release:
        page.meta.setdefault("title", f"Version {release[1]}")
        page.meta.setdefault("description", f"What is new in version {release[1]} of Galaxia FMS.")


def on_post_build(config):
    """Search engines read robots.txt at the top of a domain. It names the sitemap by the address in mkdocs.yml."""
    text = f"User-agent: *\nAllow: /\n\nSitemap: {config.site_url}sitemap.xml\n"
    Path(config.site_dir, "robots.txt").write_text(text, encoding="utf-8")

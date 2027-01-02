#!/usr/bin/env python3
"""Checks the guides for what MkDocs does not look at. build.sh runs it after every build.

    check.py                      check every page of the site
    check.py docs/app.md docs/app check only these files and folders
    check.py --outside            ask every address outside the site whether it still answers (slow, needs internet)

It prints file:line and what is wrong, and ends with 1 when it found something. A warning does not count.
"""
import argparse
import concurrent.futures
import os
import re
import sys
import urllib.error
import urllib.request
from pathlib import Path

import pathspec
import yaml

ROOT = Path(__file__).resolve().parents[2]
DOCS = ROOT / "docs"
OWN_RULES = Path(__file__).with_name("not-public.txt")
MAX_PICTURE = 400 * 1024
MAX_DESCRIPTION = 160
PICTURES = {".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg"}
TEXTS = {".md", ".yaml", ".yml", ".html", ".css", ".js", ".svg", ".json", ".txt"}
# The site's address stands in mkdocs.yml. The FMS (web/handbook.go) and the README files repeat it, which is checked.
SITE = re.search(r"^site_url: (\S+)", (ROOT / "mkdocs.yml").read_text(encoding="utf-8"), re.M)[1]
GITHUB_ADDRESS = "galaxia5987.github.io"
REPOSITORY = "https://github.com/Galaxia5987/galaxia-fms/"

# Drawings that the site has as copies of the repository's own, and where the original is.
COPIES = {
    "docs/images/build-electronics/first-try-wiring.svg": "field-devices/kits/devices/all-rounder-devkit.svg",
    "docs/images/build-electronics/team-stop-wiring.svg": "field-devices/kits/devices/team-stop-eth.svg",
    "docs/images/build-electronics/goal-lights-wiring.svg": "field-devices/kits/devices/goal-lights-devkit.svg",
}

# These pages carry no front matter: the FMS shows the handbook itself, and a release's notes are also the text of the
# release on GitHub. hooks.py gives them their title and description.
WITHOUT_FRONT_MATTER = re.compile(r"docs/(handbook|releases/v[\d.]+)\.md")

FRONT_MATTER = re.compile(r"\A---\n(.*?)\n---[ \t]*(?:\n|\Z)", re.S)
FENCE = re.compile(r"^[ \t>]*(```+|~~~+)")
INLINE_CODE = re.compile(r"(`+)(?!`).*?(?<!`)\1(?!`)")
MARKDOWN_PICTURE = re.compile(r"!\[([^\]]*)\][(\[]")
HTML_PICTURE = re.compile(r"<img\b[^>]*>", re.I | re.S)
HTML_ALT = re.compile(r"""\balt\s*=\s*(?:"\s*[^"\s][^"]*"|'\s*[^'\s][^']*')""", re.I)
OUTSIDE_PICTURE = re.compile(r"""!\[[^\]]*\]\(\s*<?(?:https?:)?//|<img\b[^>]*\bsrc\s*=\s*["']?(?:https?:)?//""", re.I)
ADDRESS = re.compile(r"""https?://[^\s<>"'`\]]+""")
CLAUDE_PAGE = re.compile(r"https?://(?:[\w-]+\.)*(?:claude\.(?:ai|com|site)|claudeusercontent\.com)\b", re.I)


def read(path):
    return path.read_text(encoding="utf-8")


def line_of(text, position):
    return text.count("\n", 0, position) + 1


def without_code(text):
    """The text with code blanked out, every other character in its old place."""
    lines, fence = [], None
    for line in text.split("\n"):
        mark = FENCE.match(line)
        if fence:
            if mark and mark[1].startswith(fence) and not line.strip(" \t>`~"):
                fence = None
            lines.append(" " * len(line))
        elif mark:
            fence = mark[1]
            lines.append(" " * len(line))
        else:
            lines.append(INLINE_CODE.sub(lambda code: " " * len(code[0]), line))
    return "\n".join(lines)


def addresses(text):
    for found in ADDRESS.finditer(text):
        address = found[0].rstrip(".,;:!?*")
        while address.endswith(")") and address.count(")") > address.count("("):
            address = address[:-1].rstrip(".,;:!?*")
        yield found.start(), address


def rules():
    """What must not stand on a public site: our own list, and one that is itself private (DOCS_PRIVATE_WORDS)."""
    private = os.environ.get("DOCS_PRIVATE_WORDS")
    for file in [OWN_RULES] + ([Path(private)] if private else []):
        for line in read(file).splitlines():
            if line.strip() and not line.startswith("#"):
                pattern, _, reason = line.partition("\t")
                if not reason.strip():
                    sys.exit(f"{file}: no tab and reason after the pattern: {line}")
                yield re.compile(pattern, re.I), reason.strip()


def check_front_matter(name, text):
    found = FRONT_MATTER.match(text)
    if WITHOUT_FRONT_MATTER.fullmatch(name):
        if found:
            yield 1, "this page must have no front matter: it is also shown outside the site"
        return
    if not found:
        yield 1, "no front matter with a title and a description"
        return
    try:
        meta = yaml.safe_load(found[1])
    except yaml.YAMLError as err:
        yield 1, f"the front matter is not valid YAML: {err}".replace("\n", " ")
        return
    meta = meta if isinstance(meta, dict) else {}
    for key in "title", "description":
        if not str(meta.get(key) or "").strip():
            yield 1, f"no {key} in the front matter"
    length = len(str(meta.get("description") or ""))
    if length > MAX_DESCRIPTION:
        yield 1, f"the description has {length} characters, more than {MAX_DESCRIPTION}"


def check_lists(text):
    """What belongs to a point of a list needs four spaces a level on the site; with two or three, which is enough on
    GitHub, the site shows it flat, outside its point."""
    fence, in_list, after_blank, block = None, False, False, 0  # block: how far the text since the last empty line is indented
    for number, line in enumerate(text.split("\n"), 1):
        mark = FENCE.match(line)
        if fence:
            if mark and mark[1].startswith(fence) and not line.strip(" \t`~"):
                fence = None
            continue
        if not line.strip():
            after_blank, block = True, 0
            continue
        indent = len(line) - len(line.lstrip(" "))
        point = re.match(r" *(?:[-*+]|\d+[.)]) ", line)
        if after_blank and in_list:
            block = indent
        if point and indent < block and block >= 4:
            yield number, "put an empty line before this point of the list, or the site joins it to the text above"
        if not indent:
            block = 0
            in_list = bool(point) or in_list and not after_blank and not line.startswith(("#", "|", "```", "<"))
        elif in_list and indent % 4 > 1 and (point or after_blank or mark):
            yield number, "indent what belongs to a point of a list by four spaces a level, or the site shows it outside"
        if mark:
            fence = mark[1]
        after_blank = False


def check_page(name, text):
    yield from check_front_matter(name, text)
    yield from check_lists(text)
    prose = without_code(text)
    for found in MARKDOWN_PICTURE.finditer(prose):
        if not found[1].strip():
            yield line_of(prose, found.start()), "a picture without a text that says what is on it"
    for found in HTML_PICTURE.finditer(prose):
        if not HTML_ALT.search(found[0]):
            yield line_of(prose, found.start()), "a picture without a text that says what is on it"
    for found in OUTSIDE_PICTURE.finditer(prose):
        yield line_of(prose, found.start()), "a picture from another address: put the file into docs/images and link that"
    for found in re.finditer(r"^[ \t]*(?:!!!|\?\?\?\+?) ", prose, re.M):
        yield line_of(prose, found.start()), "write a note as GitHub does: > [!NOTE]"
    if name == "docs/handbook.md":
        for found in re.finditer(r"^[ \t]*>[ \t]*\[!\w+\]", prose, re.M):
            yield line_of(prose, found.start()), "the FMS does not know [!NOTE]: use a plain > quote in the handbook"
    for position, address in addresses(prose):
        found = re.match(re.escape(REPOSITORY) + r"(?:blob|tree|raw|edit)/main/([^#?]*)", address)
        if found and not (ROOT / urllib.request.unquote(found[1])).exists():
            yield line_of(prose, position), f"this file is not in the repository: {found[1]}"


def check_text(text, forbidden):
    for found in re.finditer(r"^(?:<{7}|>{7}) ", text, re.M):
        yield line_of(text, found.start()), "a conflict of git that nobody has solved"
    for found in CLAUDE_PAGE.finditer(text):
        yield line_of(text, found.start()), f"a link to a Claude page: {found[0]}"
    for found in re.finditer(r"/mnt/project-files\b", text):
        yield line_of(text, found.start()), "a path of the project's files, which no reader has"
    for pattern, reason in forbidden:
        for found in pattern.finditer(text):
            yield line_of(text, found.start()), f"not for a public site: {reason}: {found[0]}"


def files_to_check(only):
    files = [p for folder in (DOCS, ROOT / "tools/docs-site/overrides") for p in folder.rglob("*") if p.is_file()]
    files.append(ROOT / "mkdocs.yml")
    if only:
        wanted = [Path(p).resolve() for p in only]
        for path in wanted:
            if not path.exists():
                sys.exit(f"{path}: no such file or folder")
        files = [f for f in files if any(f == w or w in f.parents for w in wanted)]
        if not files:
            sys.exit("Nothing was checked: give files or folders of docs/.")
    return sorted(files)


def address_on_site(page):
    """The address of a page in docs/: app.md and app/index.md both are app/."""
    path = page.relative_to(DOCS).with_suffix("")
    return (path.parent if path.name.lower() in ("index", "readme") else path).as_posix()


def check_whole(files):
    """What shows only when files are looked at together."""
    places = {}
    for page in files_to_check([DOCS]):
        if page.suffix == ".md" and page.parent != DOCS / "assets/site":
            places.setdefault(address_on_site(page), []).append(page)
    for address, pages in places.items():
        if len(pages) > 1 and any(page in files for page in pages):
            names = " and ".join(page.relative_to(ROOT).as_posix() for page in pages)
            yield f"{names}: both become /{address}/ on the site, and only one of them is shown"
    for copy, original in COPIES.items():
        if ROOT / copy in files and (ROOT / copy).read_bytes() != (ROOT / original).read_bytes():
            yield f"{copy}: is no longer the same as {original}: copy it again"


def unused_pictures():
    """Pictures in docs/ that no page names. MkDocs puts them on the site all the same."""
    texts = "\n".join(read(f) for f in files_to_check([]) if f.suffix in (".md", ".html", ".css", ".js", ".yml"))
    settings = re.search(r"^exclude_docs: \|\n((?:  .*\n)+)", read(ROOT / "mkdocs.yml"), re.M)
    left_out = pathspec.GitIgnoreSpec.from_lines(line.strip() for line in settings[1].splitlines())
    return [f for f in files_to_check([DOCS]) if f.suffix.lower() in PICTURES and f.name not in texts
            and not left_out.match_file(f.relative_to(DOCS).as_posix())]


def place_of(file, folder):
    if folder.resolve() in file.resolve().parents:
        return file.relative_to(folder).as_posix() + " on the site"
    return file.relative_to(ROOT).as_posix()


def check_own_links(folder):
    """Links that carry the site's whole address: in a page, where MkDocs takes them for a link to somebody else, and in
    the README files and the FMS, which are not on the site."""
    found = {}
    readmes = [ROOT / "README.md", *sorted((ROOT / "sdk").rglob("README.md"))]
    for file in [*sorted(folder.rglob("*.html")), *readmes]:
        before = r"\(" if file in readmes else r"""<a\b[^>]*\bhref=["']?"""
        for link in re.finditer(before + re.escape(SITE) + r"""([^\s"'>#?)]*)#?([^\s"'>)]*)""", read(file)):
            page = folder / link[1]
            page = page / "index.html" if page.is_dir() else page
            if not page.is_file() or link[2] and not re.search(rf"""\bid=["']?{re.escape(link[2])}[\s"'>]""", read(page)):
                found.setdefault(link[0].split(SITE)[1], place_of(file, folder))
    for address, place in found.items():
        print(f"{place}: links to {SITE}{address}, which is not there")
    count = len(found)
    for file in [*readmes, ROOT / "web/handbook.go", ROOT / "mkdocs.yml"]:
        if GITHUB_ADDRESS in read(file).lower():
            print(f"{file.relative_to(ROOT).as_posix()}: names {GITHUB_ADDRESS}, but the site is at {SITE}")
            count += 1
    return count


def check_built(folder):
    """What the built pages would fetch from another server as soon as somebody opens them."""
    found = {}
    for file in sorted(folder.rglob("*.html")):
        for tag in re.finditer(r"<(script|img|iframe|video|audio|source|link)\b[^>]*>", read(file)):
            if tag[1] == "link" and re.search(r"""\brel=["']?(?:canonical|next|prev|alternate|edit)\b""", tag[0]):
                continue
            outside = re.search(r"""\b(?:src|href)=["']?((?:https?:)?//[^\s"'>]+)""", tag[0])
            if outside:
                found.setdefault(outside[1], file.relative_to(folder).as_posix())
    for address, place in found.items():
        print(f"{place} on the site: fetches {address}, but nothing may come from another server")
    return len(found) + check_own_links(folder)


def check(files):
    forbidden = list(rules())
    count = 0
    for file in files:
        name = file.relative_to(ROOT).as_posix()
        problems = []
        if file.suffix.lower() in PICTURES and file.stat().st_size > MAX_PICTURE:
            problems.append((1, f"the picture has {file.stat().st_size // 1024} KB, more than {MAX_PICTURE // 1024}"))
        if file.suffix.lower() in TEXTS:
            text = read(file)
            problems += check_text(text, forbidden)
            if file.suffix == ".md" and name != "docs/assets/site/README.md":
                problems += check_page(name, text)
        for line, problem in sorted(problems):
            print(f"{name}:{line}: {problem}")
        count += len(problems)
    for problem in check_whole(files):
        print(problem)
        count += 1
    for file in unused_pictures():
        if file in files:
            print(f"Warning: {file.relative_to(ROOT).as_posix()}: no page uses this picture, but it is on the site")
    print(f"Checked {len(files)} files: " + (f"{count} things to put right." if count else "all well."))
    return count


def ask(address):
    """Why an address does not answer, or None. A server that refuses a program (403, 429) may still show a person the
    page, so that answer begins with "refused" and is listed without counting as broken."""
    request = urllib.request.Request(address, headers={"User-Agent": "Mozilla/5.0 (link check)"})
    problem = None
    for _ in range(2):
        try:
            with urllib.request.urlopen(request, timeout=20):
                return None
        except urllib.error.HTTPError as err:
            if err.code in (401, 403, 405, 429):
                return f"refused with {err.code}"
            problem = f"answers {err.code}"
            if err.code in (404, 410):
                return problem
        except (OSError, ValueError) as err:
            problem = str(err)
    return problem


def check_outside(files):
    places = {}
    for file in files:
        if file.suffix == ".md":
            text = without_code(read(file))
            for position, address in addresses(text):
                host = re.match(r"https?://([^/:?#]*)", address)[1]
                # Addresses of a field (10.0.100.5, localhost, galaxia.local) answer only there. The repository's files
                # are checked without internet, in check_page.
                if re.fullmatch(r"[\d.]+|[^.]*|.*\.local|(?:.*\.)?example\.(?:com|org|net)", host):
                    continue
                if address.startswith((REPOSITORY + "blob/main/", REPOSITORY + "tree/main/")):
                    continue
                place = f"{file.relative_to(ROOT).as_posix()}:{line_of(text, position)}"
                places.setdefault(address.split("#")[0], []).append(place)
    with concurrent.futures.ThreadPoolExecutor(8) as pool:
        answers = dict(zip(places, pool.map(ask, places)))
    refused = {address: problem for address, problem in answers.items() if (problem or "").startswith("refused")}
    for address, problem in sorted(refused.items()):
        print(f"{address} ({problem}: look at it yourself)")
    broken = {address: problem for address, problem in answers.items() if problem and address not in refused}
    for address, problem in sorted(broken.items()):
        print(f"{address} ({problem})\n    " + "\n    ".join(places[address]))
    print(f"Asked {len(places)} addresses: {len(broken)} are broken, {len(refused)} refused a program.")
    return len(broken)


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--outside", action="store_true", help="check the links that leave the site instead")
    parser.add_argument("--built", type=Path, help="the folder of the built site, to check that too")
    parser.add_argument("paths", nargs="*", help="files or folders to check, instead of everything")
    options = parser.parse_args()
    files = files_to_check(options.paths)
    count = (check_outside if options.outside else check)(files)
    if options.built:
        count += check_built(options.built)
    sys.exit(1 if count else 0)


if __name__ == "__main__":
    main()

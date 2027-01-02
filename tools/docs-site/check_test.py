"""Tests of check.py: python tools/docs-site/check_test.py"""
import contextlib
import io
import tempfile
import unittest
from pathlib import Path

import check

START = "---\ntitle: A page\ndescription: What it is for.\n---\n\n# A page\n"


def problems(body, name="docs/page.md"):
    return [text for _, text in [*check.check_page(name, body), *check.check_text(body, list(check.rules()))]]


class CheckTest(unittest.TestCase):
    def test_good_page(self):
        self.assertEqual([], problems(START + """
![The map](images/map.png) <img src="a.png" alt="A board">

> [!NOTE]
> Open http://10.0.100.5:8080, ssh pi@galaxia-pi.local, `C:\\Users\\<you>\\Documents`, AA:BB:CC:DD:EE:FF, me@example.com.

```
!!! note
![](in-code.png)
```
See https://github.com/Galaxia5987/galaxia-fms/blob/main/README.md#status.
"""))

    def test_each_problem_is_found(self):
        for body in (
            "![](a.png)", '<img src="a.png">', '<img src="a.png" alt="">', "!!! note", "<<<<<<< HEAD",
            "![A board](https://github.com/x/y/blob/main/a.png)", '<img alt="A" src="https://example.com/a.png">',
            "https://claude.ai/code/x", "/mnt/project-files/docs-site/plan.md",
            "https://github.com/Galaxia5987/galaxia-fms/blob/main/no-such-file.md",
            "someone@team.org.il", "a8-29-dc-0e-52-43", "10.10.3.7", "C:\\Users\\Somebody\\x", "/home/somebody/x",
            "pc.tail1234.ts.net", "100.101.2.3", "ghp_abcdefghijklmnopqrstuvwx",
        ):
            with self.subTest(body):
                self.assertEqual(1, len(problems(START + body)), problems(START + body))

    def test_front_matter(self):
        self.assertEqual(1, len(problems("# No front matter")))
        self.assertEqual(1, len(problems("---\ntitle: A\n---\n")))
        self.assertEqual(1, len(problems(f"---\ntitle: A\ndescription: {'x' * 161}\n---\n")))
        self.assertEqual([], problems("# Handbook\n", "docs/handbook.md"))
        self.assertEqual(2, len(problems(START + "> [!NOTE]\n> No.", "docs/handbook.md")))

    def test_lists(self):
        for good in ("- a\n    - b\n", "- a\n  goes on\n- b\n", "- a\n    - b\n- c\n", "1. a\n\n    ```\n  x\n    ```\n", "- a\n\nText\n\n  more"):
            self.assertEqual([], list(check.check_lists(good)), good)
        for bad in "- a\n  - b\n", "1. a\n   - b\n", "1. a\n\n   More.\n", "- a\n  ```\n  x\n  ```\n", "1. a\n\n    More.\n2. b\n", \
                "1. a\n\n    - b\n    - c\n2. d\n3. e\n":
            self.assertEqual(1, len(list(check.check_lists(bad))), bad)

    def test_address_on_site(self):
        for page, address in ("app.md", "app"), ("app/index.md", "app"), ("app/more.md", "app/more"), ("index.md", "."):
            self.assertEqual(address, check.address_on_site(check.DOCS / page))

    def test_own_links(self):
        """In the built pages, and in the README files, which are not on the site."""
        with tempfile.TemporaryDirectory() as folder, contextlib.redirect_stdout(io.StringIO()) as said:
            page = Path(folder, "start/index.html")
            page.parent.mkdir()
            page.write_text(f'<h2 id="a">A</h2><a href="{check.SITE}start/#a">1</a><a href="{check.SITE}none/">2</a>')
            check.check_own_links(Path(folder))
        self.assertIn(f"start/index.html on the site: links to {check.SITE}none/", said.getvalue())
        self.assertNotIn(f"{check.SITE}start/#a,", said.getvalue())
        self.assertIn(f"README.md: links to {check.SITE}handbook/", said.getvalue())

    def test_line_numbers(self):
        self.assertEqual([(8, "write a note as GitHub does: > [!NOTE]")],
                         list(check.check_page("docs/page.md", START + "\n!!! note")))


if __name__ == "__main__":
    unittest.main()

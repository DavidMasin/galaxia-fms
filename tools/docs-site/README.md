# The documentation site

The site at https://fms.galaxia5987.com/ is built from the guides in `docs/` with
[Material for MkDocs](https://squidfunk.github.io/mkdocs-material/). The guides stay plain Markdown, so they read the
same on GitHub, and the handbook still opens inside the FMS without internet.

```
tools/docs-site/build.sh          # build into site/ and check every link, picture and page
tools/docs-site/build.sh serve    # show it at http://localhost:8000 and rebuild on every change
tools/docs-site/build.sh offline  # build a copy that opens without a server: open site/index.html
tools/docs-site/build.sh outside  # ask every address outside the site whether it still answers
```

It needs Python 3.10 or newer and makes its own environment in `.docs-venv/` the first time.

## Where things are

| Path | What |
|------|------|
| `mkdocs.yml` | The site's settings |
| `docs/.nav.yml` | The menu. A guide that was in `docs/` before the site stays there; a new page goes into its section's folder and is taken into the menu by itself |
| `docs/assets/site/` | Logo, font and colours of the site |
| `tools/docs-site/overrides/` | Changes to the theme's own pages |
| `tools/docs-site/requirements.txt` | The exact versions the site is built with |
| `tools/docs-site/check.py` | What the build checks beyond links: front matter, pictures, notes, links into the repository, and what is not for a public site. `check.py <file or folder>` checks only that |
| `tools/docs-site/not-public.txt` | What must not stand on the site: e-mail addresses, MAC addresses, keys and so on |
| `tools/docs-site/hooks.py` | The title and description of the handbook and the release notes, which can have no front matter, the order of the search, and `robots.txt` |

## How it is published

`.github/workflows/docs.yml` builds and checks the site for every pull request that changes it, and keeps it with the
run as `docs-site`: unpack it and open `index.html`. When the change is on `main`, it is published on GitHub Pages. An
admin of the repository turns that on once, best before the first merge: **Settings → Pages → Source: GitHub Actions**.
When it was turned on later, **Actions → Documentation site → Run workflow** publishes the site. Once a week the workflow also asks every link that leaves the site.

The site's address is a custom domain. It is set in the same place, **Settings → Pages → Custom domain**; with a
workflow that publishes, GitHub needs no `CNAME` file and ignores one. The domain's DNS needs a `CNAME` record from
`fms` to `galaxia5987.github.io`. If the address ever changes, change `site_url` in `mkdocs.yml`, `guidesUrl` in
`web/handbook.go` and the links in `README.md` and `sdk/`: the build and `go test ./web` stop until all agree.

Search engines find the pages through `sitemap.xml`, which `robots.txt` names. `hooks.py` writes that file.

Names that must not be on the site, such as a real Wi-Fi name, do not go into `not-public.txt`, which is public. Put them
into a file of your own in the same form and run `DOCS_PRIVATE_WORDS=<that file> tools/docs-site/build.sh`.

## Writing a page

- Start with front matter that has a `title` and a one-line `description`, then one `#` heading.
- Link to another guide by its file, such as `[Accounts](accounts.md)` or `[Devices](../devices.md)`. The build turns
  it into the right address and stops if the file or the heading is not there.
- Link to a file of the repository that is not a guide with its whole address,
  `https://github.com/Galaxia5987/galaxia-fms/blob/main/...`.
- A note or a warning is written as GitHub writes it:

  ```
  > [!WARNING]
  > Keep the Driver Station's own stop within reach.
  ```

  `docs/handbook.md` is also shown by the FMS itself, which does not know this form: use a plain `>` quote there.
- Pictures go into `docs/images/<section>/`, at most 1600 pixels wide and 400 KB, with a text that says what is on them.

## Building blocks

They are plain HTML classes, so on GitHub the list or the word reads as usual. Not in `docs/handbook.md`. The blank lines
inside a `<div>` are needed.

**Cards**, for a section's first page. Each point starts with a bold link, and the whole card opens it:

```
<div class="cards" markdown>

- **[Run the field](../handbook.md)**<br>
  From two empty computers to the last run of the evening.
- **[Devices](../devices.md)** <span class="badge badge-sim">Tried in simulation only</span><br>
  Buttons, lights and counters.

</div>
```

**Steps**, a numbered list with a line down the side. What belongs to a step is indented by four spaces:

```
<div class="steps" markdown>

1. **Start the program.** Open `galaxia-fms`.

    You see the first page.

2. **Press Setup.** The menu opens.

</div>
```

**Badges**, in a list, a table or a card, never inside a `#` heading, where they would become part of its address:

```
<span class="badge badge-sim">Tried in simulation only</span>
<span class="badge badge-real">Tried on a real field</span>
<span class="badge">Needs internet</span>
```

**Keys**: `<kbd>Ctrl</kbd> + <kbd>P</kbd>`. Pictures open large on a press by themselves; `{ .no-zoom }` after a picture
stops that. Tables scroll sideways by themselves on a phone. Diagrams are `mermaid` fences: flowchart, sequence, state,
class and Gantt diagrams work, mind maps, architecture diagrams and maths do not.

Material for MkDocs gets fixes until May 2027. [Zensical](https://zensical.org), by the same people, reads the same
`mkdocs.yml`, and is where the site goes when it can do what the site needs.

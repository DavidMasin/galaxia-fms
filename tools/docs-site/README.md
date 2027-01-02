# The documentation site

The site at https://galaxia5987.github.io/galaxia-fms/ is built from the guides in `docs/` with
[Material for MkDocs](https://squidfunk.github.io/mkdocs-material/). The guides stay plain Markdown, so they read the
same on GitHub, and the handbook still opens inside the FMS without internet.

```
tools/docs-site/build.sh          # build into site/ and check every link and picture
tools/docs-site/build.sh serve    # show it at http://localhost:8000 and rebuild on every change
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

Material for MkDocs gets fixes until May 2027. [Zensical](https://zensical.org), by the same people, reads the same
`mkdocs.yml`, and is where the site goes when it can do what the site needs.

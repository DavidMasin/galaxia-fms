#!/usr/bin/env bash
# Builds the documentation site into site/, and stops at a broken link, a missing picture or a page that is in no menu.
#   tools/docs-site/build.sh          build and check
#   tools/docs-site/build.sh serve    show it at http://localhost:8000 and rebuild on every change
set -euo pipefail
cd "$(dirname "$0")/../.."
venv="${DOCS_VENV:-.docs-venv}"
if [ ! -x "$venv/bin/mkdocs" ]; then
  python3 -m venv "$venv"
  "$venv/bin/pip" install --quiet -r tools/docs-site/requirements.txt
fi
export NO_MKDOCS_2_WARNING=1
if [ "${1:-}" = "serve" ]; then
  exec "$venv/bin/mkdocs" serve --strict
fi
"$venv/bin/mkdocs" build --strict

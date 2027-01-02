#!/usr/bin/env bash
# Builds the documentation site into site/, and stops at a broken link, a missing picture, a page that is in no menu,
# or anything check.py finds.
#   tools/docs-site/build.sh           build and check
#   tools/docs-site/build.sh serve     show it at http://localhost:8000 and rebuild on every change
#   tools/docs-site/build.sh offline   build a copy that opens from a folder, without a server: site/index.html
#   tools/docs-site/build.sh outside   ask every address outside the site whether it still answers
set -euo pipefail
cd "$(dirname "$0")/../.."
venv="${DOCS_VENV:-.docs-venv}"
if ! cmp -s tools/docs-site/requirements.txt "$venv/installed.txt"; then
  python3 -m venv "$venv"
  "$venv/bin/pip" install --quiet --disable-pip-version-check -r tools/docs-site/requirements.txt
  cp tools/docs-site/requirements.txt "$venv/installed.txt"
fi
export NO_MKDOCS_2_WARNING=1
case "${1:-}" in
  "") ;;
  serve) exec "$venv/bin/mkdocs" serve --strict ;;
  offline) DOCS_OFFLINE=true exec "$venv/bin/mkdocs" build --strict ;;
  outside) exec "$venv/bin/python" tools/docs-site/check.py --outside ;;
  *) echo "Unknown: $1 (serve, offline or outside)" >&2; exit 2 ;;
esac
# Both run before it stops, so that one try shows everything there is to put right.
result=0
"$venv/bin/mkdocs" build --strict || result=1
"$venv/bin/python" tools/docs-site/check.py --built site || result=1
exit $result

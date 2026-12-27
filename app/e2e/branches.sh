#!/bin/bash
# Merges the branches named in branches.txt into this checkout, to test work together that has no merged home yet.
# It changes only the copy on the machine that runs the tests. branches.txt is empty once those branches are merged.
set -euo pipefail
cd "$(dirname "$0")/../.."
git config user.name "iPhone tests"
git config user.email "tests@localhost"
while read -r branch _; do
	case "$branch" in "" | "#"*) continue ;; esac
	git fetch --quiet origin "$branch"
	git merge --quiet --no-edit FETCH_HEAD
	echo "$branch: $(git log -1 --format='%h %s' FETCH_HEAD)"
done < app/e2e/branches.txt

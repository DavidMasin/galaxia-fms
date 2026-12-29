# Writes COMMITS.txt: which version of each pull request the combined branch has.
cd "$(dirname "$0")/../.."
{ echo; echo "Main $(git rev-parse --short=8 origin/main) (Galaxia 1.2.0) with these pull requests, all still open and not merged:"
for x in 208:vgsk4e 211:61pf8k 209:ubq53c 210:nrq91e 207:f9optb 0:8v2by6; do
r=origin/claude/project-thread-${x#*:}; git fetch -q origin claude/project-thread-${x#*:}:refs/remotes/$r; m=$(git merge-base HEAD $r); n=""; [ "$m" = "$(git rev-parse $r)" ] || n=" (newer commits left out)"
if [ ${x%%:*} = 0 ]; then t="Programming tools for the iPhone app, no pull request yet"; else t="${x%%:*}: $(gh api repos/DavidMasin/galaxia-fms/pulls/${x%%:*} --jq .title)"; fi
echo "- $t, $(git rev-parse --short=8 $m)$n"; done; } | tee tools/try/COMMITS.txt

#!/bin/bash
# What a pull request may add (ci.yml, "Pull request rules"). It looks at every commit, not
# only at the result: a file added in one commit and removed in the next stays in the history
# after a merge.
# Usage: pr_rules.sh <base commit> <head commit> [base branch]
# PR_OUTSIDE=true (a pull request from a fork) also asks for the contributor's own name on
# every commit; PR_AUTHOR is their GitHub login, for the message.
set -euo pipefail
base="$1"; head="$2"; into="${3:-dev}"
max_bytes=1048576
bad=0
err() { echo "::error::$*"; bad=1; }

data='\.(pk2|gr2|ddj|bms|bsr|bmt|ban|bsk|efp|cpd|dof|nvm|o2|2dt|ifo|mfo|dds|ogg|wav|mp3)$'
built='\.(exe|dll|so|dylib|pck|zip|7z|rar|gz|dump|bak|mdf|ldf)$'
images='\.(png|webp|jpe?g|ico|icns)$'

git rev-list "$base..$head" > /dev/null
while IFS= read -r c; do
  while IFS=$'\t' read -r added _ f; do
    [ -n "$f" ] || continue
    s="$(git rev-parse --short "$c")"
    if grep -qiE "$data" <<< "$f"; then err "$s adds game data: $f"; continue; fi
    if grep -qiE "$built" <<< "$f"; then err "$s adds a built file or an archive: $f"; continue; fi
    if [ "$added" = "-" ]; then
      if grep -qiE "$images" <<< "$f"; then
        echo "::warning::$s adds or changes a picture; is it your own work? $f"
      else
        err "$s adds a binary file: $f"; continue
      fi
    fi
    if ! git cat-file -e "$base:$f" 2>/dev/null; then
      n="$(git cat-file -s "$c:$f")"
      [ "$n" -le "$max_bytes" ] || err "$s adds a file of $n bytes (limit $max_bytes): $f"
    fi
  done < <(git -c core.quotePath=false diff-tree -r -m --root --no-commit-id --no-renames --numstat --diff-filter=AM "$c" | sort -u)
done < <(git rev-list --no-merges "$base..$head")

# The history has to show who wrote the work: GitHub credits a commit to its author's email,
# not to whoever opened the pull request (CONTRIBUTING.md, "Your name on your work").
if [ "${PR_OUTSIDE:-false}" = true ]; then
  while IFS=$'\t' read -r s name email; do
    who="$(tr '[:upper:]' '[:lower:]' <<< "$name $email")"
    case "$who" in
      truesro\ * | opensro\ * | *@opensro.org | *@truesro.com | *@truesro.org | *'[bot]'*)
        err "$s has \"$name <$email>\" as its author, not ${PR_AUTHOR:-you}. Commit under your own name; CONTRIBUTING.md, \"Your name on your work\", has the commands" ;;
    esac
  done < <(git log --no-merges --format='%h%x09%an%x09%ae' "$base..$head")
fi

# Conflict markers left in, on the lines this pull request adds.
marks="$(git diff "$base...$head" | grep -nE '^\+(<<<<<<< |>>>>>>> )' || true)"
[ -z "$marks" ] || err "conflict markers were left in: $(head -3 <<< "$marks" | tr '\n' ' ')"

# Every release writes these, so a pull request that touches them soon conflicts with dev,
# and GitHub runs no checks on a pull request with conflicts.
if [ "$into" = dev ]; then
  while IFS= read -r f; do
    case "$f" in
      docs/WORLD_ISSUES.md | docs/release_notes/* | FEATURES.md | docs/FEATURES.md)
        echo "::warning::$f is written at each release and will soon conflict; put the note in the pull request's description instead" ;;
    esac
  done < <(git diff --name-only "$base...$head")
fi

[ "$bad" = 0 ] && echo "pull request rules: ok"
exit "$bad"

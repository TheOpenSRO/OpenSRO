#!/bin/bash
# Puts oBot's own programs, the desktop app (obot-gui) and the command-line bot (obot), into
# the release zips, beside the bot that runs inside the game (round 1331, the user's wish).
#   client/tools/get_obot.sh fetch                          # the pinned release, checked, into $OBOT_DIR
#   client/tools/get_obot.sh put windows|linux|macos <folder>
#   client/tools/get_obot.sh pin v1.2.3                     # another release: writes the pin
# They are the packages of oBot's own release, https://github.com/TrueSRO/oBot, the one
# native/obot.pin names: `version`, `list` (the SHA3-384 of its SHA3-384SUMS) and `commit`, which
# build_obot.sh makes the library in the game from. So both are always the same oBot. `pin`
# writes all three, for a list signed by a key in client/update_keys; it needs gpg, a build does
# not. On macOS they are in a folder of their own, oBot/, as the launcher is.
set -euo pipefail
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"; root="$here/../.."
dir="${OBOT_DIR:-$root/native/target/obot-release}"
pin="$root/native/obot.pin"
[ "${1:-}" != pin ] || sed -i -E "s/^version = .*/version = ${2:?the release, as v1.2.3}/" "$pin"
version="$(sed -n 's/^version *= *\(v[0-9][0-9.]*\)$/\1/p' "$pin")"
list="$(sed -n 's/^list *= *\([0-9a-f]\{96\}\)$/\1/p' "$pin")"
[ -n "$version" ] || { echo "native/obot.pin names no version" >&2; exit 2; }
repo="$(sed -n 's/^repository *= *\(https:[^ ]*\)\.git$/\1/p' "$pin")"
url="${OBOT_URL:-$repo/releases/download/$version}"
windows="obot-$version-x86_64-pc-windows-msvc.zip"
linux="obot-$version-x86_64-unknown-linux-gnu.tar.gz"
macos="obot-$version-aarch64-apple-darwin.tar.gz"

sum() {
  if command -v openssl > /dev/null; then openssl dgst -sha3-384 -r "$1" | cut -d' ' -f1
  else python3 -I -c 'import hashlib, sys; print(hashlib.sha3_384(open(sys.argv[1], "rb").read()).hexdigest())' "$1"; fi
}

check() {
  [ "$(sum "$dir/SHA3-384SUMS")" = "$list" ] || { echo "oBot's list of files is not the one native/obot.pin names" >&2; exit 1; }
  [ "$(head -1 "$dir/SHA3-384SUMS")" = "# release: $version" ] || { echo "the list is not of $version" >&2; exit 1; }
  local name want
  for name in "$windows" "$linux" "$macos"; do
    want="$(awk -v n="$name" '$2 == n { print $1 }' "$dir/SHA3-384SUMS")"
    [ -n "$want" ] && [ "$(sum "$dir/$name")" = "$want" ] \
      || { echo "$name is not what the signed list says" >&2; exit 1; }
  done
}

case "${1:-}" in
  pin)
    mkdir -p "$dir"
    for name in SHA3-384SUMS SHA3-384SUMS.asc; do curl -fsSL --retry 3 -o "$dir/$name" "$url/$name"; done
    ring="$(mktemp -d)"; trap 'rm -rf "$ring"' EXIT
    gpg --homedir "$ring" --batch --quiet --import "$root"/client/update_keys/*.asc
    gpg --homedir "$ring" --batch --quiet --trust-model always --verify "$dir/SHA3-384SUMS.asc" "$dir/SHA3-384SUMS" \
      || { echo "oBot's list of files is not signed by a key of ours" >&2; exit 1; }
    commit="$(git ls-remote "$repo.git" "refs/tags/$version^{}" | cut -f1)"
    [[ "$commit" =~ ^[0-9a-f]{40}$ ]] || { echo "$repo has no signed tag $version" >&2; exit 1; }
    sed -i -E "s/^list = .*/list = $(sum "$dir/SHA3-384SUMS")/; s/^commit = .*/commit = $commit/" "$pin"
    grep -E '^[a-z]+ = ' "$pin" ;;
  fetch)
    mkdir -p "$dir"
    for name in SHA3-384SUMS "$windows" "$linux" "$macos"; do curl -fsSL --retry 3 -o "$dir/$name" "$url/$name"; done
    check; echo "oBot $version is in $dir" ;;
  put)
    kind="${2:?windows, linux or macos}"; to="${3:?the folder}"; ext=""
    case "$kind" in
      windows) from="$windows"; ext=.exe; out="$to" ;;
      linux) from="$linux"; out="$to" ;;
      macos) from="$macos"; out="$to/oBot" ;;
      *) echo "no system $kind" >&2; exit 2 ;;
    esac
    [ -d "$to" ] || { echo "there is no folder $to" >&2; exit 1; }
    check
    tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT
    case "$from" in *.zip) unzip -q "$dir/$from" -d "$tmp" ;; *) tar xzf "$dir/$from" -C "$tmp" ;; esac
    package="$tmp/${from%.zip}"; package="${package%.tar.gz}"
    mkdir -p "$out"
    for name in "obot$ext" "obot-gui$ext"; do cp "$package/$name" "$out/$name"; chmod 755 "$out/$name"; done
    # What they are made of, with the licence texts, at the end of the game's own notices.
    notices="$to/THIRD_PARTY_NOTICES.txt"
    if ! grep -qs "^OBOT'S PROGRAMS\$" "$notices"; then
      { printf "\n\n================================================================\nOBOT'S PROGRAMS\n\nobot%s and obot-gui%s are oBot %s, MIT,\n%s. Its own notices follow.\n\n" "$ext" "$ext" "$version" "$repo"
        cat "$package/THIRD_PARTY_NOTICES.txt"; } >> "$notices"
    fi ;;
  *) sed -n '2,7p' "$0"; exit 2 ;;
esac

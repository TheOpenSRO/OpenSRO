#!/bin/bash
# Puts the launcher (OpenLauncher, another repository: https://github.com/TrueSRO/OpenLauncher)
# beside an exported game, for the release zips (round 1326, OURS).
#   client/tools/get_launcher.sh fetch                      # the pinned release, checked, into $LAUNCHER_DIR
#   client/tools/get_launcher.sh put windows|linux|macos <folder> [TrueSRO|OpenSRO] [version]
#   client/tools/get_launcher.sh pin v1.2.3                 # another release: writes the pin
# The release is the one native/openlauncher.pin names, with the SHA3-384 of its list of
# hashes: no other list is taken, and every file must be as the list says. `pin` writes that
# down only for a list signed by a key in client/update_keys; it needs gpg, a build does not.
# The launcher that comes with the game has no server's address in it: it starts the game
# and hands over the options and the language. A server's own launcher is built in
# OpenFilter, from the same programs.
# On macOS it is in a folder of its own, Launcher/: the updater of every client so far takes
# an update only when there is exactly one .app beside the notices (AutoUpdater.staged_app).
set -euo pipefail
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"; root="$here/../.."
dir="${LAUNCHER_DIR:-$root/native/target/openlauncher}"
pin="$root/native/openlauncher.pin"
[ "${1:-}" != pin ] || sed -i -E "s/^version = .*/version = ${2:?the release, as v1.2.3}/" "$pin"
version="$(sed -n 's/^version *= *\(v[0-9][0-9.]*\)$/\1/p' "$pin")"
list="$(sed -n 's/^list *= *\([0-9a-f]\{96\}\)$/\1/p' "$pin")"
[ -n "$version" ] || { echo "native/openlauncher.pin names no version" >&2; exit 2; }
url="${LAUNCHER_URL:-https://github.com/TrueSRO/OpenLauncher/releases/download/$version}"
tool=openlauncher-tool-linux-x86_64

sum() {
  if command -v openssl > /dev/null; then openssl dgst -sha3-384 -r "$1" | cut -d' ' -f1
  else python3 -I -c 'import hashlib, sys; print(hashlib.sha3_384(open(sys.argv[1], "rb").read()).hexdigest())' "$1"; fi
}

signed() {
  local ring; ring="$(mktemp -d)"
  gpg --homedir "$ring" --batch --quiet --import "$root"/client/update_keys/*.asc
  gpg --homedir "$ring" --batch --quiet --trust-model always --verify "$dir/SHA3-384SUMS.asc" "$dir/SHA3-384SUMS" \
    || { rm -rf "$ring"; echo "the launcher's list of files is not signed by a key of ours" >&2; exit 1; }
  rm -rf "$ring"
}

check() {
  [ "$(sum "$dir/SHA3-384SUMS")" = "$list" ] || { echo "the launcher's list of files is not the one native/openlauncher.pin names" >&2; exit 1; }
  [ "$(head -1 "$dir/SHA3-384SUMS")" = "# release: $version" ] || { echo "the list is not of $version" >&2; exit 1; }
  local name want
  for name in "$tool" openlauncher-windows-x86_64.exe openlauncher-linux-x86_64 openlauncher-macos-universal THIRD_PARTY_NOTICES.txt; do
    want="$(awk -v n="$name" '$2 == n { print $1 }' "$dir/SHA3-384SUMS")"
    [ -n "$want" ] && [ "$(sum "$dir/$name")" = "$want" ] \
      || { echo "$name is not what the signed list says" >&2; exit 1; }
  done
}

case "${1:-}" in
  pin)
    mkdir -p "$dir"
    for name in SHA3-384SUMS SHA3-384SUMS.asc; do curl -fsSL --retry 3 -o "$dir/$name" "$url/$name"; done
    signed; sed -i -E "s/^list = .*/list = $(sum "$dir/SHA3-384SUMS")/" "$pin"; cat "$pin" ;;
  fetch)
    mkdir -p "$dir"
    for name in SHA3-384SUMS "$tool" openlauncher-windows-x86_64.exe openlauncher-linux-x86_64 openlauncher-macos-universal THIRD_PARTY_NOTICES.txt; do
      curl -fsSL --retry 3 -o "$dir/$name" "$url/$name"
    done
    check; chmod +x "$dir/$tool"; echo "OpenLauncher $version is in $dir" ;;
  put)
    kind="${2:?windows, linux or macos}"; to="${3:?the folder}"; name="${4:-TrueSRO}"; shown="${5:-${GITHUB_REF_NAME:-}}"
    [[ "$shown" =~ ^v?[0-9]+\.[0-9]+\.[0-9]+$ ]] || shown=""
    case "$kind" in
      windows) game="$name.exe"; from=openlauncher-windows-x86_64.exe; out="$to/$name Launcher.exe" ;;
      linux) game="$name.x86_64"; from=openlauncher-linux-x86_64; out="$to/$name Launcher" ;;
      macos) game="$name.app/Contents/MacOS/$name"; from=openlauncher-macos-universal; out="$to/Launcher/$name Launcher.app"; mkdir -p "$to/Launcher" ;;
      *) echo "no system $kind" >&2; exit 2 ;;
    esac
    [ -f "$to/$game" ] || { echo "$to has no $game for the launcher to start" >&2; exit 1; }
    check
    settings="$(mktemp)"
    printf '{"name":"%s","game":"%s","version":"%s"}' "$name" "$game" "${shown#v}" > "$settings"
    "$dir/$tool" build --launcher "$dir/$from" --config "$settings" --icon "$here/../icon.png" --out "$out"
    rm -f "$settings"
    [ "$kind" != linux ] || chmod +x "$out"
    # What it is made of, with the licence texts, at the end of the game's own notices.
    notices="$to/THIRD_PARTY_NOTICES.txt"
    if ! grep -qs '^THE LAUNCHER$' "$notices"; then
      { printf '\n\n================================================================\nTHE LAUNCHER\n\n%s is OpenLauncher %s, MIT,\nhttps://github.com/TrueSRO/OpenLauncher. Its own notices follow.\n\n' "${out#"$to"/}" "$version"
        cat "$dir/THIRD_PARTY_NOTICES.txt"; } >> "$notices"
    fi ;;
  *) sed -n '2,7p' "$0"; exit 2 ;;
esac

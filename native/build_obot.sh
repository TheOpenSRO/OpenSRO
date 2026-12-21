#!/bin/bash
# Builds the built-in bot's library, oBot's crate obot-godot, at the commit native/obot.pin
# names, and puts it where the client looks for it (client/native_bin/, git-ignored). Round
# 915, OURS; native/README.md, "The built-in bot's library". The model is native/build.sh.
#   native/build_obot.sh                # linux.x86_64, the host's own linker -> libobot_godot.so
#   native/build_obot.sh linux-release  # the release .so: linked by zig (cargo-zigbuild) against
#                                       # glibc $GLIBC_FLOOR (2.28, the native readers' floor)
#   native/build_obot.sh windows        # x86_64-pc-windows-gnu (mingw-w64) -> obot_godot.dll
#   native/build_obot.sh macos          # macOS universal (arm64 + x86_64), zig -> libobot_godot.dylib
#   native/build_obot.sh fetch          # only the checkout at the pin, checked (for the notices)
#
# oBot is another repository and none of its source is kept here. The checkout is
# $OBOT_SRC (native/target/obot, under the git-ignored native/target/): a shallow fetch of the
# one pinned commit. The build stops unless
#   - what is checked out is exactly the pinned commit, with no file changed;
#   - the library's interface number there (`pub const API`, crates/obot-godot/src/lib.rs),
#     the pin's `api` and the client's OBotLibrary.API are one number.
# The toolchain is $RUST_TOOLCHAIN (1.98.1, release.yml's and ci.yml's), whatever oBot's own
# rust-toolchain.toml asks for beyond it (its clippy, rustfmt and wasm target are not needed
# to build the library and are not installed).
set -euo pipefail
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
out="$here/../client/native_bin"
pin="$here/obot.pin"
src="${OBOT_SRC:-$here/target/obot}"
cargo="${CARGO:-cargo}"
command -v "$cargo" >/dev/null || cargo="$HOME/.cargo/bin/cargo"
export RUSTUP_TOOLCHAIN="${RUST_TOOLCHAIN:-1.98.1}"

pin_value() {  # $1: name. The value of `name = value` in the pin, or nothing.
  sed -n "s/^$1[[:space:]]*=[[:space:]]*\([^[:space:]#]*\).*/\1/p" "$pin" | head -1
}
repo="$(pin_value repository)"
commit="$(pin_value commit)"
api="$(pin_value api)"
case "$repo" in https://*) ;; *) echo "build_obot.sh: $pin names no https repository" >&2; exit 1 ;; esac
if ! grep -qxE '[0-9a-f]{40}' <<< "$commit"; then
  echo "build_obot.sh: $pin's commit is not forty hexadecimal digits: '$commit'" >&2; exit 1
fi
if ! grep -qxE '[0-9]+' <<< "$api"; then
  echo "build_obot.sh: $pin's api is not a number: '$api'" >&2; exit 1
fi

fetch() {
  mkdir -p "$src"
  [ -d "$src/.git" ] || git init -q "$src"
  if [ "$(git -C "$src" rev-parse -q --verify 'HEAD^{commit}' 2>/dev/null || true)" != "$commit" ]; then
    git -C "$src" remote remove origin 2>/dev/null || true
    git -C "$src" remote add origin "$repo"
    # The one commit, by its full name: no branch is trusted to still point at it, and it need
    # not be on the default branch. The server gives a commit only while some branch or tag
    # of the repository still reaches it; one that none does (a branch rewritten or deleted
    # after the pin was made) is refused, and the build stops here: move the pin.
    if ! git -C "$src" -c protocol.version=2 fetch -q --depth 1 --no-tags origin "$commit"; then
      echo "build_obot.sh: $repo did not give commit $commit." \
        "Either the network failed, or no branch or tag there reaches the pin any more:" \
        "then native/obot.pin must name a commit that one does." >&2
      exit 1
    fi
    git -C "$src" -c advice.detachedHead=false checkout -q -f --detach FETCH_HEAD
  fi
  local got dirty
  got="$(git -C "$src" rev-parse HEAD)"
  if [ "$got" != "$commit" ]; then
    echo "build_obot.sh: $src is at $got, the pin is $commit" >&2; exit 1
  fi
  # Tracked files changed, or files neither tracked nor ignored (the build's own target/ is
  # ignored by oBot's .gitignore): not the pinned source any more.
  dirty="$(git -C "$src" status --porcelain)"
  if [ -n "$dirty" ]; then
    echo "build_obot.sh: $src is not the pinned commit's tree:" >&2
    echo "$dirty" >&2
    exit 1
  fi
  local lib_api client_api
  lib_api="$(sed -n 's/^pub const API: *[a-z0-9]* *= *\([0-9]*\);.*/\1/p' "$src/crates/obot-godot/src/lib.rs" | head -1)"
  client_api="$(sed -n 's/^const API *:= *\([0-9]*\).*/\1/p' "$here/../client/scripts/bot/obot_library.gd" | head -1)"
  if [ -z "$lib_api" ] || [ "$lib_api" != "$api" ] || [ "$client_api" != "$api" ]; then
    echo "build_obot.sh: the interface numbers differ: oBot at the pin '${lib_api}'," \
      "native/obot.pin '$api', OBotLibrary.API '${client_api}'" >&2
    exit 1
  fi
  echo "oBot $commit (interface $api) in $src"
}

kind="${1:-linux}"
case "$kind" in
  fetch|linux|linux-release|windows|macos) ;;
  *) echo "usage: $0 [linux|linux-release|windows|macos|fetch]" >&2; exit 2 ;;
esac
fetch
[ "$kind" = fetch ] && exit 0
mkdir -p "$out"
manifest="$src/Cargo.toml"
case "$kind" in
  linux)
    "$cargo" build --release --locked --manifest-path "$manifest" -p obot-godot
    cp "$src/target/release/libobot_godot.so" "$out/" ;;
  linux-release)
    floor="${GLIBC_FLOOR:-2.28}"
    "$cargo" zigbuild --release --locked --manifest-path "$manifest" -p obot-godot --target "x86_64-unknown-linux-gnu.$floor"
    cp "$src/target/x86_64-unknown-linux-gnu/release/libobot_godot.so" "$out/" ;;
  windows)
    "$cargo" build --release --locked --manifest-path "$manifest" -p obot-godot --target x86_64-pc-windows-gnu
    cp "$src/target/x86_64-pc-windows-gnu/release/obot_godot.dll" "$out/" ;;
  macos)
    # One universal library (arm64 + x86_64), linked by zig, as native/build.sh macos.
    "$cargo" zigbuild --release --locked --manifest-path "$manifest" -p obot-godot --target universal2-apple-darwin
    cp "$src/target/universal2-apple-darwin/release/libobot_godot.dylib" "$out/" ;;
esac
ls -la "$out"

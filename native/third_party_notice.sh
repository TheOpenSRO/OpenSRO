#!/bin/bash
# Writes THIRD_PARTY_NOTICES.txt for a release zip (round 668): the crates built into the
# native readers' library, their licences, and where each one's exact source lives. The
# godot-rust crates are MPL-2.0, whose section 3.2(a) asks that recipients of an
# executable be told how to obtain the source; crates.io keeps every published version.
#   native/third_party_notice.sh x86_64-pc-windows-gnu   [godot_licenses.txt] > THIRD_PARTY_NOTICES.txt
#   native/third_party_notice.sh x86_64-unknown-linux-gnu [godot_licenses.txt] > THIRD_PARTY_NOTICES.txt
#   native/third_party_notice.sh aarch64-apple-darwin     [godot_licenses.txt] > THIRD_PARTY_NOTICES.txt
# Generated from Cargo.lock through `cargo tree`, so it cannot drift from what was built.
# Then the full licence texts (round 668's review, L9):
# - every crate's, through cargo-about (pinned 0.9.2, native/ci_toolchain.sh; native/about.toml);
# - the Rust standard library's (native/licenses/, the Rust project's own files);
# - Godot Engine's own licence and its third-party notices, when the file
#   client/tools/print_godot_licenses.gd wrote is given.
# Round 915: when the built-in bot's library is being shipped (its file for this target is in
# client/native_bin/, where native/build_obot.sh puts it; OBOT_NOTICE=1 / 0 says so outright),
# a second part names oBot itself -- its repository, the pinned commit of native/obot.pin, its
# MIT licence -- and lists the crates built into that library with their texts, the same way,
# from oBot's own Cargo.lock at the pin and for its crate obot-godot's dependency tree only.
set -euo pipefail
target="${1:?target triple}"
godot_licenses="${2:-}"
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cargo="${CARGO:-cargo}"
command -v "$cargo" >/dev/null || cargo="$HOME/.cargo/bin/cargo"

case "$target" in
  *windows*) lib="opensro_native.dll"; obot_lib="obot_godot.dll" ;;
  *apple*) lib="libopensro_native.dylib"; obot_lib="libobot_godot.dylib"; where="inside OpenSRO.app (Contents/Frameworks)" ;;
  *) lib="libopensro_native.so"; obot_lib="libobot_godot.so" ;;
esac
[ -n "${where:-}" ] || where="next to the game's executable"
obot="${OBOT_NOTICE:-}"
if [ -z "$obot" ]; then
  obot=0
  [ -f "$here/../client/native_bin/$obot_lib" ] && obot=1
fi

# name vX.Y.Z[ (proc-macro)]|licence|repository, once each. Normal and build edges: the
# build-time crates (code generators, proc-macros) shape the library's code too.
rows=$("$cargo" tree --locked --manifest-path "$here/Cargo.toml" -e normal,build \
  --target "$target" --prefix none --format '{p}|{l}|{r}' | sed 's/ (\*)$//' | sort -u)

cat <<EOF
THIRD-PARTY NOTICES

$lib, $where, is OpenSRO's native asset reader (the source is
the OpenSRO repository's native/ folder, MIT licence). It is built from the Rust crates
below. Each line gives the crate, its licence, and where its exact source can be
downloaded; https://crates.io/crates/<name>/<version> shows the same.

The godot-rust crates (godot, godot-core, godot-ffi, godot-cell, godot-macros,
godot-bindings, godot-codegen, gdextension-api) are licensed under the Mozilla Public
License 2.0 (https://mozilla.org/MPL/2.0/). Their source code form is available at the
crates.io links below and at https://github.com/godot-rust/gdext. They are used
unmodified.

Licence texts: MIT https://opensource.org/license/mit ; Apache-2.0
https://www.apache.org/licenses/LICENSE-2.0 ; MPL-2.0 https://mozilla.org/MPL/2.0/ ;
Unicode-3.0 https://www.unicode.org/license.txt

Crates ($target):
EOF
while IFS='|' read -r pkg licence repo; do
  name="${pkg%% *}"
  rest="${pkg#* v}"
  version="${rest%% *}"
  note=""
  case "$pkg" in *"(proc-macro)"*) note=" (build time only)" ;; esac
  if [ "$name" = opensro_native ]; then
    echo "  opensro_native $version  $licence  (this project, native/)"
    continue
  fi
  echo "  $name $version  $licence$note"
  echo "      source: https://crates.io/api/v1/crates/$name/$version/download${repo:+  (repository $repo)}"
done <<< "$rows"

cat <<EOF

The Rust standard library is linked in as well (MIT OR Apache-2.0,
https://github.com/rust-lang/rust). Its texts follow the crates' below.
EOF
case "$target" in
  *windows-gnu*) cat <<'EOF'
The Windows build links the mingw-w64 runtime's startup objects and libgcc's support
routines statically (mingw-w64: ZPL-2.1 and other permissive licences,
https://www.mingw-w64.org ; libgcc: GPL-3.0 with the GCC Runtime Library Exception,
https://gcc.gnu.org/onlinedocs/libstdc++/manual/license.html).
EOF
  ;;
esac

# The full texts. cargo-about picks one licence of an "A OR B" choice (MIT here).
about="${CARGO_ABOUT:-cargo-about}"
command -v "$about" >/dev/null || about="$HOME/.cargo/bin/cargo-about"
printf '\n\nFULL LICENCE TEXTS OF THE CRATES (%s)\n' "$target"
(cd "$here" && "$about" generate --locked --target "$target" about.hbs 2>/dev/null) \
  || { echo "third_party_notice.sh: cargo-about failed" >&2; exit 1; }

# The built-in bot's library (round 915). oBot is another repository: its checkout at the pin
# is build_obot.sh's (which fetches it when it is not there, and refuses one that is not the
# pinned commit's own tree).
if [ "$obot" = 1 ]; then
  obot_src="${OBOT_SRC:-$here/target/obot}"
  "$here/build_obot.sh" fetch >&2
  pin_value() { sed -n "s/^$1[[:space:]]*=[[:space:]]*\([^[:space:]#]*\).*/\1/p" "$here/obot.pin" | head -1; }
  obot_repo="$(pin_value repository)"; obot_repo="${obot_repo%.git}"
  obot_commit="$(pin_value commit)"
  # The pinned toolchain, whatever oBot's rust-toolchain.toml adds to it (build_obot.sh).
  export RUSTUP_TOOLCHAIN="${RUST_TOOLCHAIN:-1.98.1}"
  obot_rows=$("$cargo" tree --locked --manifest-path "$obot_src/Cargo.toml" -p obot-godot -e normal,build \
    --target "$target" --prefix none --format '{p}|{l}|{r}' | sed 's/ (\*)$//' | sort -u)
  printf '\n\n================================================================================\n'
  cat <<EOF
THE BUILT-IN BOT'S LIBRARY

$obot_lib, $where, is oBot, the bot the game can run by itself
(the System menu's Bot row). oBot is a project of its own, under the MIT licence:

  repository  $obot_repo
  commit      $obot_commit
  built       its crate obot-godot (crates/obot-godot) with the oBot crates it uses

The game runs without the file: with $obot_lib taken away there is no Bot row and
nothing else changes.

oBot's licence:

EOF
  cat "$obot_src/LICENSE"
  cat <<EOF

oBot's library is built from the Rust crates below, listed as the native asset reader's
are above. The godot-rust crates in it are the same ones, under the Mozilla Public License
2.0, unmodified, their source at the crates.io links below and at
https://github.com/godot-rust/gdext. The Rust standard library is linked into this library
as well; its texts are below.

Crates of oBot's library ($target):
EOF
  while IFS='|' read -r pkg licence repo; do
    name="${pkg%% *}"
    rest="${pkg#* v}"
    version="${rest%% *}"
    note=""
    case "$pkg" in *"(proc-macro)"*) note=" (build time only)" ;; esac
    case "$pkg" in
      "opensro_native "*"("*)
        # oBot reads the game files with this project's own readers, at a revision it names.
        rev="$(sed -n 's/.*[?&]rev=\([0-9a-f]*\).*/\1/p' <<< "$pkg")"
        echo "  opensro_native $version  $licence  (this project, native/${rev:+, at revision $rev})"
        continue ;;
      *"($obot_src/"*)
        crate_dir="${pkg##*"($obot_src/"}"
        echo "  $name $version  $licence  (oBot, ${crate_dir%)})"
        continue ;;
      *"(http"*|*"(git"*|*"(/"*)
        # Neither crates.io, nor oBot's own, nor ours: say where it is from as cargo says it.
        echo "  $name $version  $licence$note"
        echo "      source: ${pkg#* (}" | sed 's/)$//'
        continue ;;
    esac
    echo "  $name $version  $licence$note"
    echo "      source: https://crates.io/api/v1/crates/$name/$version/download${repo:+  (repository $repo)}"
  done <<< "$obot_rows"
  case "$target" in
    *windows-gnu*) cat <<'EOF'

The Windows build of this library links the mingw-w64 runtime's startup objects and
libgcc's support routines statically too, as said above.
EOF
    ;;
  esac
  printf "\n\nFULL LICENCE TEXTS OF THE CRATES OF OBOT'S LIBRARY (%s)\n" "$target"
  # -m: obot-godot's own manifest, so only that crate's tree is read, not the workspace's
  # other programs. The accepted licences are the native readers' (about.toml): a crate under
  # any other stops the release here.
  (cd "$obot_src" && "$about" generate --locked -c "$here/about.toml" -m crates/obot-godot/Cargo.toml \
      --target "$target" "$here/about.hbs" 2>/dev/null) \
    || { echo "third_party_notice.sh: cargo-about failed on oBot (a licence outside native/about.toml's accepted list?)" >&2; exit 1; }
fi

printf '\n\n================================================================================\n'
printf 'THE RUST STANDARD LIBRARY (rust-lang/rust %s)\n' "${RUST_TOOLCHAIN:-1.98.1}"
for f in rust-COPYRIGHT rust-LICENSE-MIT rust-LICENSE-APACHE; do
  printf -- '--------------------------------------------------------------------------------\n%s\n\n' "${f#rust-}"
  cat "$here/licenses/$f"
done

if [ -n "$godot_licenses" ]; then
  printf '\n\n================================================================================\n'
  printf 'OpenSRO.exe / OpenSRO.x86_64 is the Godot Engine export template:\n\n'
  cat "$godot_licenses"
fi


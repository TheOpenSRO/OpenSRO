#!/bin/bash
# Checks a built native-readers library before it ships (round 668; native/README.md, "CI").
#   client/tools/check_native_library.sh <opensro_native.dll> windows
#   client/tools/check_native_library.sh <libopensro_native.so> linux
#   client/tools/check_native_library.sh <obot_godot.dll> windows obot_godot_init
#   client/tools/check_native_library.sh <libopensro_native.dylib> macos
#
# The third argument is the entry symbol the library must export (round 915): by default
# gdext_rust_init, the native readers'; obot_godot_init for the built-in bot's library
# (client/scripts/bot/obot_godot.gdextension.cfg names it). Everything else is asked of
# every library alike.
#
# windows: the DLL must stand alone. Every DLL it imports must be a Windows system DLL --
#   no MinGW runtime (libgcc_s_seh-1.dll, libwinpthread-1.dll, libstdc++-6.dll) and nothing
#   else a player would have to install. It must export gdext_rust_init (the entry symbol
#   client/opensro_native.gdextension names) and carry no debug sections or COFF symbols.
# linux: the .so must export gdext_rust_init, need only base system libraries, ask for no
#   glibc symbol newer than $GLIBC_FLOOR (default 2.28: Godot 4.2.2's own Linux binary
#   needs GLIBC_2.28 at most, MEASURED round 668; 4.7.2's binary and templates too, MEASURED
#   round 754; 4.8's binary and Linux template need GLIBC_2.34, MEASURED round 888, so the
#   library's floor sits below the engine's and is kept), and be stripped.
# macos: read without Apple's tools (the runners are Linux), so less is asked. The file must
#   be a 64-bit Mach-O dynamic library for arm64 (Apple silicon), name the entry symbol, and
#   name no library outside macOS itself (/usr/lib, /System/Library) but its own. Whether it
#   is stripped is not checked.
# Prints the imports and the size, and exits 1 on any failure.
set -euo pipefail
lib="${1:?library path}"
kind="${2:?windows|linux|macos}"
entry="${3:-gdext_rust_init}"
# A C identifier and nothing else: it goes into a pattern below.
if ! grep -qxE '[A-Za-z_][A-Za-z0-9_]*' <<< "$entry"; then
  echo "usage: $0 <library> windows|linux|macos [entry symbol]" >&2; exit 2
fi
[ -f "$lib" ] || { echo "FAIL $lib does not exist"; exit 1; }
fail=0
bad() { echo "FAIL $*"; fail=1; }

size=$(stat -c %s "$lib")
echo "$lib: $size bytes ($(awk -v s="$size" 'BEGIN{printf "%.2f MiB", s/1048576}'))"

case "$kind" in
  windows)
    od=x86_64-w64-mingw32-objdump
    command -v "$od" >/dev/null || od=objdump
    # Read into variables, then grep: `objdump | grep -q` under pipefail fails on SIGPIPE.
    pe=$("$od" -p "$lib")
    imports=$(sed -n 's/^\s*DLL Name: //p' <<< "$pe")
    echo "imports: $(echo "$imports" | tr '\n' ' ')"
    [ -n "$imports" ] || bad "no import table read from $lib"
    # Windows system DLLs: the ones rustc's std and the windows-gnu target link against,
    # plus the API-set forwarders (api-ms-win-*), which resolve inside Windows itself.
    while read -r dll; do
      [ -z "$dll" ] && continue
      case "${dll,,}" in
        kernel32.dll|ntdll.dll|msvcrt.dll|userenv.dll|ws2_32.dll|bcryptprimitives.dll|advapi32.dll|bcrypt.dll|user32.dll|shell32.dll|ole32.dll|api-ms-win-*.dll) ;;
        *) bad "imports $dll, which is not a Windows system DLL (link it statically)" ;;
      esac
    done <<< "$imports"
    # The export table's name column: "[   0] gdext_rust_init" (binutils 2.42) or
    # "[   0] +base[   1]  0000 gdext_rust_init" (binutils 2.44).
    grep -qE "^\s*\[ *[0-9]+\] (.*[^A-Za-z0-9_])?${entry}\$" <<< "$pe" || bad "does not export $entry"
    if grep -q '\.debug_' <<< "$("$od" -h "$lib")"; then bad "has debug sections (not stripped)"; fi
    nsyms=$(grep -c '^\[' <<< "$("$od" -t "$lib" 2>/dev/null)" || true)
    [ "$nsyms" -eq 0 ] || bad "carries $nsyms COFF symbols (not stripped)"
    ;;
  linux)
    needed=$(sed -n 's/^\s*NEEDED\s*//p' <<< "$(objdump -p "$lib")")
    echo "needs: $(echo "$needed" | tr '\n' ' ')"
    while read -r so; do
      [ -z "$so" ] && continue
      case "$so" in
        libc.so.6|libm.so.6|libgcc_s.so.1|libpthread.so.0|libdl.so.2|ld-linux-x86-64.so.2) ;;
        *) bad "needs $so, which is not part of a base Linux system" ;;
      esac
    done <<< "$needed"
    dyn=$(objdump -T "$lib")
    # A defined dynamic symbol: "<address> g    DF .text <size>  Base        <name>" (an
    # undefined one has *UND* for its section and exports nothing).
    grep -E "[^A-Za-z0-9_]${entry}\$" <<< "$dyn" | grep -qv '\*UND\*' || bad "does not export $entry"
    floor="${GLIBC_FLOOR:-2.28}"
    newest=$(grep -o 'GLIBC_[0-9.]*' <<< "$dyn" | sed 's/GLIBC_//' | sort -uV | tail -1)
    echo "newest glibc symbol: ${newest:-none} (floor $floor)"
    if [ -n "$newest" ] && [ "$(printf '%s\n%s\n' "$newest" "$floor" | sort -V | tail -1)" != "$floor" ]; then
      bad "needs GLIBC_$newest, above the floor $floor (build with native/build.sh linux-release)"
    fi
    if grep -qE '\.debug_|\.symtab' <<< "$(objdump -h "$lib")"; then bad "has debug sections or a symbol table (not stripped)"; fi
    ;;
  macos)
    # The Mach-O header: magic cf fa ed fe (64-bit, little-endian), CPU type 0c 00 00 01
    # (arm64), then the CPU subtype, then the file type, 6 for a dynamic library.
    head=$(od -An -tx1 -N16 "$lib" | tr -d ' \n')
    [ "${head:0:8}" = cffaedfe ] || bad "is not a 64-bit Mach-O file"
    [ "${head:8:8}" = 0c000001 ] || bad "is not built for arm64 (Apple silicon)"
    [ "${head:24:8}" = 06000000 ] || bad "is not a dynamic library"
    # Every library path the file names: macOS's own, or this file's own name (its id is
    # the path it was built at).
    named=$(LC_ALL=C grep -aoE '[@/][A-Za-z0-9_.+@/-]*\.dylib' "$lib" | sort -u || true)
    echo "names: $(echo "$named" | tr '\n' ' ')"
    while read -r path; do
      [ -z "$path" ] && continue
      case "$path" in
        /usr/lib/*|/System/Library/*) ;;
        */"$(basename "$lib")") ;;
        *) bad "names $path, which is not part of macOS" ;;
      esac
    done <<< "$named"
    # The symbol's name as Mach-O writes it (a leading underscore), between two NULs or not:
    # the name being there is what is read, not the export trie.
    LC_ALL=C grep -aq "_${entry}" "$lib" || bad "does not export $entry"
    ;;
  *) echo "usage: $0 <library> windows|linux|macos [entry symbol]" >&2; exit 2 ;;
esac

said="stands alone, exports $entry, stripped"
[ "$kind" = macos ] && said="is an arm64 Mach-O library, names $entry and only macOS's own libraries"
if [ "$fail" = 0 ]; then echo "ok  $lib ($kind) $said"; fi
exit "$fail"

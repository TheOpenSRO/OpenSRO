#!/bin/bash
# Runs every GDScript suite (client/scripts/**/*_test.gd) with the Godot on PATH,
# from client/. CI's two client jobs share it (ci.yml): "Validate client" with no
# native library present, "Native readers" with libopensro_native.so built and loaded.
# Discovered, not listed: a hand-kept list once drifted to 55 entries against 56 test files,
# so a test could be added and silently never run.
set -o pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."
godot="${GODOT_BIN:-godot}"
# Round 889: name the binary and its version once, so a log shows which Godot ran the suites
# (a stale one ran them for a whole round: docs/CI_RUNNERS.md).
echo "run_gd_tests: $godot = $(readlink -f "$(command -v "$godot")" 2>/dev/null || echo '?') ($("$godot" --headless --version 2>/dev/null | tail -n 1))"
# Round 1024: several at a time, with the same runner the render box uses
# (run_suites.sh: a suite fails on its exit code or on its own FAIL, Parse
# Error or SCRIPT ERROR lines, and only failures print). One at a time took
# 2,000 to 2,130 s a job on the 8-core runners (MEASURED).
jobs="${TEST_JOBS:-$(( $(nproc) > 3 ? $(nproc) - 2 : 1 ))}"
list="$(find scripts -name '*_test.gd' | sort)"
if [ -z "$list" ]; then
  echo "::error::no GDScript tests were discovered"
  exit 1
fi
echo "running $(echo "$list" | wc -l) suite(s), $jobs at a time"
if ! echo "$list" | bash tools/run_suites.sh "$PWD" "$godot" "$jobs" "${SUITE_TIMEOUT:-600}"; then
  echo "::error::GDScript tests failed (the FAILED lines above name them)"
  exit 1
fi

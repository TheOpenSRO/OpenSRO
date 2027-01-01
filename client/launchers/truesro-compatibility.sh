#!/bin/sh
# Starts TrueSRO on the Compatibility (OpenGL) renderer. The game already falls back to OpenGL
# by itself when Vulkan is missing (with its native library next to it); this is for choosing
# OpenGL by hand, or for a copy without that library.
# The game remembers the choice (override.cfg beside it), so after this one start
# ./TrueSRO.x86_64 opens on Compatibility too. Delete override.cfg, or set
# display.renderer: forward_plus in setting/config.yaml, to go back to Forward+.
here="$(cd "$(dirname "$0")" && pwd)"
# Round 760: the default render thread under OpenGL (the separate one crashed Compatibility).
# Round 1320: an install from before the rename has OpenSRO.x86_64.
game=TrueSRO.x86_64; [ -e "$here/$game" ] || game=OpenSRO.x86_64
exec "$here/$game" --rendering-driver opengl3 --render-thread safe "$@"

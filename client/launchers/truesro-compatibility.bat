@echo off
rem Starts TrueSRO on the Compatibility (OpenGL) renderer. The game already falls back to
rem OpenGL by itself when neither DirectX 12 nor Vulkan starts; this is for choosing
rem OpenGL by hand.
rem The game remembers the choice (override.cfg beside it), so after this one
rem start TrueSRO.exe opens on Compatibility too. Delete override.cfg, or set
rem display.renderer: forward_plus in setting\config.yaml, to go back to Forward+.
rem Round 760: the default render thread under OpenGL (the separate one crashed Compatibility).
rem Round 1320: an install from before the rename has OpenSRO.exe.
set GAME=TrueSRO.exe
if not exist "%~dp0TrueSRO.exe" set GAME=OpenSRO.exe
start "" "%~dp0%GAME%" --rendering-driver opengl3 --render-thread safe %*

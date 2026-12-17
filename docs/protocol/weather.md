# Region weather on the client (round 958)

## The update

READ at c:0x8a6f50. The body of 0x3809 is a byte for the kind followed
by a byte for the amount. Kind 1 means clear, 2 rain and 3 snow. An
unrecognised kind falls back to clear. The amount is a rate input and may
exceed 100. The client receives the weather at its location without a
region ID in this message.

READ at c:0xa42fb0, 0xa427c0 and 0x9d4e80. Only a changed target amount
restarts the five-second linear ramp from the current integer amount.
Changing kind changes what spawns immediately. A clear period stops new
births and the old particles complete their flight. Fractional births
carry into the next frame.

OURS. OpenSRO reserves clear with amount zero for immediate removal. This
lets the operator turn off precipitation, including pending lightning,
without waiting for the last flakes to fall. The weather node sleeps once
the last particles and transitions finish. A stalled frame can contribute
at most one second of new particles.

## Presentation

READ at c:0xa427c0, 0xa44140, 0xa44190, 0xa442c0, 0xa44560, 0xa44a00 and
0xa44ed0. Rain emits twice the interpolated amount per second. The camera
is the origin of the spawn volume. A drop starts within 60 units on
either horizontal axis, 50 to 150 units above the eye. After t seconds
it has fallen 98t + 4.9t² units. A hit leaves an expanding wave half a
unit above the surface for 1.2 seconds.

READ at c:0xa427c0, 0xa45470, 0xa45710 and 0xa45c30. Snow emits half
the amount per second. Its horizontal range is 100 units each way.
Three quarters of the flakes fall at 12 units per second and the rest at
10. They drift, reverse direction randomly and wrap horizontally with
the camera. Both kinds retire 500 units below the eye.

READ at c:0xa430d0, 0xa427c0 and 0xa42cc0. During rain the idle manager
makes one thunder roll in 3000 per update and selects one of three
sounds. The first has two flashes a second apart, the second a single
delayed flash and the third two flashes half a second apart.

OURS. WorldWeather batches each texture in a MultiMesh. The shader
billboards the nine triangles per particle on a fixed 50-unit grid. The
ground sample uses the loaded navigation surface. With no surface a
drop continues to the retirement limit. The artwork resolves through
the player's Map archive on demand. Sound follows the effect volume
and mute controls. The flash uses a translucent overlay beneath the HUD.

OPEN. The exact blend of the flash, original per-centre visibility test
and snow drift timing differ from the Godot implementation. The client
also has special weather override paths whose triggers remain uncertain.
OpenSRO follows the incoming regional values.

## Checks

The headless world_weather_test.gd suite uses synthetic heights and
artwork. It exercises repeated targets, ramps, rates, motion, surface
hits, natural clearing and immediate off. A separate 1280 × 720 render
check with a fixed camera and the runtime archive showed both rain and
snow on Forward+ and Compatibility. Clearing each effect restored the
baseline frame pixel for pixel.

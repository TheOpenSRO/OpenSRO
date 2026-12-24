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
0xa44ed0. Rain emits twice the interpolated amount per second. The
point the camera looks at, which is the character, is the origin of the
spawn volume (round 1074; c:0xbae580 places the camera behind that point).
A drop starts within 60 units on either horizontal axis, 50 to 150 units
above it. After t seconds
it has fallen 98t + 4.9t² units. A hit leaves an expanding wave half a
unit above the surface for 1.2 seconds.

READ at c:0xa427c0, 0xa45470, 0xa45710 and 0xa45c30. Snow emits half
the amount per second. Its horizontal range is 100 units each way.
Three quarters of the flakes fall at 12 units per second and the rest at
10. They drift, reverse direction randomly and wrap horizontally
around the same point. Both kinds retire 500 units below it.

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

## Server clock and regions

READ at s:0x656ad0, 0x656ba0, 0x656c80 and 0x656df0 through 0x656f30.
Every climate has one current state, a target and a return state. Start at
the initial kind and amount, drawing 50 through 200 if the amount is zero.
Static climates stay there. For changing climates divide 12,600,000 ms by
Division (bounded to 1 through 60) for the time between rolls. A draw of
1 through 100 chooses snow first, then rain, then clear. Add a draw from
zero through the respective variance to the selected amount, or use 150
through 200 for clear. Clamp the base duration to 30,000 through 1,800,000
ms and add the duration variance draw. The underlying draws use 15 bits.

Every three seconds move one tenth of the original distance, rounded
down to a whole amount with a minimum step of one. Between different
kinds the distance is the sum of both amounts. Reach zero before
switching. Once the duration has elapsed and the target has been
reached, return to the initial state.

OURS. Each server process rolls once at its first tick and advances all
climates every second, even with no players. This keeps clients in the
same climate synchronized within the process. Independent processes
have independent random streams. Turning weather off sends clear with
amount zero. Turning it back on resumes the current climate. A region
without a profile stays clear. On entry, region change or a weather
change, the server sends 0x3809.

## Operator data

Pass -climate-dir a directory containing two UTF-8, comma-separated
tables of integers, with these headers in order. Use the corresponding
columns from your own _RefClimate and _RefRegion data. Use wRegionID
as RegionID. A signed 16-bit region and its unsigned equivalent name
the same region. Every mapped climate must exist.

    climates.csv
    ID,InitialWeather,InitialAmount,ChangeWeather,Division,Duration,DurationVariance,Snowfall,SnowfallVariance,ProbSnow,Rainfall,RainfallVariance,ProbRain

    regions.csv
    RegionID,Climate

ChangeWeather is 0 or 1. Durations are milliseconds. Amounts, including
variance, fit one byte. Probabilities are percentages and sum to at most
100. Missing or invalid tables in a configured directory stop startup.

## World presentation

OURS. 0x38F0 is an independent six-byte snapshot on world entry and
change. The low four bits of the first byte enable Christmas, Halloween,
summer and China open beta respectively. The remaining bytes give the
one-based slots for Macro, Chest, Server Menu, Quests and Letters. A
client retains the last valid snapshot until disconnect. See
[the control API](../CONTROL_API.md) for the settings and time windows.

## Christmas and town music (round 959)

READ at c:0x8a6f50 and near c:0x8867d0. While event 1 is on, the client
shows snow at amount 20 and ignores the regional kind and amount. No rain
falls, so no thunder rolls. The regional weather returns when the event
ends. INFERRED: event 1 is the Christmas event.

OURS. The server applies the same rule (round 1074): with weather enabled,
Christmas brings snow at amount 20 to every outdoor region for as long as
it is on. Before round 1074 it snowed five minutes in every thirty at
amount 10. Turning weather off takes priority. Regional cycles continue
unseen and return when Christmas ends.

MEASURED. In effectenvsnd.txt, some town sections include alternate
carol or Halloween filenames in comments beside the normal track. The
Christmas cues name tracks 01 and 04. Music.pk2 contains four numbered
event_carol files, 01 through 04. The comments give no rotation order.

OURS. During Christmas, start with the town's cue when present, otherwise
the first available carol. Play the numbered files in order and wrap at
the end. Keep the current song across town and outdoor field boundaries.
Choose those areas by their usual music and the two desert areas, since
the region table also labels caves and arenas as fields. Leave dungeon,
boss and arena music alone. Higher priority music and mute still win.
Skip files that fail to decode. If no carol is playable or Christmas is
off, use the Halloween cue when active and available, then the usual
area music. Event changes use the normal music fade without restarting
ambient sounds.

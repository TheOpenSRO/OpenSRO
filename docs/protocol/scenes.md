# Scenes (round 1034)

A scene takes the camera from the player and plays a script of the client's own: a camera flight, sounds,
black bars, and figures that are not in the world. Client: `world/scene_script.gd` (the reader),
`scene_player.gd` (what runs when), `scene_stage.gd` (what it does to the world), `scene_cast.gd`,
`scene_overlay.gd`. Server: `session/scene.go`. Everything is READ unless marked INFERRED, OURS or OPEN;
`c:` is a client address, `s:` a server one.

## The message, 0x3CA2 (server to client)

| type | field |
|---|---|
| str | the script's name, lower-cased by the client: Media.pk2 `script\q_script\<name>.txt` |
| u32 | the scene's length in seconds. The client reads it and does not use it (`c:0x8abcc0`) |

The server puts each player into body mode 2, which nothing can hurt, for the scene's length and sends
this (`CGObjPC::EnterScriptMode`, `s:0x4f12b0`). Roc's arrival (`roc_entrance`, 42 s, [roc.md](roc.md))
is the only one this server sends.

## The script

A line is `<seconds> S_<Command> <arguments>`. The time is kept in whole milliseconds. `//` starts a
comment and quotes hold an argument together. `#rand(a,b)` is a whole step above a, below b, drawn once
when the file is read. Commands run in time order, those of one time as written, each in the first frame
after its time (`c:0x518770`).

| command | what it does |
|---|---|
| `S_Start copy flags` | Hides the interface. `copy` not 0: the player is hidden and a copy of them, `*player`, stands in their place. `INVISIBLE_PLAYER` hides the player, `INVISIBLE_USER` the other players and all pets |
| `S_End keep` | Shows everything again, ends the scene's music, frees its figures and gives the camera back. `keep` leaves the camera where it is (OPEN: not carried out) |
| `S_ViewSightRanger n` | The view distance, 1 to 5, until the end |
| `S_CameraTeleport lo hi x y z pitch yaw roll distance` | Places the camera at once. No further command runs in that frame |
| `S_CameraCreate`, `S_CameraInsert t lo hi x y z pitch yaw roll distance`, `S_CameraStart`, `S_CameraRelease` | A flight, on the title screen's path rules (`IntroCameraPath`). It stops on its last key. Released, the camera stays where it is |
| `S_CameraSetState n` | Whether a camera without a flight follows the player. A scene's camera never does here |
| `S_CameraShake mode strength length tick` | The one camera shake ([camera_shake.md](camera_shake.md)). It is added to the point looked at; a flight writes that point afresh each frame, a still camera drifts |
| `S_SubTitle STITLE_START / STITLE_FINISH seconds height` | Black bars at the top and bottom grow to `height` pixels, or go |
| `S_Lighting seconds ? r g b mode` | A sheet of one colour under the bars. Mode 0 clears it over the time, 1 covers with it. OPEN: the other modes |
| `S_SetBGM name` | Music on the script's level. A name with no file plays nothing |
| `S_SoundPlay file` | A sound without a place, at full volume |
| `S_ObjectCreate name code lo hi x y z angle scale` | A figure by its code, exactly there |
| `S_ObjectCreateIndex name n lo hi ...` | One of the 52 creatable characters by number (`c:0x521810`), 0 past the end |
| `S_ObjectEquipSetIndex name level armour weapon rare` | Dresses it (`c:0x5290d0`): the degree of the level, clothes, light or heavy, a weapon of its race. An unknown item ends the dressing |
| `S_ObjectAniToIndex name flag speed action` | Plays an action once, `speed` times as fast, 200 ms of blending |
| `S_ObjectOptionSet name word` | `NODRAW` / `DRAW` hide and show it. The others do nothing here: a scene's figures have no plate, no fidgets and no culling |
| `S_Teleport name lo hi x y z angle` | Moves a figure and stands it on the ground there (`c:0x9e0d50`) |
| `S_ObjectRelease name` | Frees it |

`S_EffectCreate`, `S_ObjectMoveTo`, `S_ObjectTurn`, `S_StaticCreateEx`, `S_TextureFade` and a few more are used
only by quest scenes. OPEN: the log names each one met and the scene goes on.

OURS: a scene ends with a zone change, and with its last command when a script has no `S_End`. Keys and
clicks do not reach the world while it runs. The figures' files are read at its start, so none is late.

Roc's arrival names a music track and a cry the archives do not have where it looks for them. So the
mountain's music stops ten seconds in and his wings, cries and landing are all there is to hear.

## GM

`/instance roc scene` plays Roc's arrival to everyone on the summit (OURS).

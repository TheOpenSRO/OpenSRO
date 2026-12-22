# Scenes (rounds 1034 and 1038)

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
and the quests' scenes ([quests.md](quests.md), 7b) are what this server sends.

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
| `S_Lighting seconds ? r g b mode` | A sheet of one colour under the bars. Mode 0 clears it over the time, 1 covers with it. Mode 3 with `in hold out` covers, stays and clears again in one command. OPEN: mode 2 |
| `S_SetBGM name` | Music on the script's level. A name with no file plays nothing |
| `S_SoundPlay file` | A sound without a place, at full volume |
| `S_ObjectCreate name code lo hi x y z angle scale` | A figure by its code, exactly there |
| `S_ObjectCreateIndex name n lo hi ...` | One of the 52 creatable characters by number (`c:0x521810`), 0 past the end |
| `S_ObjectEquipSetIndex name level armour weapon rare` | Dresses it (`c:0x5290d0`): the degree of the level, clothes, light or heavy, a weapon of its race. An unknown item ends the dressing |
| `S_ObjectAniToIndex name flag speed action` | Plays an action once, `speed` times as fast, 200 ms of blending |
| `S_ObjectAniToName name flag speed file` | The same with a file; it goes round if the file says so |
| `S_ObjectAniStopAll name` | Back to standing |
| `S_ObjectMotionState name n` | How it moves: 1 walks, 2 runs |
| `S_ObjectMoveTo name lo hi x y z` | It goes there and stands. A further number, an angle in every script, is not read |
| `S_ObjectTurn name angle own` | Turns it |
| `S_DecoEftAdd name x y z attach scale after file bone` | An effect on one of its bones, `after` ms later. `S_DecoEftClear name` takes them all off |
| `S_DecoSkillTarget name from to skill after` | A skill's effect from one figure to another; several may run at once |
| `S_EffectCreate name file lo hi x y z angle scale keep` | An effect at a place |
| `S_StaticCreateEx name ax ay px py w h dx dy halign valign r g b font text` | Words in a box: its point `px py` is put on the screen's point `ax ay`, then moved. `*KEY` is a text of the client. `S_StaticRelease name` takes it off |
| `S_TextureFade name ax ay px py w h dx dy in hold out file` | A picture that comes and goes, fitted to the screen by the smaller ratio |
| `S_ObjectOptionSet name word` | `WALKSPEED` / `RUNSPEED n` set its speed in units a second. `NODRAW` / `DRAW` hide and show it. The others do nothing here: a scene's figures have no plate, no fidgets and no culling |
| `S_Teleport name lo hi x y z angle` | Moves a figure and stands it on the ground there (`c:0x9e0d50`) |
| `S_ObjectRelease name` | Frees it |

The numbers of the actions are the client's own: `ANI_EMOTION01` 50, `ANI_EMOTION06` 55, `ANI_ATTACK1` 2,
`ANI_DIE1` 4 (its last pose stays), `ANI_DIE1_RM` 36. `ANI_ATTREADY` is taken for standing ready, 6 (INFERRED).
A command that is not carried out is named in the log and the scene goes on.

ShinMoo's model is a `.cpd`: a body with the armour, the spear and the hair it wears, all named in one file.
It is dressed as a player is, with the clips of its weapon ([CPD_FORMAT.md](CPD_FORMAT.md)).

OURS: a scene ends with a zone change, and with its last command when a script has no `S_End`. Keys and
clicks do not reach the world while it runs. The figures' files are read at its start, so none is late.

Roc's arrival names a music track and a cry the archives do not have where it looks for them. So the
mountain's music stops ten seconds in and his wings, cries and landing are all there is to hear.

A cast may name a code with effect rows and no skill (`ESKILL_HWAN2_*`, READ: `skilleffect.txt` only; its body row
names no clip). Its SHOT rows play from one figure to the other and no body moves (`SkillAudio.effect_only_id`).

## GM

`/instance roc scene` plays Roc's arrival to everyone on the summit (OURS).

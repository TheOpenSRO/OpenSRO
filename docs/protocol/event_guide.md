# The new player's guide

The first time something happens to a character -- the first login, the first
step, a level, a skill point, a merchant spoken to -- the Help window shows a
page about it. Each page comes once per character. `c:` is the client's
address, `s:` the game server's.

## Messages

| Opcode | Direction | Payload | Meaning |
|---|---|---|---|
| `0x70EA` | client to server | u64 | the bit of the page that is due (`c:0x977140`, `s:0x516870`) |
| `0x70EA` | client to server | u64 0 | OURS: asks for `0x30EB` |
| `0xB0EA` | server to client | u8 1, u64 | the bits asked for, now kept (`s:0x516870`, `c:0x881690`) |
| `0xB0EA` | server to client | u8 2, u16 code | refused; 0x5C01 without a character |
| `0x30EB` | server to client | u64 | every page shown so far (`s:0x4ef030`) |

Page 50001 is bit 0. The client decides that a page is due and shows it only
when the answer comes, so a page never shows without being kept.

**OURS.** The client asks for `0x30EB` once after its entry, so a client without
the guide hears nothing new; from an older server no answer comes and no page
is shown. The server refuses other sizes and bits past page 50030. The value is
`characters.guide_seen`. A character made before the column existed has every
bit set and is shown nothing.

## Tables

`eventguidedata.txt`: service, name, note, kind, key, again, page. A row with
`again` set shows its page although it was shown before; the quests' rows have
it. `gameguidedata.txt`: service, id, name, whether it is a page, its chapter,
the text's key, the caption's key. The texts are texthelp's, in the client's
own markup.

## What brings a page

`c:0x9770b0` takes a kind and an argument, `c:0x979690` turns them into one or
more keys, and the first key with a row whose page is still to show wins
(`c:0x979600`).

| Kind | When | Keys |
|---|---|---|
| 1 | a level reached (`c:0x8a9c48`) | the level |
| 2 | a quest accepted (`c:0x881363`) | the quest's code |
| 3 | an NPC selected (`c:0x88b316`) | the NPC's code |
| 4 | an item put in the bag (`c:0x6b793d`) | 1 equipment, 2 a vehicle's scroll, 3 a transport's (`c:0x979360`); nothing before the first page of all (`c:0x977040`) |
| 5 | a job union joined (`c:0x889193`) | its rows are out of service |
| 6 | the own state changed (`c:0x8a72a6`, `0x8aa2e5`, `0x8adebe`) | in this order: 1 five Berserk orbs, 4 unspent skill points, 2 HP at 99 % or less, 3 an abnormal state (`c:0x9794e0`) |
| 7 | an action's icon clicked (`c:0x793b52`) | the action's id |
| 8 | a window opened (`c:0x79af0b`) | 72 the party, 77 the academy |
| 9 | the rest (`c:0x979160`) | 1 the login, 2 the first step, 3 a step outside the towns, 4 back in town after a death, 5 another's stall opened, 6 the guardian's icon clicked (`c:0x765300`) |
| 10 | an item used (`c:0x8cbb20`) | 1 a pet's; only a console command asks (`c:0x54c7f5`), so it never comes in play |

**OURS.** Kinds 4 and 6 and the steps are looked at four times a second rather
than at each message, and one page is asked for at a time: what happens
meanwhile waits its turn.

## The guardian's icon

A second icon in the same column (`CIFEventGuideSecond`, id 0x7536,
`wintereventguide_1/2.ddj`, 500 ms, `c:0x765450`). It is up below level 40
while the character is in no academy, comes with the quest sound and goes at
level 40 or on joining (`c:0x765330`; asked for at the entry, a level and the
academy's messages, `c:0x799440`). A click opens the Guardian Matching window
and asks for the guardian's page; the icon stays (`c:0x765300`).

**OURS.** The rule is looked at four times a second.

## Showing it

`c:0x79f6f0`: with "Open the guide" on (Options, the Setting tab; on by
default) the Help window opens on its Guide tab with the page. With it off an
icon blinks in the column under the minimap (`eventguide_1/2.ddj`, 500 ms,
`c:0x765200`), with the quest sound when it was not up. A click opens the page
and takes the icon away (`c:0x765050`).

The Guide tab lists every page shown so far (`c:0x767730`), 164 x 28 a row, a
lamp on the row picked. A European character has other texts for four pages
(`c:0x766340`): the welcome, the job choice, the bandits and the actions.

## The Help and Quest tabs

The other rows of `gameguidedata.txt` fill the two other tabs of the window
(`c:0x768290`): the chapters below 50000 the Help tab (`c:0x7675a0`), those
from 100000 the Quest tab (`c:0x7678d0`). A chapter's row is 164 x 28 with an
arrow (`c:0x765f30`). Its click shows its pages and hides every other
chapter's, and puts the start page back on the paper (`c:0x766fb0`,
`c:0x765570`).

A page of the Quest tab names a quest. It is listed when the character has
taken the quest, or when the quest is at most ten levels above the character
(`c:0x93fef0`) and every quest that opens it is finished. For
QSP_KT_EXINVENTORY_3 one of them is enough. The QSP quests and nine single
ones are listed only at their own level. The colours: ffd953 at the
character's own level, fd3b3b above it, white below it, 999999 when finished.
The quest's name stands in bold over its text, which starts at (54, 116)
instead of (53, 96) (`c:0x765710`).

questcontentsdata's column 3 names the quests a quest opens, not the ones
before it (`c:0x97e890` stores the pair the other way round).

**OURS.** This project's own documents stand above the Help tab's chapters. A
quest's page that the table has out of service is shown when the quest table
has the quest. The list has a scroll bar on the menu's edge.

**INFERRED.** The window opens with its list at (30, 80).

# Legendary Roc (round 1033)

`gameworld/roc.go` (the fight), `session/roc.go` (the schedule, the gate, the key). Addresses are the
game server's (`s:`) or the client's (`c:`). Everything is READ unless marked INFERRED, OURS or OPEN.

## The gate

The gate on Roc Mountain (`STORE_RC_TAHOMET_GATE`, point 160) leads straight to the summit
`INS_ROC_TOP` (world 40, point 162, region 26045). One summit is up at a time, for everyone, 150 players
at most. No party is asked for. World 41, `INS_ROC_FRONT`, is not used.

It opens Mondays at 15:30 server time for ten minutes. OURS: the times are a setting, `-roc-times`.

| rule | refusal |
|---|---|
| level 80 to 102. OURS: 80 and up, by the user's decision | 0x1c15 |
| holds the key `ITEM_QNO_RM_MEETROC_6_01` (24164). Entering uses one up | 0x1c23 |
| wears no job suit | 0x1c24 |

Outside the ten minutes the gate answers with a text that names the next times (OURS).

## The key

`QNO_RM_MEETROC_6`, the third quest of a line (`MEETROC_1`, `_2`, `_6`), pays the key. A character can do it
once; the key can be traded.

The quest is of divide type 4, whose kills the party check never counts (`s:0x9210a0`), and it has a
mission of no known type, so as read it cannot be finished. OURS: its kills count, for the killer and for
party members within 1,000 units, and that mission is left out.

## The fight

1. Eight Seal Stones stand around the summit. Each one, broken, brings a monster: the first Demon Shaitan
   (`MOB_RM_TAHOMET_ROC`), the others a Wingtribe Knight.
2. If any of it still stands after 60 minutes, everyone is sent out.
3. When all are dead, ten minutes pass. Then the gate closes, if it was still open, and Roc's arrival takes
   42 seconds. Everyone on the summit is shown the scene `roc_entrance` and cannot be hurt
   while it runs ([scenes.md](scenes.md)).
4. Roc (`MOB_RM_ROC`) appears. Every five minutes his four spirits are filled up to three at once.
5. After 60 minutes he falls into a frenzy (`MSKILL_RM_ROC_ATTACK10`): 10 % more damage dealt and more
   defence, and 10 % again every ten minutes, six times at most (the limit is INFERRED).
6. After 210 minutes he leaves and everyone is sent out.
7. If he dies, a gate back to the mountain stands on the summit. Everyone still there after 30 minutes is
   sent out, and the summit closes.

## The notices, 0x300C

Each is a banner and a system line (`c:0x874ea0`).

| word | payload | text |
|---|---|---|
| 0x0C14 | u8 minutes until the frenzy: 30, 15, 10, 5, 3, 1 | `UIIT_MSG_QUEST_ROC_BERSERKER` |
| 0x0C14 | 0, it begins | `UIIT_MSG_QUEST_ROC_BERSERKER_START` |
| 0x0C14 | 255, every 30 minutes after | `UIIT_MSG_QUEST_ROC_BERSERKER_AGAIN` |
| 0x0C15 | u8 minutes until he leaves: 30, 15, 10, 5, 3, 1 | `UIIT_MSG_QUEST_ROC_BYEBYE` |
| 0x0C16 | str key: `..._APPEAR` the gate opens, `..._DISAPPEAR` it closes, `..._BREAK_STONE` the stones are broken | the key's |

The opening and closing go to the whole server, the rest to the summit.

## GM

`/instance roc open | close | status | scene | skip <duration>`. `scene` plays his arrival, `skip` moves the fight's clock on.

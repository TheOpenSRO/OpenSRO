# Release notes

## v0.1.872 (2026-12-28)

Play in German, Spanish or Turkish

- The login screen has a globe beside the login window. Click it to choose English, Deutsch, Español or Türkçe. The game changes at once and remembers your choice.
- Windows, items, skills, quests, monsters and places then use the game's own translations. A text without one stays in English, and so do the texts OpenSRO added itself.
- Only the client changed; no server update is needed.

## v0.1.871 (2026-12-28)

Fortress war entrances keep to the limit

- When many players go through a fortress entrance at the same moment, no more get in than their side has room for. Before, a rush could put far more inside.
- For server owners: a new counter, gateway_solo_writes_total, shows which messages are sent on their own. deploy/observability/README.md lists it.
- Only the server changed; your game works with it as it is.

## v0.1.870 (2026-12-28)

Less work for a crowded server

- Items on the ground cost a crowded server much less. Picking up and dropping no longer wait while it looks through everything lying around.
- Checking buffs, dimension gates and refused moves is cheaper with many players online.
- For server owners: new counters show how many messages go out in one write, and why players are told about items on the ground. deploy/observability/README.md lists them.
- Only the server changed; your game works with it as it is.

## v0.1.869 (2026-12-28)

A shorter way between the server and its proxy

- For server owners: OpenFilter and the server can now talk through a Unix socket when they run on the same machine. On a full server this is much faster than a local network connection. Start the server with -proxy-socket and a path, and give OpenFilter 0.3.4 or later the same path as its upstream. deploy/README.md shows how.
- The database can be reached the same way with PostgreSQL's own socket. That needs only another connection string.
- Nothing changes if you don't set it. Only the server changed; your game works with it as it is.

## v0.1.868 (2026-12-28)

A conquered fortress and a trader's special goods have their waiting times

- When a fortress gets a new owner in a war, the waiting time before its structures can be upgraded starts again. Before, the new owner could upgrade at once.
- After buying special goods, a trader can keep buying them while the store is open. Then there is a ten-minute wait before buying more, as in the original. Other trade goods can still be bought.
- For server owners: special goods are only on sale when the server runs with `-special-goods`, which is off by default.
- Thanks to Zeidev for #85 and #86.
- Only the server changed. Your v0.1.867 game works with it as it is.

## v0.1.867 (2026-12-28)

The server keeps up better still when thousands are fighting

- A blow or a spell that changes nothing about a buff or an abnormal state no longer holds up the others. That is nearly every one.
- When many players start to walk or strike at the same moment, the server handles them together. Nobody waits longer for it.
- Players logging in no longer slow down the monsters' moves for everybody else.
- The server remembers what is in your bag and which costume you wear, and saves skill experience in one step, not five. Items, gold and experience are still saved at once.
- For server owners: a bag or a costume changed directly in the database is noticed when the character logs in again, or after up to 5 minutes.
- Only the server changed. Your v0.1.866 game works with it as it is.

## v0.1.866 (2026-12-28)

The server keeps up better when thousands are fighting

- Players no longer wait for each other so much on a full server. Blows, spells, walking and item drops have their own way through now, so one busy moment holds up fewer others.
- The server asks its database for much less. It remembers what it has just saved, so it need not read it back.
- All the loot from one monster now reaches you together, and so do the moves of the monsters around you. Nothing is held back for it.
- Items, gold and experience are saved at once, as before.
- Attacks no longer pass through a fortress gate, whether it is shut, open or broken, as in the original. Thanks to Zeidev for #83 and #84.
- For server owners: if you change a character, a worn item, a skill or a guild directly in the database, the server can take up to 5 minutes to notice. It notices a character's own changes sooner if the character logs in again. It was 30 seconds before.
- Only the server changed. Your v0.1.865 game works with it as it is.

## v0.1.865 (2026-12-28)

The server list shows full status labels and marks Crowded in red

- Crowded and Populated now fit in the server list. Crowded appears in red, and FULL still tells you when a server has reached capacity.
- Frostbite now cuts a player's running speed in half. Slow reduces it by a quarter. If both apply, Frostbite takes priority.
- GMs can use `/unlock` to lift a PIN lockout without changing the PIN, or `/unpin` to remove the PIN.
- The server builds on Windows again and reports CPU usage there.
- Thanks to Zeidev for the speed, PIN and Windows fixes in #82, #80 and #81.

## v0.1.864 (2026-12-28)

Potions and health keep up when thousands are fighting

- With more than 6,000 players fighting, potions, health regeneration and buffs could come many seconds late. The server now asks its database for far less, so they arrive on time.
- After a level up or a full heal, your health is no longer one point above its maximum in some cases.
- If the server itself crashes, health and skill cooldowns can go back by up to two seconds. Items, gold and experience are saved at once, as before.
- Only the server changed. Your v0.1.862 or v0.1.863 game works with it as it is.

## v0.1.863 (2026-12-28)

Thousands of players can log in without stalling the server

- When many players logged in or returned to town at once, the server could fall behind for minutes: monsters stood still, potions came late and characters died. That no longer happens for this reason.
- Walking past places with a lot of loot on the ground costs the server far less.
- Only the server changed. Your v0.1.862 game works with it as it is.

## v0.1.862 (2026-12-28)

Windows stay on top of the pet icons

- Skills, inventory and the other windows now stay over the pet icons at the bottom right and the pet portrait beside the minimap. Before, opening the pet window once put them on top of everything.
- Windows also stay over the target window and the area name banner.
- The Ping / FPS box is no longer hidden behind the pet icons and portrait. It stays under the windows.
- A window you open while the world map is up now comes out in front of the map.
- An item dropped on the pet window goes to the pet, also where the pet window covers your inventory.
- Only the client changed. Servers on v0.1.861 can stay as they are.

## v0.1.861 (2026-12-28)

Repairs at the smith and a faster server

- Repairs need the shop of a smith or an armour seller open and close by, as in the original. Before, the server repaired from anywhere. Thanks to Zeidev for #79.
- The built-in bot goes to a smith or an armour seller when the gear it wears is damaged, and when an item breaks.
- The built-in bot is now oBot 0.2.16. A bot that stands idle is no longer disconnected by a proxy in front of the server.
- Server operators: bots that run without the game client need oBot 0.2.15 or newer before you update the server; 0.2.16 is the current one. Older ones have every repair refused.
- "Energy of life" scrolls need a title of the right level, as in the original. Without it you see a message and keep the scroll. Thanks to Zeidev for #76.
- You cannot mount during an attack, or for 20 seconds after you hit something or are hit. Thanks to Zeidev for #77.
- The server needs less than half the processor time for 1,000 hunting players: 1.0 core instead of 2.2 in our test. Monsters, potions, healing and skills all take less work.
- A large fortress war no longer holds up every monster on the server.
- The limit of 300 characters per fortress is now kept when many enter at once, give or take a few. Before, hundreds too many could get in.
- In a crowd, the server sends what you see around you in small bundles, up to 20 milliseconds later than before. This saves a lot of network traffic in a full town.
- Server operators: a server that runs as one process now keeps character, skill and guild data in memory. A change you make in the database by hand shows when the character next enters the game, or within 30 seconds. `OPENSRO_ROW_CACHE=0` turns this off, and `OPENSRO_AI_LANES` sets how many cores the monsters may use.
- Thanks to Zeidev for #75, a test that NPCs stay closed while the open market is open.

## v0.1.860 (2026-12-27)

Five storage pages

- Every account now has five storage pages (150 slots). The storage expansion item still adds a page twice, and accounts that already used one keep the extra page.
- Guild storage has five pages at guild level 5.
- The game says when your storage is full. Before, the item just stayed in your bag.
- Storage slots you cannot use are shown as locked, as in the inventory.
- The built-in bot finds the shops again after it uses a return scroll in town (oBot 0.2.14).
- Items cannot be used during a trade, at a stall or in the open market. Thanks to Zeidev for #70.
- Items cannot be moved, equipped, bought, sold or stored while your own stall is open. Thanks to Zeidev for #71.
- An item above your level is refused with a message, and you keep it. Thanks to Zeidev for #72.
- An NPC does not open in the middle of an attack. Thanks to Zeidev for #73.
- Using berserk while it is already active is refused with the original's answer. Thanks to Zeidev for #74.

## v0.1.859 (2026-12-27)

Auto-equip keeps higher-degree gear

- Auto-equip leaves higher-degree items equipped and fills the other slots as usual. This works for both button presses and teleport upgrades.
- The Auto-equip button disappears once you have the last gear your server offers. Server owners need OpenFilter v0.3.1 for the button change.
- A successful monster mask or mount summon ends the hide buff. If the game refuses the action, you stay hidden and keep the item. Thanks to Zeidev for #69.

## v0.1.858 (2026-12-27)

NPC shops, bot trading and movement fixes

- Shops and storage now need an open NPC within reach, as in the original game. (Zeidev, #60)
- The built-in bot opens the NPC's store before it buys or sells. Older versions of the bot cannot trade on an updated server, so please update.
- Items, potions included, cannot be used while you have an NPC open. Close its window first. (Zeidev, #68)
- Closing the quest reward window without taking the reward no longer keeps other NPCs from answering.
- If an NPC is ever left open without a window, the game now closes it for you, so your next potion works.
- Moving, equipping, buying, selling and storing items now stops your walk, as do quest and event items and opening an NPC. (Zeidev, #62, #63, #64, #65)
- A dead character can no longer move, equip or trade items. (Zeidev, #66)
- Opening an NPC ends the hide buff. (Zeidev, #67)
- Server owners: publish this client to your players before you update the server. Older clients can lose the use of potions until they teleport.

## v0.1.857 (2026-12-27)

Character inspections and avatar luck

- Your avatar's Luck bonus now increases your chance of successfully reinforcing an item. Thanks to Zeidev for #61.
- Server operators can inspect a character's appearance, equipment, sockets and bag size in compatible tools such as OpenFilter v0.3.0. Update the server to enable these details.

## v0.1.856 (2026-12-27)

Level-up quests, combat fixes and faster loading

- The level-up quest window fits a single quest. When several unlock, use the scroll bar or mouse wheel to see them all.
- Following another player during an auto-attack now waits for the attack to finish. (Zeidev, #56)
- While you have Zombie status, a recovery potion costs HP and restores MP immediately. It cannot kill you. (Zeidev, #57)
- Stationary uniques ignore attackers beyond their sight range. (Zeidev, #55)
- The open market closes when you change zones, die or start logging out. (Zeidev, #59)
- Dimension pillars and their packs of Envies are off by default in the open world. Server owners can turn them back on.
- The Tomb Snake Mistress appears at her normal size.
- Portraits and character previews show your equipment without spirit transformations or Berserk hair.
- The world loads faster on some PCs. During character selection you may see brief pauses while the game prepares effects.
- Opening the debug panel with Shift+F3 no longer causes repeated pauses.
- Fixed two audio bugs at startup and when a sound loops.
- A rare crash while loading on Windows is still under investigation.

## v0.1.855 (2026-12-26)

A Macro Bot that keeps hunting, and Berserk's own hair

- Places where you hunt for a long time no longer run empty. Monsters that appeared out of your sight used to stand still there; now they wander and come back to you.
- The Macro Bot no longer stands still for minutes beside a wall or a rock.
- An open chat line no longer stops the Macro Bot from walking.
- The Macro Bot gives up sooner on a monster or an item it cannot reach, and leaves uniques alone that your build may not fight.
- During Berserk your helmet or hat gives way to flowing hair, on you and on other players. It comes back when Berserk ends.
- The character selection appears sooner after you sign in, most of all on slower PCs.
- Fewer stutters as the loading screen into the world ends. On slower PCs that screen takes about a second longer for it.
- Known problem: on one PC the game crashed while loading in 2 of about 510 test runs. We do not know the cause yet.

## v0.1.854 (2026-12-26)

No more falling under bridges, and smoother loading

- You no longer end up under a bridge when you walk onto it, as at Hotan's east gate. The same fault was in more than 800 bridges, ramps and platforms, and is fixed for all of them.
- If the game and the server disagree about whether you are on a bridge or under it, your character is put back in the right place.
- The loading screen moves sooner. The longest freeze while entering the world is much shorter.
- Skill effects and sounds load while you choose a character, so entering the world does not wait for them.
- Known problem: on some PCs the game still stutters for a second or two as the loading screen lifts. We are working on it.

## v0.1.853 (2026-12-26)

Faster loading and a better Macro Bot

- Entering the world takes about half as long on PCs with Intel HD 630 graphics, and about a third less on an AMD handheld.
- Fewer stutters while the world loads.
- About 10 % faster frames on Intel HD 630 graphics, with the same picture.
- The game no longer waits at the start for an update check that gets no answer. It gives up after 5 seconds.
- Auto-Skills in the Macro Bot works again: your attack skills and buffs are cast.
- The Macro Bot casts imbues in a fight and again when they end, one at a time.
- Every character has its own Macro Bot setup. The first time you open the window, it asks whether to copy your old one.
- The buttons under the minimap close up, with no empty places between them.
- The fortress notice is checked for blocked words, as chat is.
- Known problem: on an AMD handheld the game can freeze for about 1.5 seconds as the loading screen lifts. We are working on it.

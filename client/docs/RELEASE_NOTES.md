# Release notes

## v0.1.812 (2026-12-25)

Warehouse: Alt+click for the guild's, and a quicker refusal

- Alt+click works in the guild warehouse: it puts a bag item in and takes a stored item back while your inventory is open, without a question.
- An item that cannot be stored is refused at once when you drop it on a warehouse, before the fee box opens.
- Thanks to Zeidev for both changes.

## v0.1.811 (2026-12-25)

Options' Game tab, a collection book, and more quests

- The Setting tab in Options works: hide names, refuse whispers, party invitations and trades, show state bars over heads, change the camera and more. Two of its rows are still inactive.
- New characters can show the beginner's mark beside their name until level 20 (needs an updated server).
- The commander and the deputy of a guild have a mark over their heads in a fortress war: white for your own side, red between defenders and attackers, blue between attackers. A guild position also stands behind the guild's name (needs an updated server).
- The collection book: right-click a talisman from the Forgotten World to file it, read its story, and finish the four quests that ask for a full page (needs an updated server).
- Four older quests can be done now, among them the seeds and the soldier's letter: 671 of 696 quests in all (needs an updated server).
- The world map's guide opens from its left edge: towns, fields, dungeons and monsters by level. Click one and the map shows it. The box under the map marks where monsters around your level live.
- The button that returns you to your fortress shows how long you still have to wait.
- Escape closes the fortress windows.
- A blow's damage number and effect are no longer lost when its target disappears during the attack.
- A rare crash in clients without the native parts is fixed.
- Alt+click puts a bag item in the warehouse and takes it back, without a question.
- The warehouse refuses items that cannot be stored (needs an updated server).
- When the server closes the connection, the game says so and closes on Confirm.
- The mouse cursor changes at once when a window opens or closes under it.
- For server owners: export the quests again to get the collection book (`collection_book.csv`), and the items for the warehouse's rule.
- Thanks to Zeidev for the warehouse, connection and cursor changes.

## v0.1.810 (2026-12-25)

Practice fortress wars, and fixes from Zeidev

- The minimap's signs for monsters, NPCs and other players are no longer cut off at the edge of its frame.
- The exchange window now trusts members of your union's guilds, as it does friends and your own guild.
- The character in the equipment window holds still while the window is closed, and goes on from there when you open it.
- For server owners: the `swarm` tool can hold a practice fortress war on a test server. `swarm war` fills whole guilds with bots that sign up, enter, break gates and towers, fight, die and return, and it reports what happened.
- Fortress War was tried this way with up to 90 fighters in four guilds: a guild took the fortress, attackers were kept out for five minutes and then let back in, and the rewards arrived. No fault was found in the game.
- An unused part of the client was removed and the to-do list brought up to date.
- Thanks to Zeidev for the minimap, exchange, equipment window and to-do list changes.

## v0.1.809 (2026-12-24)

Fortress War, and items go into a pet's bag again

- Fortress War is here, for the fortresses of Jangan, Hotan and Bandit. Guild masters sign up with the fortress official in Jangan or Hotan from 0:00 to 12:00 server time, and the war runs from 13:30 to 15:30, every day. Signing up to attack costs 1,000,000 gold, or 500,000 for the Bandit Fortress.
- Break the gates and guard towers, then take the heart to win the fortress. Damaged structures burn and smoke, and stay damaged until the holder repairs them.
- The guild that holds a fortress sets its tax and collects it, hires its clerks and guards, and makes items with its blacksmith and trainer. Its members can also buy blessings and enter the Cave of Discipline.
- Kills in the war pay skill experience, and the larger goals a scroll as well. A window shows the war's record.
- The fortress clerks in Jangan, Hotan and Constantinople sell siege hammers and axes.
- Every town now shows and charges its own fortress's tax. All of them showed Jangan's before.
- Items can be moved into a collector pet's bag again, and their tooltips show there. If an item is not allowed in, the game now says so.
- Battle Arena pays the full skill experience it announces.
- Attack pets move when they hit a monster.
- The minimap shows pets, horses and transports.
- Wearing a complete armour set shows the set's own look, for sets that have one.
- Weapons swing correctly with a devil's spirit on, and the bow no longer keeps its arrow after a shot.
- A click in a text box puts the cursor where you clicked.
- Fortress War, the full Battle Arena reward and the attack pets' swing need the server update too.
- Thanks to Zeidev for the pet swing, minimap, armour set, devil's spirit and text box changes.

## v0.1.808 (2026-12-24)

Rain that keeps up with you, and snow all through Christmas

- Rain and snow now fall around your character. They no longer trail behind the camera when you walk, run or ride.
- With Christmas on, it snows steadily in every outdoor area, with no rain or thunder until the event ends.
- Skills that share a cooldown now show the longest time left in their group.
- An attack pet no longer runs off after you change zones.
- The Christmas snow and the attack pet fix need the server update too.

## v0.1.807 (2026-12-24)

Pets fade away when dismissed

- Pickup, growth and fellow pets, mounts and trade transports now fade away over 1.5 seconds when dismissed. You and nearby players see the fade.

## v0.1.806 (2026-12-24)

Pets that keep up and a quieter chat log

- Pickup and attack pets no longer stay stuck behind walls, fences and trees. A pet that cannot get through comes back to your side after about a second.
- An attack pet that cannot reach its target gives up and returns to you.
- Pets run at their own full speed to fight or pick up items, even while you walk.
- Trade transports still get stuck on walls and trees, as they should. If yours is too far behind, you now stop at once instead of creeping on with every click.
- The chat log no longer names every player who comes or goes. You still see friends, guild and academy members log in and out, and party members who leave.
- Hover over an item in your pickup pet's bag to see its details.
- A devil's spirit skill shows its cooldown on its icon.
- You cannot trade with other players while a quest blocks it, or open or enter a stall during an arena or Capture the Flag match.
- The pet, transport, trade and stall changes need a server on v0.1.806.

## v0.1.805 (2026-12-23)

Dead connections

- If your connection drops or the game freezes, you can log in again after 30 seconds. Before, your account could stay locked for up to 15 minutes.
- The game and the server now check on each other every 10 seconds. A connection that is silent for a minute is closed and your character is saved.
- Standing still for a long time no longer disconnects you.
- This needs a server on v0.1.805. The new client also works with older servers.

## v0.1.804 (2026-12-23)

Consignment

- You can now sell items while you are away. Talk to the Consignment Merchant in Jangan, Hotan or Constantinople, drop an item from your bag on the Register page and set a price.
- Items stay on sale for 3 days. You can have 10 on sale at once. Unsold items and unclaimed gold are kept for 28 days.
- Search by class, type and degree, then buy straight from the list.
- Sales under 1,000,000 gold are free. From there you pay a 1% deposit, returned when the item sells, and 3% of the sale.
- You get a message when an item sells. Collect your gold on the Settle page.
- The Consignment ticket adds 30 places and 4 more days of sale, with an icon by the minimap that shows how your items are doing.

## v0.1.803 (2026-12-23)

Walls and floors in dungeons

- The server now checks walls and floors in every dungeon, as it does in the open world. Nobody can walk through a dungeon wall or out of the map, even with a changed client.
- Dungeon monsters and pets no longer walk through walls. A monster chasing you stops at a wall between you.
- Dungeon monsters stand on their floor and never appear behind a wall.

## v0.1.802 (2026-12-23)

Berserk and status colours in dungeons

- Berserk now colors your body in dungeons and in Capture the Flag as it does in towns. The lamps there were showing your normal colors through it.
- Poison, burn and other status colors had the same problem in dungeons, and are fixed too.
- The light on a glowing body now follows you from lamp to lamp instead of staying as it was where the glow began.

## v0.1.801 (2026-12-23)

Capture the Flag: closed doors, team keys and result messages

- You can no longer hit monsters or players through a closed door, and they can't hit you. Monsters no longer notice you through one.
- The same goes for the spawn rooms: nobody can attack into or out of them. You can leave your spawn room but not go back in, and the other team can't get in at all.
- Each key belongs to one team. The other team can't pick it up, so nobody can lock you in for the whole match.
- A flag on the ground can't be picked up through a closed door.
- Area skills and traps now hit the other team in Capture the Flag and the Battle Arena.
- Messages such as winning, losing, a flag taken or a locked door appear in the middle of the screen, as in the original.

## v0.1.800 (2026-12-23)

Capture the Flag: fixes from the first live match

- Sprint skills stop at walls and locked doors. In a dungeon they could put you outside the map.
- Ghost Walk and Teleport no longer land just behind a wall, and in some dungeons no longer go the wrong way.
- If you do end up just outside a dungeon's floor, your next step puts you back on it.
- The Capture the Flag dungeon is brighter.
- Teams wear red and blue battle suits, as in the original, in the Battle Arena too. The crossed swords over their heads are gone.
- The match timer sits beside the minimap.
- A carried flag stands upright on your back, in the Battle Arena too. It is red for both teams, as in the original.
- Server owners: run `export-navmesh -dungeons-only -data Data.pk2 -out DIR` on your `-navmesh-dir` folder. Without its `dungeons.gob`, sprints in dungeons still go through walls.

## v0.1.799 (2026-12-23)

Capture the Flag

- Capture the Flag runs as an event of its own. Sign up with Event So-Ok in any town, from level 20.
- It starts at 8:00, 20:00 and 22:00 server time. Sign-up opens ten minutes before. The original files name no hours, so these are ours.
- Two teams of up to eight fight on their own map for twenty minutes. A match needs eight players, or four up to level 50.
- Kill monsters on your side until one drops the key. It opens your door to the flag in the middle.
- Carry the flag to your own pole within a minute. The team with the flag on its pole at the end wins.
- If you die you can stand up at your camp after half a minute.
- Winners get an Ice Trophy each, and so does anyone who kills an enemy of about their level. The trophy goes into your bag, though the original's message says mail. Nothing takes the trophies yet.
- In the Battle Arena, a click now attacks a player of the other team without Alt, and everyone wears their team's mark.
- Server owners: `-capture-the-flag` sets the hours or turns the event off. No new data files are needed.

## v0.1.798 (2026-12-22)

The Battle Arena

- The Battle Arena is open. Sign up with the Arena Manager in a town and fight in two teams on a map of your own, from level 20.
- Four kinds, by server time. Random: sign-up for five minutes at 9:30, 10:00, 10:30, 11:00, 11:30, 12:00, 12:30 and 15:30. Job: from 13:00 and 16:00. Party: from 14:30 and 17:30. Guild: from 16:00. Job and party sign-up lasts 50 minutes.
- The match starts five minutes after sign-up ends. Stay in town and out of fights, or you lose your place.
- Teams are drawn by level. A match needs eight players, or four up to level 50.
- Pick Score or Capture the Flag. In Score, players and monsters give points. In Capture the Flag, carry the white flags from the middle to your own poles.
- If you die you stand up at your gate after ten seconds.
- Everyone earns arena coins and skill experience. The winners get more.
- The Arena Item Exchanger in Hotan sells jewelry and stones for gold and arena coins. Before, some of it could be bought for gold alone.
- Not in yet: the Occupy mode, which no schedule opens.
- Server owners: the arena needs `arenaschedule.csv` and `_RefGameWorldNPC.csv` in `-gameworld-dir`, and a new `mall.csv` for the coin prices (`docs/protocol/battle_arena.md`). Without the first two it stays closed. `-battle-arena off` closes it.

## v0.1.797 (2026-12-22)

The Jupiter Temple

- The Jupiter Temple is open. A new gate in Eastern Europe leads to the Mirror Dimension, a field of its own with new monsters. The temple's gate stands in the middle of it.
- The gate offers six ways in: the Hall of Worship and the Zealots Hideout, each in a version for one player, one for a party and a harder one for a party.
- The original asks for levels 111 to 118. Characters stop at 110 here, so level 110 is enough for all of them.
- You can enter each version three times a day, without a job suit. An instance lasts three hours.
- In the party versions, clear a room to open the next door. In the Hideout the monsters behind a door wake when you walk through it.
- Fight The Earth, Yuno and Jupiter in the Hall, and Zielkiaxe, Babilion and Baal in the Hideout.
- The temple's monsters and doors have their own models, sounds and skill effects. The game's own lists leave them out, so they would have been plain capsules.
- The rooms have their minimaps and their baked light.
- Closed doors in one hall no longer stop you in another.
- Not in yet: the temple's quests and the supply soldier's shop.
- Server owners: the temple needs new data in `-gameworld-dir` and `-nest-db-dir`, the temple's monster skills in the `skills` table and a new `structures.gob` (`docs/protocol/jupiter_temple.md`). Without it the temple stays closed. `-jupiter-temple off` closes it.

## v0.1.796 (2026-12-22)

The white viper's story

- The last six quests of the white viper's story in the Qin-Shi Tomb can be played (levels 88 to 90). Talk to Guild Manager Leebaek in Jangan, and later to WalYoung.
- You meet ShinMoo, the Man of Flames, in scenes with their own camera and words. You walk through the tomb with him, and later with WalYoung, while attackers come at you.
- Some of these quests lead straight into the next one. If you lose or give up a walk, the story starts again one quest earlier.
- The last quest is for a party: ShinMoo, the Black Viper and the White Viper, each in a place of its own. The leader goes on after each fight and the others are asked to follow.
- The scenes before the ghosts of the Hwan quests now show everything: fighters who move and cast skills, words, pictures and effects.
- ShinMoo and the Assassins were drawn as plain capsules. They now have their bodies, armour and weapons.
- Pets, transports and quest followers now move, follow and fight inside instances. They stood still there.
- Creatures you lead in a quest (the captive antelope and others) walk with you. The client drew them standing where they appeared.
- Monsters that speak in a quest, such as the Tomb and Snake Generals, do so under their names, not an internal code.
- Dying in a quest's own world shows the message, not its key.
- Server owners: export the quest data again (`export-refdata -mode quests`). Until then the new quests are not offered.

## v0.1.795 (2026-12-22)

Quests in their own worlds

- Thirteen more quests can be played. They take you, or your party, to a place of your own: the army tests and the ghosts of the two Hwan chains, the guardians of the Qin-Shi Tomb, Sonhyeon's order, the old woman of Roc Mountain and Goria.
- Both Hwan chains can be played from start to end, for Chinese and European characters. The last quest of each part gives you the next berserk rank.
- Some bosses come one after another. They speak before the fight and when they fall. The quests show how much time is left, and a gate or the end of the time takes you back.
- In a party quest the leader enters, and each member who has the quest is asked to come along.
- The ghosts at the end of a Hwan part can only be defeated by a character in berserk.
- Two quests let you call a ghost and a crab with an item.
- 48 quests were offered or paid by the wrong person. They now start and end where their text says. If you have one of them under way and it does not end, ask the person who gave it to you.
- Some quests with several tasks showed only the last one. They now have all their tasks, such as the eight relics of the priest in Jangan.
- Game masters: `/damage` now also works on monsters in your own instance.
- Server owners: export the quest data again (`export-refdata -mode quests`). Until then the new quests are not offered.

## v0.1.794 (2026-12-22)

Item sockets

- The Socket page of the alchemy window works. You can make up to three sockets in a weapon or a piece of chest armor of the 11th degree or higher.
- Put a socket stone in a socket and wear the item. Some stones work by themselves: more gold or skill experience from kills, a longer berserk, cheaper skills, a higher critical rate, or damage returned when you block. Others give you a skill to use.
- Right-click a worn item to see the skills of its stones. You can use them there or drag them to a quick slot.
- Making a socket and setting a stone never fails. The level of a stone is decided when you set it in. A stone you take out is lost, but the socket stays.
- Accessory shops sell the tool that makes sockets. The shop in Alexandria also sells six of the stones, and the tool that takes a stone out is in the item mall. On servers with the Test Items NPC, it has every stone and both tools.
- An item's description lists its sockets and stones.
- Server owners: export and import the item data again (`export-refdata`, `import-refdata`). Until then no item can be given a socket.

## v0.1.793 (2026-12-22)

More quests

- 47 more quests can be completed, 598 of 696 in all. Among them are the missing steps of Constantinople's East Europe quests, Samarkand's warehouse and hunter quests, the lottery and ferry stories, and the tomb quests that begin with the merchant thief.
- Quests now follow the original's rules on who may take them: job quests ask for the job's suit, and some are only given by day or by night. Three Job Temple guard quests that the original has switched off are no longer offered.
- Capture quests work: select the monster and use the quest's item on it. The captive follows you, and you have a limited time to bring it back. If you or the captive dies, it is lost.
- Some quest items are used at a place. A bar shows the work, and it can fail.
- Quests with a time limit show the time left in the quest window.
- If you run out of a quest's tools, its NPC gives you more, for some quests once a day.

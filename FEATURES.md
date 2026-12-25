# Current Features Supported

Client **v0.1.812**, updated 2026-12-25.

**Legend:** ✅ Supported · 🟡 Partial · 🔧 In progress · ❌ Not yet · 🆕 merged on `dev`, ships in the next release

## Summary

| Area | ✅ | 🟡 | 🔧 | ❌ | Total |
|---|--:|--:|--:|--:|--:|
| [Account & login](#account--login) | 16 |  |  |  | 16 |
| [World & movement](#world--movement) | 20 | 3 |  |  | 23 |
| [NPCs](#npcs) | 8 | 3 |  |  | 11 |
| [Monsters](#monsters) | 16 | 1 |  |  | 17 |
| [Combat](#combat) | 18 |  |  |  | 18 |
| [Skills & masteries](#skills--masteries) | 9 | 1 |  |  | 10 |
| [Items](#items) | 22 | 3 |  |  | 25 |
| [Economy](#economy) | 10 |  |  |  | 10 |
| [Social](#social) | 22 | 1 |  |  | 23 |
| [Job / trade](#job--trade) | 6 |  |  |  | 6 |
| [Pets & mounts](#pets--mounts) | 5 |  |  |  | 5 |
| [Events / special](#events--special) | 5 | 3 |  | 1 | 9 |
| [UI / HUD](#ui--hud) | 20 | 4 |  |  | 24 |
| [Graphics & effects](#graphics--effects) | 14 | 1 |  |  | 15 |
| [Audio](#audio) | 5 |  |  |  | 5 |
| [OpenFilter](#openfilter) | 12 |  |  |  | 12 |
| [Server / ops](#server--ops) | 13 |  | 1 | 1 | 15 |
| [Plugins & customization](#plugins--customization) | 4 | 1 |  | 3 | 8 |
| [Bots](#bots) | 7 |  |  |  | 7 |
| [Client platforms](#client-platforms) | 9 |  |  |  | 9 |
| **All** | 241 | 21 | 1 | 5 | 268 |

## Biggest gaps

- Fortress War is playable and was tried with guilds of bots, but not yet with full guilds of players. Guilds fight for a fortress, are rewarded for holding it, repair and upgrade it, have items made there and use them, post guards in peace, open and shut its gates, give members positions for the war, buy blessings, open a cave of monsters and return to it from the action window.
- Forgotten World supports instances. The Job Temple, Pharaoh's Tomb and the Jupiter Temple are open.

## Notes

- Monster AI, aggro, combat and player death are off by default. The public server enables all four.
- The Test Items NPC is a server option (OPENSRO_TEST_ITEMS_NPC), off by default.

## Account & login

Create a character and pick a server.

| Feature | Status | Notes |
|---|---|---|
| Login server | ✅ Supported | Sign in through OpenSRO or a server running OpenFilter. |
| Login messages | ✅ Supported | See why login failed, how many attempts remain, or when a ban ends. |
| Server list | ✅ Supported | Check server status and player counts before joining. |
| Account registration | ✅ Supported | Create an account from the login screen. |
| 3D title screen and intro | ✅ Supported | Fly over the world at startup. Servers can choose the intro, logo and music. |
| Character select | ✅ Supported | Choose from up to four characters on a 3D stage. |
| Character create: China | ✅ Supported | Choose a Chinese character and adjust height and build. |
| Character create: Europe | ✅ Supported | Customize a European character’s appearance. |
| All 52 creatable bodies | ✅ Supported | Choose from all 52 original character models. |
| Character delete and restore | ✅ Supported | Restore a deleted character within seven days. |
| Exit and Restart countdown | ✅ Supported | Logout takes 5 seconds by default, or 60 with trade goods. Click the ground to cancel. |
| Name checks | ✅ Supported | Character and guild names follow the server’s naming rules. |
| Retail login, both ways | ✅ Supported | OpenSRO and the original game can each reach character selection on the other’s servers. |
| Account bans | ✅ Supported | See the reason and expiry for temporary or permanent bans. |
| Account PIN (Character Lock) | ✅ Supported | Protect character selection with a four-digit PIN, a shuffled keypad and locks after five wrong entries that grow from 30 minutes to 24 hours. |
| PC limit and device bans | ✅ Supported | Set account limits per PC or block a device. Device IDs are optional and can be spoofed. |

## World & movement

Explore the world on foot, by mount or through teleport gates.

| Feature | Status | Notes |
|---|---|---|
| Terrain, objects and region streaming | ✅ Supported | Travel between regions without loading screens. |
| Click-to-walk | ✅ Supported | Click the ground to walk to that spot. |
| Other players' movement | ✅ Supported | Watch players and pets cross bridges or walk beneath them. The server checks routes and heights on mapped outdoor paths. |
| Sky-click run | ✅ Supported | Click the sky to keep running in that direction. |
| Keyboard (arrow keys) movement | ✅ Supported | Use the arrow keys to run and turn. |
| Trace (follow a player) | ✅ Supported | Follow another player from the right-click menu, Actions or a hotbar. |
| Walk/run toggle and sitting | ✅ Supported | Switch between running, walking and sitting. |
| Movement animation | ✅ Supported | Walk and run animations ease into each other. |
| Collision | 🟡 Partial | Walls and buildings block movement, but some routes still have collision issues. |
| Dungeons: Donwhang Cave and Qin-Shi Tomb | ✅ Supported | All six Qin-Shi floors and Donwhang Cave have dungeon minimaps. Qin-Shi rooms use baked lighting and animated pools. Click the Snake Gate on B4 to enter B5. |
| Qin-Shi Tomb event: Medusa | ✅ Supported | Twice a day (10:59 and 13:59 server time) the Snake Gate opens for ten minutes onto the event. Defeat the four guardians and the Flame Master on B5, clear an area of B6, then fight Medusa. |
| Instanced dungeons | 🟡 Partial | Forgotten World has private instances. Several other dungeons remain closed. |
| Town teleport gates | ✅ Supported | Choose a destination at the gate and pay the fare. |
| Teleport NPCs (ferries, tunnels) | ✅ Supported | Talk to an NPC to take a ferry, boat or tunnel. |
| Return scroll | ✅ Supported | Use a scroll to return to your chosen town. |
| Reverse return scroll | ✅ Supported | Return to your last recall point, your death location or a spot on the world map. |
| Arrival guard | ✅ Supported | Stay hidden while loading and protected for six seconds after arrival. |
| Saved position on logout | ✅ Supported | Servers can save your logout position. Recall and death points are always saved. |
| Minimap | ✅ Supported | Find NPCs, monsters, party members, quests, uniques, pets and mounts. |
| World map | 🟡 Partial | Explore cities and dungeon floors, and look up towns, fields, dungeons and monsters in the guide at its left edge. Marker tips are missing. |
| Time of day | ✅ Supported | Watch daylight fade, lanterns light up and the sky change through the night. |
| Weather (rain, snow) | ✅ Supported | Rain and snow come and go by region when the server enables weather. |
| Fog and water | ✅ Supported | See fog and animated water. Reflections are optional. |
| Seasonal decorations | ✅ Supported | Celebrate Christmas, Halloween, summer, Lunar New Year and the China open beta. |

## NPCs

Talk to merchants, store your gear and pick up quests.

| Feature | Status | Notes |
|---|---|---|
| NPC spawns and models | ✅ Supported | Find familiar NPCs and props, including the storage keeper’s chest. |
| NPC facing | 🟡 Partial | Most NPCs face the original direction. 27 still use a fallback. |
| NPC talk window | ✅ Supported | Talk to NPCs to see their services. |
| NPC shops | ✅ Supported | Browse 30 items per page, buy back items or Ctrl+click to sell quickly. |
| Storage (warehouse) | ✅ Supported | Store items and gold for other characters on your account. |
| Repair NPCs | ✅ Supported | Repair one item or check the total cost before repairing everything. |
| Quests | 🟡 Partial | Complete 671 of 696 quests, including party, timed and job quests, captures, places to visit, scenes, companions and fights in a quest's own world. |
| Guild manager NPC | 🟡 Partial | Manage members, storage and guild upgrades. War rewards are missing. |
| Test Items NPC | ✅ Supported | On enabled servers, get free +12 full-blue gear, stones and elixirs in Jangan. |
| Test Items NPC: level-101 Nova | ✅ Supported | Equip Seal of Nova gear at level 101. |
| Test Items NPC: +12 full-blue listing | ✅ Supported | Preview the exact stats and blue options before taking a piece. |

## Monsters

Hunt field monsters, party mobs and uniques.

| Feature | Status | Notes |
|---|---|---|
| Field spawns from nests | ✅ Supported | Field monsters and uniques spawn from roughly 10,000 nests. The server checks for walls and places monsters on the walkable floor when navigation data is available. |
| Respawn timing | ✅ Supported | Each nest's own retail respawn window |
| Monster models and animations | ✅ Supported | Monsters idle, walk, attack and die with their original animations. |
| Wander, chase and leash | ✅ Supported | Monsters roam, chase you and return home if pulled too far. |
| Aggro on sight | ✅ Supported | Aggressive monsters attack nearby players. Their detection range is approximate. |
| Linked aggro | ✅ Supported | Nearby monsters can join the fight when a party member attacks. |
| Threat / hate retarget | ✅ Supported | Monsters can switch to the player dealing the most damage. |
| Monster skills | ✅ Supported | Dodge monster attacks that hit players in circles, lines and chains. |
| Field uniques | ✅ Supported | Hunt STR and INT versions of seven field bosses. Your higher base stat determines which you can attack. Equal stats qualify for both. |
| Unique rotation | ✅ Supported | Uniques return at different spawn points within their usual time windows. |
| Unique notices | ✅ Supported | See when a unique appears and who defeats it. |
| Unique minimap sign | ✅ Supported | Uniques show their own sign on the minimap |
| Champions, giants, elites | ✅ Supported | Tougher monsters have more HP. Check their rank in the target window. |
| Party monsters | ✅ Supported | Party monsters have ten times the HP and a party label. |
| Dungeon monsters | 🟡 Partial | Some dungeons still need more monster spawns. |
| Item and gold drops | ✅ Supported | Monsters drop gold, gear, potions, elixirs and stones by their level. Ordinary drops are reserved for 30 seconds and expire after three minutes, including in instances. |
| EXP and SP rewards | ✅ Supported | Retail damage-share formulas with level-difference scaling |

## Combat

Fight monsters, challenge other players and unleash Berserk.

| Feature | Status | Notes |
|---|---|---|
| Auto-attack | ✅ Supported | Click once to keep attacking. You and nearby players see timed attacks on monsters start as the weapon winds up. Weapon mastery boosts normal attacks on Chinese weapons, staffs and rods. |
| Skill attacks | ✅ Supported | Queue one follow-up during an attack skill and change it before it starts. Click the ground mid-attack to walk off as soon as it finishes, without losing any hits. A queued attack on another monster survives a combo kill or knockback out of reach. Area attacks and combos can hit enemy players and monsters together. |
| Self and party buffs | ✅ Supported | Track party buffs and debuffs beside your portrait. Share Bard music with nearby allies. |
| Status effects | ✅ Supported | Freeze, poison, stun or curse enemies. Plant a delayed bomb or keep dealing damage with a Warlock link. |
| Imbues and passives | ✅ Supported | Add elemental damage to weapon hits. Lightning can jump to a second enemy. |
| Passive skills | ✅ Supported | Boost range, damage, recovery and defenses as you learn new ranks. |
| Heals | ✅ Supported | Heal allies, restore mana or recover HP from enemies with Warlock Life Drain. |
| Critical, block, evade | ✅ Supported | Block or dodge hits. Guard and reflect physical and magical damage separately. |
| Damage numbers | ✅ Supported | See damage, critical hits, blocks and resists as they happen. |
| Knockdown and knockback | ✅ Supported | Knock an enemy down and close in for a Bicheon follow-up, including in PvP. |
| Death and resurrection | ✅ Supported | Revive in town or on the spot through level 10. |
| Resurrection skill | ✅ Supported | Accept or decline another player’s resurrection spell. |
| Resurrection scroll | ✅ Supported | Revive using a scroll from your bag or hotbar. |
| PK / murder / Cape PvP | ✅ Supported | Pick a cape color from the Action window to join Free PvP. |
| Berserk | ✅ Supported | Fill five orbs and press Tab for double speed and damage. A title unlocks blue Berserk and damage absorption. |
| Combined Berserk | ✅ Supported | Two players in blue Berserk within 20 m deal 2.3× damage when the party shares EXP and items. |
| Berserk potions | ✅ Supported | Berserk potion and Energy of Life work |
| Stealth, detection, transforms, traps | ✅ Supported | Go invisible, detect hidden players, copy an outfit or set traps. The server hides your movement from players who can’t detect you. |

## Skills & masteries

Build a Chinese or European character with skill points.

| Feature | Status | Notes |
|---|---|---|
| Skill window | ✅ Supported | Retail layout with weapon/force tabs, mastery tabs and practice box |
| Mastery leveling | ✅ Supported | Spend SP on masteries. The cap is 330 for China and twice your level for Europe. |
| Learning skills | ✅ Supported | Learn and level skills with SP earned from kills |
| Chinese masteries | ✅ Supported | Learn all seven masteries. Dash with Ghost Walk and click ahead to keep moving after the pause. Summon a Pacheon hawk or use Snow Shield to absorb damage with MP. |
| European masteries | 🟡 Partial | Force enemies to target your Rogue with Scorn, share damage or chain heals. Rogue mask creation and some pet interactions are still missing. |
| Skill tooltips | ✅ Supported | See damage, effects, costs and equipment requirements for each skill level. |
| Skill cooldowns | ✅ Supported | Server-enforced, including shared cooldown groups |
| Cooldown overlay | ✅ Supported | See shared cooldowns count down together on your hotbars and in the skill window. |
| Buffs kept over relog | ✅ Supported | Item buffs pause while offline. Cast buffs end when you log out. |
| Skill withdraw | ✅ Supported | Use a Resuscitation potion and gold to unlearn skills and recover 80% of the SP. |

## Items

Equip, enhance and customize your gear.

| Feature | Status | Notes |
|---|---|---|
| Inventory window | ✅ Supported | Drag and swap items across 96 inventory slots. |
| Stacking, merging, splitting | ✅ Supported | Merge or split stacks. Servers can set different limits by item category. |
| Equipment and paper doll | ✅ Supported | Try on equipment in a live 3D preview. Other players see changes immediately. |
| Item requirements | ✅ Supported | Unmet level, race, gender and mastery requirements appear in red. |
| Item tooltips | ✅ Supported | Check stats, enhancements, blue options and durability. Scroll long tooltips with the mouse wheel. |
| Pick up drops | ✅ Supported | Click a drop or press G to collect the nearest available item or gold. |
| Drop items on the ground | ✅ Supported | Confirm before dropping an item from your bag. |
| Durability and broken items | ✅ Supported | Broken gear loses its bonuses until repaired. |
| Alchemy +N (elixirs) | ✅ Supported | Enhance gear with elixirs and lucky powder. Failed attempts can destroy it. |
| Equipment wear toggle | ✅ Supported | Wear is on by default. Servers can disable combat wear and new reinforcement penalties. |
| Alchemy window | 🟡 Partial | Use regular elixirs, advanced elixirs and stones. Some tabs are incomplete. |
| Magic options (blues) | ✅ Supported | Find equipment with blue bonuses and see them in the tooltip. |
| Sockets | ✅ Supported | Make sockets in 11th degree weapons and chest armor, set stones in them and take them out. Worn stones give passive bonuses or skills to use. |
| Seal of Star/Moon/Sun/Nova items | ✅ Supported | Equip sealed gear and spot it by the spinning star on its icon. |
| Seal effects | ✅ Supported | Star, Moon, Sun and Nova gear each have a distinct effect. |
| Plus glows | ✅ Supported | Weapons and shields glow at +3 and +5 through +14, with sparkles at +8. Armor stays unlit. |
| HP/MP potions and vigors | ✅ Supported | Restore health, mana or both with potions and vigors. |
| Cure pills | ✅ Supported | Universal and purification pills cure statuses |
| Auto potion | ✅ Supported | Set automatic HP, MP and cure thresholds. Your character keeps them between sessions. |
| Item cooldowns | 🟡 Partial | Track shared cooldowns in your bag and on hotbars. Some special items lack timers. |
| Speed scrolls and drugs | ✅ Supported | Boost movement speed with one scroll or drug at a time. |
| Composite items | 🟡 Partial | Only Energy of Life scrolls work so far. |
| Avatars | ✅ Supported | Equip hats, outfits, attachments and flags over your gear. |
| Avatar magic options | ✅ Supported | Ask the blacksmith to add free blue bonuses to avatar gear. |
| Devil’s Spirit and Angel’s Spirit | ✅ Supported | Transform with an awakened Spirit for a new outfit, stance and glowing aura. |

## Economy

Trade directly, open a stall or shop through the stall network.

| Feature | Status | Notes |
|---|---|---|
| Buy and sell at NPCs | ✅ Supported | Buy, sell and recover recently sold items. |
| Storage gold | ✅ Supported | Deposit and withdraw gold in the warehouse |
| Exchange (player trade) | ✅ Supported | Trade items and gold directly. Both players confirm before the trade completes. |
| Player stalls | ✅ Supported | Open a stall with a custom greeting and sell up to 10 items at your own prices. |
| Stall network | ✅ Supported | Press F in town to compare stall prices, inspect items and buy directly. |
| Consignment | ✅ Supported | Sell while you are away through the Consignment Merchant in Jangan, Hotan and Constantinople: search, buy, collect the gold, and the ticket for more places |
| Item mall (silk) | ✅ Supported | Press F10 to browse, search, preview and buy items with silk. |
| Item mall items | ✅ Supported | Shop for avatars, pets, mounts, tickets, skill resets and D17, D18 or D21 gear appearances. |
| Item chest | ✅ Supported | Claim overflow purchases under the minimap. Take All updates your bag immediately. |
| Guild storage | ✅ Supported | Share items through the guild manager’s storage. Alt+click moves an item in or out. |

## Social

Find a party, start a guild or train apprentices.

| Feature | Status | Notes |
|---|---|---|
| Chat channels | ✅ Supported | All, whisper, party, guild, union, academy and global chat |
| GM notices | ✅ Supported | Notice banners from GMs |
| Chat window | ✅ Supported | Switch between five chat tabs or open the combined chat window. |
| Party | ✅ Supported | Invite or remove members. Your party survives a disconnect. |
| Party EXP and item sharing | ✅ Supported | Choose how your party shares experience and loot. |
| Party HUD | ✅ Supported | Track party members’ HP, MP and positions on both maps. |
| Party matching | ✅ Supported | List a party, find a group or respond to join requests. |
| Guild creation | ✅ Supported | Create a guild at the guild manager |
| Guild invites | ✅ Supported | Invite a selected player from the guild window. |
| Guild ranks and permissions | ✅ Supported | Choose who can invite members, manage storage or post notices. |
| Guild window | ✅ Supported | See who’s online, check ranks and contributions, and read guild notices. |
| Guild names over characters | ✅ Supported | Show guild names and personal titles above characters. |
| Guild points and levels | ✅ Supported | Earn and donate guild points to unlock higher guild levels. |
| Guild leader vote | ✅ Supported | Start a leadership vote after the guild master has been away for 45 days. |
| Guild recall | ✅ Supported | Level 5 guild masters can summon members from town once an hour. |
| Guild emblems | 🟡 Partial | Display guild and union emblems above members’ names. |
| Guild war | ✅ Supported | Declare war on another guild and fight its members. |
| Union | ✅ Supported | Form an alliance of up to eight guilds. |
| Friends list | ✅ Supported | Add friends by name and see who is online. |
| Mail / letters | ✅ Supported | Send, read, reply to and delete letters, even when the recipient is offline. |
| Block list | ✅ Supported | Block whispers from up to 20 players. |
| Academy | ✅ Supported | Start an academy at level 60, recruit apprentices, post notices and earn honor points. |
| Emotes | ✅ Supported | Seven retail emotes from the action window |

## Job / trade

Run a caravan, guard the route or steal the goods.

| Feature | Status | Notes |
|---|---|---|
| Trader, hunter, thief jobs | ✅ Supported | Join a job guild, choose an alias and check weekly rankings. |
| Job suits | ✅ Supported | Show your alias, rank and job title in a suit. Take it off to show your name and guild again. |
| Trade goods and specialty runs | ✅ Supported | Load a caravan, travel to another town and sell at changing local prices. |
| Job PvP | ✅ Supported | Defend the caravan as a hunter or trader, or attack it as a thief outside town. |
| Safe trade | ✅ Supported | Up to eight one-star runs of normal goods per day are protected from player thieves. |
| NPC thieves and hunters | ✅ Supported | NPC thieves and hunters can appear during trade runs outside town. |

## Pets & mounts

Travel faster and bring a companion to fight or collect loot.

| Feature | Status | Notes |
|---|---|---|
| Ability (pickup) pets | ✅ Supported | Choose what your pet collects. It retries interrupted pickups and keeps collecting in dungeons. A pet stuck behind a wall comes back to you. |
| Growth and fellow pets | ✅ Supported | Name and feed your companion, fight together and level it up. A pet stuck behind a wall comes back to you. |
| Horses and rides | ✅ Supported | Ride horses, tigers, beetles, ostriches and other mounts. |
| Pet controls | ✅ Supported | Manage pet commands, inventory, feeding, potions and revival. Dismissed pets, mounts and trade transports fade away over 1.5 seconds. |
| Trade transports | ✅ Supported | Haul one stack of goods. A transport can get stuck on walls and trees, and you cannot walk on without it. The cargo drops if it dies or is dismissed. |

## Events / special

Explore Forgotten World and check which events are still missing. The Survival Arena is not listed: this version of the game never had it.

| Feature | Status | Notes |
|---|---|---|
| Fortress war | 🟡 Partial | The war is fought every day. Tax, hiring staff and the guild notice work, and guilds can sign up. Players enter through the gates in the field; in a war only those with a part in it, and attackers wait five minutes after a capture. The battle works too: gates, guard towers and the fortress heart can be destroyed, rival guilds fight each other, kills earn battle ranks, skill experience and scrolls, and the guild that takes the heart gets the fortress. The holder is rewarded at the war's end. Damaged towers burn and smoke. Damage stays until it is repaired, and the combat assistant's window repairs and upgrades gates and towers. The fortress's blacksmith makes items for the holding guild. Guilds call guards, plant flags, build barricades and a headquarters where their dead come back, and use repair kits and shock bombs. The holder posts guards in peace, its officers open and shut the gates at their pulleys, and the guild's master gives members positions for the war. The manager sells blessing buffs and opens the Cave of Discipline, a dungeon for the holding guild. The fortress clerks in the towns sell siege hammers and axes. Killed defenders come back at the Gate of Resurrection, and the action window takes a member back to the fortress. The battle record and what guilds built are kept across a server restart. The mark over fighters cannot be switched off yet, and a few of the original's details are missing. |
| Capture the flag | ✅ Supported | Sign up with Event So-Ok from level 20, at 8:00, 20:00 and 22:00 server time. Win the key, open your door and plant the flag on your own pole. |
| Battle arena | ✅ Supported | Sign up with the Arena Manager from level 20, alone, as a party, a guild or in a job suit. Fight for points or flags and trade the coins in Hotan. |
| Jupiter temple | 🟡 Partial | Enter at level 110 through the gate in Eastern Europe, three times a day for each version, without a job suit. Choose the Hall of Worship or the Zealots Hideout, alone or in a party. Its quests and one shop are missing. |
| Job temple | 🟡 Partial | Enter from level 105 with a job suit on. The rooms open twice a day, always to every job. Haroeris and Seth change shape and skills as they lose health. |
| Pharaoh's tomb (King's Valley) | ✅ Supported | Enter from level 100 in a party of two to eight, without a job suit, twice a day for each difficulty. The party master picks beginner, intermediate or advanced. |
| Legendary Roc | ✅ Supported | The gate on Roc Mountain opens on Mondays at 15:30 server time for ten minutes, from level 80, with the key from the Roc quests. Break the seal stones, watch Roc arrive, then fight him. |
| Holy Water Temple | 🟡 Partial | Walk there from the King's Valley gate and hunt its monsters. Its own quests are unverified. |
| Alexandria | 🟡 Partial | Explore the town, meet NPCs and shop. Other content is unverified. |
| Forgotten World | ✅ Supported | Open a Dimension Hole to enter Togui Village, Flame Mountain or the Wrecked Ship. |

## UI / HUD

Scale the HUD for high-DPI displays, customize hotbars and track quests, buffs and party members.

| Feature | Status | Notes |
|---|---|---|
| High-DPI scaling | ✅ Supported | Choose UI Scale in the Video tab to enlarge menus, chat and the HUD on modern displays. Only sizes that fit your window are shown. |
| Hotbar | ✅ Supported | Switch between four pages with F1–F4. Use skills, items or gear from a slot. |
| Drag to hotbar | ✅ Supported | Drag skills, actions and items onto a bar, then swap or clear slots. |
| Additional quick slot bars | ✅ Supported | Move, rotate, collapse or make extra bars transparent. Use Space or Alt with number keys. |
| Saved hotbar | 🟡 Partial | Each character’s layout is saved on this PC only. |
| Character window | ✅ Supported | See how buffs change your combat stats and spend points on Strength or Intelligence. |
| Player info (HP/MP/Berserk) | ✅ Supported | Track HP, MP and Berserk orbs beside your portrait. |
| Buff bar | ✅ Supported | Hover for bonuses and time left. Right-click to cancel eligible buffs. |
| Target window with buffs | ✅ Supported | See the target’s HP and rank. Hover over status icons for details. |
| Quest window | 🟡 Partial | Track objectives and locate quest areas on the map. Timed quests show the time left. Some counts are missing. |
| System message window and banners | ✅ Supported | System messages, notice banners and area names |
| Action window | ✅ Supported | Sit, switch movement modes, use emotes or start a trade. |
| Right-click player menu | ✅ Supported | Right-click another player to whisper, trade, invite, add a friend or follow. |
| NPC talk and message boxes | 🟡 Partial | Some conversations still use a different layout. |
| Option window: Video | ✅ Supported | Adjust graphics presets, brightness and viewing distance. |
| Option window: Audio | ✅ Supported | Volume sliders |
| Option window: Key Map | ✅ Supported | Select an action and press a new key to rebind it. |
| Option window: Setting (Game) tab | 🟡 Partial | Hide names, refuse whispers and requests, show state bars and more. Two rows are still inactive. |
| Collection book | ✅ Supported | Collect the Forgotten World’s 32 talismans, read their stories and finish their quests. |
| Option window: Extra Settings | ✅ Supported | Toggle the ping and FPS display, trade portraits and exchange log. |
| Keybinds | ✅ Supported | Customize 33 shortcuts and the stall network key. Settings stay on your PC. |
| Escape menu and Help window | ✅ Supported | Open settings, browse help, return to login or exit the game. |
| Game cursors | ✅ Supported | The pointer changes when you hover over targets and objects. |
| Debug panel and tester console | ✅ Supported | Shift+F3 panel and /help chat commands for bug reports |

## Graphics & effects

Adjust lighting, animations and spell effects.

| Feature | Status | Notes |
|---|---|---|
| Character models | ✅ Supported | See other players’ character models, outfits and equipment. |
| Equipment visuals | ✅ Supported | Worn weapons and armour drawn on every character |
| Particle effects (EFP) | ✅ Supported | Spells, projectiles and impacts use the original visual effects. |
| Effects stay on moving bodies | ✅ Supported | Effects follow their holder at any frame rate |
| Lighting and shadows | ✅ Supported | Shadows follow the sun. Choose how much detail to show. |
| Bloom and ambient occlusion | ✅ Supported | Adjust bloom and ambient shading. |
| Trees, foliage and map objects | ✅ Supported | Animated scenery includes trees, foliage and buildings. |
| Placed object effects | ✅ Supported | See fountain spray, waterfall mist and other effects across the world. |
| Fade-in of characters | ✅ Supported | Players and monsters fade in over two seconds. |
| Berserk look | ✅ Supported | Your name and guild rise with your character during Berserk. |
| Camera shake | ✅ Supported | Heavy skills can shake the camera on impact. |
| Cloth and hair (Dynamic Animation) | ✅ Supported | Turn on animated hair, robes, wings, capes and flags in Video settings. |
| Worn item effects | ✅ Supported | See glowing talismans, spinning ornaments and moving wings. |
| Crowd rendering | ✅ Supported | The graphics card animates crowds of characters. |
| Level of detail and culling | 🟡 Partial | Objects outside the view are skipped. Distant models still use full detail. |

## Audio

Hear regional music, ambient sounds and combat effects.

| Feature | Status | Notes |
|---|---|---|
| Zone music | ✅ Supported | Music changes by region. Christmas adds carols in town and outdoors, and Halloween adds town music. |
| Ambient sounds | ✅ Supported | Hear the sounds of each region. |
| Combat and skill sounds | ✅ Supported | Swings, hits and skill sounds |
| Footsteps and voices | ✅ Supported | Footsteps change with the surface. Characters react to hits and death. |
| Volume controls | ✅ Supported | Per-channel volume in the Audio tab |

## OpenFilter

OpenFilter is an optional web panel and proxy for OpenSRO servers.

| Feature | Status | Notes |
|---|---|---|
| In-game menu and rankings | ✅ Supported | Open the server menu under the minimap to check job rankings. |
| Category stack limits | ✅ Supported | Set stack sizes by item category. Other categories keep their usual limits. |
| Durability controls | ✅ Supported | Turn equipment wear on or off without changing current durability. |
| Weather controls | ✅ Supported | Enable or disable regional rain and snow. |
| Seasonal event schedules | ✅ Supported | Switch decorations on or off, or schedule start and end dates for each event. |
| Minimap button layout | ✅ Supported | Arrange shortcuts in two columns below the compass. |
| Rates and restrictions | ✅ Supported | Change EXP, gold and drop rates, block skills or items and set cooldowns. |
| Scheduled notices | ✅ Supported | Send a server announcement now or repeat it on a schedule. |
| Player moderation | ✅ Supported | Kick, mute or ban players from the panel. |
| Connection limits | ✅ Supported | Cap connections per address and restrict simultaneous logins. |
| Chat filters | ✅ Supported | Filter words and set message length limits. |
| Automatic rewards | ✅ Supported | Award silk or items for leveling up, killing uniques or enhancing gear. |

<details>
<summary>See OpenFilter screenshots</summary>

![Set a stack limit for HP potions](docs/openfilter/filter-stacks.webp)

![Turn off equipment wear](docs/openfilter/filter-wear.webp)

![Schedule Christmas decorations](docs/openfilter/filter-season.webp)

</details>

## Server / ops

Run a server and manage players, rewards and rules.

| Feature | Status | Notes |
|---|---|---|
| Postgres persistence | ✅ Supported | Save characters, gear, skills, quests, storage, guilds and friends. |
| Docker Compose setup | ✅ Supported | Start the server and database with one command. |
| Server auto-update | ✅ Supported | Check for updates automatically and roll back if the new server fails to start. |
| Max players | ✅ Supported | Defaults to 10,000 players. Adjust the player limit in OpenFilter or with `-max-players`. |
| Rates | ✅ Supported | Tune EXP, SP, party rewards, gold, drops and Berserk gain up to 1,000×. |
| Server rules | ✅ Supported | Set level requirements, cooldowns, job limits and other gameplay rules. |
| Control API | ✅ Supported | Connect optional tools such as OpenFilter to manage a running server. |
| Control API grants and game events | ✅ Supported | Send players messages, items and currency. Track milestones such as level-ups and unique kills. |
| Control API reads | ✅ Supported | Look up characters, guilds and inventories, including offline players. |
| Control API admin changes | ✅ Supported | Adjust a character’s level, experience, skill points and gold. |
| Scoped rules | ✅ Supported | Restrict skills, items, trades or PvP in specific areas. |
| GM commands | ✅ Supported | Teleport, give items, level, spawn, notices and more |
| GM kick and ban commands | ✅ Supported | Kick a player or block and unblock accounts. |
| Original client in the world | ❌ Not yet | Original clients can reach character selection only. |
| Crowd performance | 🔧 In progress | Large-crowd performance is still being tested. |

## Plugins & customization

Customize game data, branding and asset packs.

| Feature | Status | Notes |
|---|---|---|
| Server plugins | ❌ Not yet | Planned support for server extensions. |
| Client plugins | ❌ Not yet | Planned support for custom client windows and actions. |
| Plugin API and SDK | ❌ Not yet | Tools and documentation for plugin developers are planned. |
| Data-driven game tables | ✅ Supported | Customize items, monsters, skills, shops, teleports and quests through data files. |
| Server options | ✅ Supported | Choose which gameplay systems your server runs. |
| Custom NPCs | 🟡 Partial | The Test Items NPC is built in. Loading custom NPCs is still planned. |
| Asset packs (.pk3) | ✅ Supported | Add custom content with .pk3 packs while keeping the original archives intact. |
| Client server list | ✅ Supported | Customize the server list, addresses and login screen. |

## Bots

Automate hunting and town trips where the server allows it.

| Feature | Status | Notes |
|---|---|---|
| External Bot | ✅ Supported | Run oBot without the game client on servers that allow it. |
| Macro Bot | ✅ Supported | Set up automatic hunting, skills, potions, pickup, party play and trips to town. |
| Map travel and training | ✅ Supported | Left-click for Go Here or right-click to set a training spot, including on your current dungeon floor. Free walk-in portals work within a map. Change floors manually. |
| Declared bots and the bot policy | ✅ Supported | Allow declared bots, limit them or allow only the built-in bot. Undeclared bots can go undetected. |
| Bot bridge (a bot program beside the client) | ✅ Supported | Connect a local bot to the client when both the player and server allow it. |
| Built-in bot (oBot inside the client) | ✅ Supported | Fight first and pick up one nearby drop between kills. Edit a hunting profile in game and track kills, EXP, gold, loot and deaths per hour. |
| Practice fortress war | ✅ Supported | Server owners can have guilds of bots fight a whole fortress war on a test server (`swarm war`) and read what happened. |

## Client platforms

Play on Windows, Linux or macOS with your own game files.

| Feature | Status | Notes |
|---|---|---|
| Windows | ✅ Supported | Download the 64-bit Windows build for Windows 10 or newer. |
| Linux | ✅ Supported | Download the 64-bit Linux build for systems with glibc 2.34 or newer. |
| macOS | ✅ Supported | Download the native build for Apple silicon Macs. It draws with Metal and must be allowed once in Privacy & Security. Intel Macs aren’t supported. |
| DirectX 12 renderer (Forward+) | ✅ Supported | The usual Windows renderer. Some Intel graphics start with Vulkan. |
| Vulkan renderer (Forward+) | ✅ Supported | The default on Linux and an option on Windows. |
| OpenGL renderer (Compatibility) | ✅ Supported | Use OpenGL if DirectX 12 and Vulkan are unavailable. |
| Black 3D view notice | ✅ Supported | If the world renders black, the game offers to switch to OpenGL at the next start. |
| Auto-updater | ✅ Supported | Check for new releases at startup and choose whether to update. |
| Bring your own game files | ✅ Supported | Use your own Data, Map and Media archives in the pk2 folder. |

# Current Features Supported

Client **v0.1.925**, updated 2027-01-02.

**Legend:** ✅ Supported · 🟡 Partial · 🔧 In progress · ❌ Not yet · 🆕 merged on `dev`, ships in the next release

## Summary

| Area | ✅ | 🟡 | 🔧 | ❌ | Total |
|---|--:|--:|--:|--:|--:|
| [Account & login](#account--login) | 18 |  |  |  | 18 |
| [World & movement](#world--movement) | 24 |  |  |  | 24 |
| [NPCs](#npcs) | 11 |  |  |  | 11 |
| [Monsters](#monsters) | 17 |  |  |  | 17 |
| [Combat](#combat) | 18 |  |  |  | 18 |
| [Skills & masteries](#skills--masteries) | 10 |  |  |  | 10 |
| [Items](#items) | 25 |  |  |  | 25 |
| [Economy](#economy) | 10 |  |  |  | 10 |
| [Social](#social) | 29 |  |  |  | 29 |
| [Job / trade](#job--trade) | 6 |  |  |  | 6 |
| [Pets & mounts](#pets--mounts) | 5 |  |  |  | 5 |
| [Events / special](#events--special) | 10 |  |  |  | 10 |
| [UI / HUD](#ui--hud) | 25 |  |  |  | 25 |
| [Graphics & effects](#graphics--effects) | 16 |  |  |  | 16 |
| [Audio](#audio) | 5 |  |  |  | 5 |
| [OpenFilter](#openfilter) | 17 |  |  |  | 17 |
| [Server / ops](#server--ops) | 17 |  |  |  | 17 |
| [Plugins & customization](#plugins--customization) | 7 | 1 |  |  | 8 |
| [Bots](#bots) | 7 |  |  |  | 7 |
| [Launcher](#launcher) | 13 |  |  |  | 13 |
| [Client platforms](#client-platforms) | 9 |  |  |  | 9 |
| **All** | 299 | 1 | 0 | 0 | 300 |

## Biggest gaps

- Client plugins can’t add their own windows yet.
- Fortress War has been played from start to finish by bot guilds, but not yet by player guilds.

## Notes

- Monster AI, aggro, combat and player death are off by default. The public server enables all four.
- The Test Items NPC is a server option (TRUESRO_TEST_ITEMS_NPC), off by default.

## Account & login

Create a character and pick a server.

| Feature | Status | Notes |
|---|---|---|
| Login server | ✅ Supported | Sign in through TrueSRO or a server running OpenFilter. |
| Login messages | ✅ Supported | See why login failed, how many attempts remain, or when a ban ends. |
| Lost connections | ✅ Supported | If your connection drops or the game freezes, log in again after 30 seconds. |
| Server list | ✅ Supported | See how busy each server is before joining. Crowded and FULL appear in red. |
| Account registration | ✅ Supported | Create an account from the login screen. |
| Languages | ✅ Supported | Play in English, Arabic, German, Spanish, Korean or Turkish, TrueSRO's own windows, messages and help included, and the macro understands names in all six. Click the globe on the login screen to change it. |
| 3D title screen and intro | ✅ Supported | Fly over the world at startup. Servers can choose the intro, logo and music. |
| Character select | ✅ Supported | Choose from up to four characters on a 3D stage. |
| Character create: China | ✅ Supported | Choose a Chinese character and adjust height and build. |
| Character create: Europe | ✅ Supported | Customize a European character’s appearance. |
| All 52 creatable bodies | ✅ Supported | Choose from all 52 original character models. |
| Character delete and restore | ✅ Supported | Restore a deleted character within seven days. |
| Exit and Restart countdown | ✅ Supported | Logout takes 5 seconds by default, or 60 with trade goods. Click the ground to cancel. |
| Name checks | ✅ Supported | Character and guild names follow the server’s naming rules. |
| Retail login, both ways | ✅ Supported | TrueSRO and the original game can each reach character selection on the other’s servers. |
| Account bans | ✅ Supported | See the reason and expiry for temporary or permanent bans. |
| Account PIN (Character Lock) | ✅ Supported | Set a four-digit PIN. Five wrong guesses lock character selection for 30 minutes to 24 hours. |
| PC limit and device bans | ✅ Supported | Set account limits per PC or block a device. Device IDs are optional and can be spoofed. |

## World & movement

Explore the world on foot, by mount or through teleport gates.

| Feature | Status | Notes |
|---|---|---|
| Terrain, objects and region streaming | ✅ Supported | Travel between regions without loading screens. |
| Click-to-walk | ✅ Supported | Click the ground to walk to that spot. |
| Other players' movement | ✅ Supported | See players and pets cross bridges or pass underneath. |
| Sky-click run | ✅ Supported | Click the sky to keep running in that direction. |
| Keyboard (arrow keys) movement | ✅ Supported | Use the arrow keys to run and turn. |
| Trace (follow a player) | ✅ Supported | Follow a player from the right-click menu, Actions or a hotbar. Your current attack finishes first. |
| Walk/run toggle and sitting | ✅ Supported | Switch between running, walking and sitting. |
| Movement animation | ✅ Supported | Walk and run animations ease into each other. |
| Collision | ✅ Supported | Walls, buildings, bridges, stairs, doorways and dungeon rooms stop or carry players, pets and monsters as in the original. So do fortress gates, barricades, towers and dungeon doors. |
| Dungeons: Donwhang Cave and Qin-Shi Tomb | ✅ Supported | Use minimaps in both dungeons. Take the Snake Gate on B4 to reach B5. |
| Qin-Shi Tomb event: Medusa | ✅ Supported | The Snake Gate opens for ten minutes at 10:59 and 13:59 server time. Fight through B5 and B6 to reach Medusa. |
| Instanced dungeons | ✅ Supported | Forgotten World, Medusa, Roc Mountain, the Jupiter temple and the job temple are open. Forgotten World has private instances. |
| Town teleport gates | ✅ Supported | Choose a destination at the gate and pay the fare. |
| Teleport NPCs (ferries, tunnels) | ✅ Supported | Talk to an NPC to take a ferry, boat or tunnel. |
| Return scroll | ✅ Supported | Use a scroll to return to your chosen town. |
| Reverse return scroll | ✅ Supported | Return to your last recall point, your death location or a spot on the world map. |
| Arrival guard | ✅ Supported | Stay hidden while loading and protected for six seconds after arrival. |
| Saved position on logout | ✅ Supported | Servers can save your logout position. Recall and death points are always saved. |
| Minimap | ✅ Supported | Find NPCs, monsters, party members, quests, uniques, pets and mounts. |
| World map | ✅ Supported | Look up towns, dungeons, NPCs and monsters. Hover over an icon for its name. |
| Time of day | ✅ Supported | Watch daylight fade, lanterns light up and the sky change through the night. |
| Weather (rain, snow) | ✅ Supported | Rain and snow come and go by region when the server enables weather. |
| Fog and water | ✅ Supported | Distant terrain fades into the horizon. You can see ruins beneath the Karakoram ice. Water Reflection adds the skyline to the surface. |
| Seasonal decorations | ✅ Supported | Celebrate Christmas, Halloween, summer, Lunar New Year and the China open beta, with event NPCs in town. |

## NPCs

Talk to merchants, store your gear and pick up quests.

| Feature | Status | Notes |
|---|---|---|
| NPC spawns and models | ✅ Supported | Look for light blue names above NPCs, including the storage keepers on their chests. |
| NPC facing | ✅ Supported | NPCs stand and face as their nests say. |
| NPC talk window | ✅ Supported | Talk to NPCs to see their services. |
| NPC shops | ✅ Supported | Browse 30 items per page, buy back items or Ctrl+click to sell quickly. Stay near the NPC while you trade. |
| Storage (warehouse) | ✅ Supported | Store items and gold for other characters on your account. It has five pages, or seven with two expansion items. |
| Repair NPCs | ✅ Supported | Open a smith's or armour seller's shop to repair one item, or check the total cost before repairing everything. |
| Quests | ✅ Supported | Play 671 quests, including party, timed and job quests. A yellow question mark signals a new quest, a gray one an active quest and a yellow exclamation mark a turn-in. Scroll through new quests at level-up and pick a reward when offered a choice. The other 25 quests are unavailable. |
| Guild manager NPC | ✅ Supported | Manage members, storage and guild upgrades, and claim war rewards. |
| Test Items NPC | ✅ Supported | On enabled servers, get free +12 full-blue gear, stones and elixirs in Jangan. |
| Test Items NPC: level-101 Nova | ✅ Supported | Equip Seal of Nova gear at level 101. |
| Test Items NPC: +12 full-blue listing | ✅ Supported | Preview the exact stats and blue options before taking a piece. |

## Monsters

Hunt field monsters, party mobs and uniques.

| Feature | Status | Notes |
|---|---|---|
| Field spawns from nests | ✅ Supported | Monsters and uniques appear at about 12,000 spawn points. |
| Respawn timing | ✅ Supported | Each nest's own retail respawn window. Monsters wander back into a place you keep hunting in. |
| Monster models and animations | ✅ Supported | Monsters use their original animations. Name height follows size and rank, even when wings rise above the name. |
| Wander, chase and leash | ✅ Supported | Monsters roam, chase you and return home if pulled too far. |
| Aggro on sight | ✅ Supported | Aggressive monsters attack nearby players. In mapped dungeons they check walls and floors before attacking. Detection range is approximate. |
| Linked aggro | ✅ Supported | Nearby monsters can join the fight when a party member attacks. |
| Threat / hate retarget | ✅ Supported | Monsters can switch to the player dealing the most damage. |
| Monster skills | ✅ Supported | Monsters attack in circles, lines and chains. Windups, projectiles and individual hits use each skill’s effects. |
| Field uniques | ✅ Supported | Hunt the STR or INT version of seven bosses based on your higher base stat. Equal stats unlock both. |
| Unique rotation | ✅ Supported | Uniques return at different spawn points within their usual time windows. |
| Unique notices | ✅ Supported | See when a unique appears and who defeats it. |
| Unique minimap sign | ✅ Supported | Uniques show their own sign on the minimap |
| Champions, giants, elites | ✅ Supported | Tougher monsters have more HP. Check their rank in the target window. |
| Party monsters | ✅ Supported | Party monsters have ten times the HP and a party label. |
| Dungeon monsters | ✅ Supported | Every open dungeon has its monsters. |
| Item and gold drops | ✅ Supported | Loot depends on monster level. Ordinary drops stay reserved for 30 seconds and vanish after three minutes. |
| EXP and SP rewards | ✅ Supported | Retail damage-share formulas with level-difference scaling |

## Combat

Fight monsters, challenge other players and unleash Berserk.

| Feature | Status | Notes |
|---|---|---|
| Auto-attack | ✅ Supported | Click once to keep attacking. Weapon mastery increases damage on some weapons. |
| Skill attacks | ✅ Supported | Queue your next attack or click the ground to move when the current skill ends. |
| Self and party buffs | ✅ Supported | Track party buffs and debuffs beside your portrait. Share Bard music with nearby allies. |
| Status effects | ✅ Supported | Freeze, poison, stun or curse enemies. Frostbite and Slow reduce running speed. Warlocks can plant delayed bombs. |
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
| Berserk | ✅ Supported | Fill five orbs and press Tab to double speed and damage. A title unlocks blue Berserk. |
| Combined Berserk | ✅ Supported | Two players in blue Berserk within 20 m deal 2.3× damage when the party shares EXP and items. |
| Berserk potions | ✅ Supported | Berserk potion and Energy of Life work |
| Stealth, detection, transforms, traps | ✅ Supported | Go invisible, spot hidden players, copy an outfit or set traps. Attacking, or sending your pet to attack, reveals you. |

## Skills & masteries

Build a Chinese or European character with skill points.

| Feature | Status | Notes |
|---|---|---|
| Skill window | ✅ Supported | Retail layout with weapon/force tabs, mastery tabs and practice box |
| Mastery leveling | ✅ Supported | Spend SP on masteries. The cap is 330 for China and twice your level for Europe. |
| Learning skills | ✅ Supported | Learn and level skills with SP earned from kills |
| Chinese masteries | ✅ Supported | Learn all seven masteries. Use Ghost Walk, cast Snow Shield or summon a hawk. |
| European masteries | ✅ Supported | Learn all six masteries. Draw enemies in, share damage, chain heals, take a monster's shape or mark a player on the map. |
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
| Alchemy +N (elixirs) | ✅ Supported | Enhance gear with elixirs and lucky powder. Avatar Luck increases the success chance. Failed attempts can destroy it. |
| Equipment wear toggle | ✅ Supported | Wear is on by default. Servers can disable combat wear and new reinforcement penalties. |
| Alchemy window | ✅ Supported | Use elixirs and stones, split materials, break equipment, and make stones from tablets. |
| Magic options (blues) | ✅ Supported | Find equipment with blue bonuses and see them in the tooltip. |
| Sockets | ✅ Supported | Add stones to 11th degree weapons and chest armor for bonuses or skills. |
| Seal of Star/Moon/Sun/Nova items | ✅ Supported | Equip sealed gear and spot it by the spinning star on its icon. |
| Seal effects | ✅ Supported | Star, Moon, Sun and Nova gear each have a distinct effect. |
| Plus glows | ✅ Supported | Weapons and shields glow at +3 and +5 through +14, with sparkles at +8. Armor stays unlit. |
| HP/MP potions and vigors | ✅ Supported | Restore health, mana or both with potions and vigors. Items cannot be used while an NPC is open. |
| Cure pills | ✅ Supported | Universal and purification pills cure statuses |
| Auto potion | ✅ Supported | Set automatic HP, MP and cure thresholds. Your character keeps them between sessions. |
| Item cooldowns | ✅ Supported | Track shared cooldowns in your bag and on hotbars. Long ones are still shown after you log in again. |
| Speed scrolls and drugs | ✅ Supported | Boost movement speed with one scroll or drug at a time. |
| Composite items | ✅ Supported | Use Energy of Life scrolls, Premium tickets and other items that hold several effects. |
| Avatars | ✅ Supported | Equip hats, outfits, attachments and flags over your gear. |
| Avatar magic options | ✅ Supported | Ask the blacksmith to add free blue bonuses to avatar gear. |
| Devil’s Spirit and Angel’s Spirit | ✅ Supported | Transform with an awakened Spirit for a new outfit, stance and glowing aura. Its skills go on any hotbar. |

## Economy

Trade directly, open a stall or shop through the stall network.

| Feature | Status | Notes |
|---|---|---|
| Buy and sell at NPCs | ✅ Supported | Buy, sell and recover recently sold items. |
| Storage gold | ✅ Supported | Deposit and withdraw gold in the warehouse |
| Exchange (player trade) | ✅ Supported | Trade items and gold directly. Both players confirm before the trade completes. |
| Player stalls | ✅ Supported | Open a stall with a custom greeting and sell up to 10 items at your own prices. |
| Stall network | ✅ Supported | Press F in town to compare stall prices, inspect items and buy directly. |
| Consignment | ✅ Supported | Sell items while offline through Consignment Merchants in Jangan, Hotan and Constantinople. |
| Item mall (silk) | ✅ Supported | Press F10 to browse, search, preview and buy items with silk. |
| Item mall items | ✅ Supported | Shop for avatars, pets, mounts, tickets, skill resets and D17, D18 or D21 gear appearances. |
| Item chest | ✅ Supported | Claim overflow purchases under the minimap. Take All updates your bag immediately. |
| Guild storage | ✅ Supported | Share items through the guild manager’s storage, with five pages at guild level 5. Alt+click moves an item in or out. |

## Social

Find a party, start a guild or train apprentices.

| Feature | Status | Notes |
|---|---|---|
| Chat channels | ✅ Supported | All, whisper, party, guild, union, academy and global chat |
| GM notices | ✅ Supported | Notice banners from GMs |
| Chat window | ✅ Supported | Switch between five chat tabs or open the combined chat window. A click on a line or in the whisper list starts a whisper. The command list fills in chat commands; party, trade, stall and pet commands can be typed. Lines with blocked words are not sent. Copy and paste with the usual keys; right-click a message to copy it. |
| Safe texts | ✅ Supported | Every text a player sends is checked in one place. Broken, invisible and direction-changing characters are taken out; every language works. |
| Copy and paste | ✅ Supported | In every text box, notices and letters included. Passwords can be pasted but not copied. |
| Emoji | ✅ Supported | The client has its own emoji font, so everyone sees the same ones, the newest included. |
| Speech over heads | ✅ Supported | What players, GMs and quest monsters say stands over their heads for ten seconds. |
| System message filter | ✅ Supported | Choose which kinds of system message are shown. |
| Party | ✅ Supported | Invite or remove members, or appoint a new party master. Your party survives a disconnect. |
| Party EXP and item sharing | ✅ Supported | Choose how your party shares experience and loot. |
| Party HUD | ✅ Supported | Track party members’ HP, MP and positions on both maps. |
| Party matching | ✅ Supported | List a party, find a group or respond to join requests. Click a column to sort. |
| Guild creation | ✅ Supported | Create a guild at the guild manager |
| Guild invites | ✅ Supported | Invite a selected player from the guild window. |
| Guild ranks and permissions | ✅ Supported | Choose who can invite members, manage storage or post notices. |
| Guild window | ✅ Supported | See who’s online, check ranks and contributions, and read guild notices. |
| Guild names over characters | ✅ Supported | Show guild names and personal titles above characters. Player and pet names follow the character sizes in the game files. |
| Guild points and levels | ✅ Supported | Earn and donate guild points to unlock higher guild levels. |
| Guild leader vote | ✅ Supported | Start a leadership vote after the guild master has been away for 45 days. |
| Guild recall | ✅ Supported | Level 5 guild masters can summon members from town once an hour. |
| Guild emblems | ✅ Supported | Display guild and union emblems above members’ names. |
| Guild war | ✅ Supported | Declare war on another guild and fight its members. |
| Helper mark | ✅ Supported | Show others that you are happy to help with a mark over your head. |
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
| Trade goods and specialty runs | ✅ Supported | Load a caravan with the trade calculator, travel to another town and sell at changing local prices. In a party, hunters get a share of a trader's profit and thieves split theirs. Special goods, when the server sells them, have a ten-minute wait between purchases. |
| Job PvP | ✅ Supported | Defend the caravan as a hunter or trader, or attack it as a thief outside town. |
| Safe trade | ✅ Supported | Up to eight one-star runs of normal goods per day are protected from player thieves. |
| NPC thieves and hunters | ✅ Supported | NPC thieves and hunters can appear during trade runs outside town. |

## Pets & mounts

Travel faster and bring a companion to fight or collect loot.

| Feature | Status | Notes |
|---|---|---|
| Ability (pickup) pets | ✅ Supported | Choose which drops your pet collects, even in dungeons. |
| Growth and fellow pets | ✅ Supported | Name, feed and level up a companion that fights beside you. |
| Horses and rides | ✅ Supported | Ride horses, tigers, beetles, ostriches and other mounts. |
| Pet controls | ✅ Supported | Give commands by button, key or chat, manage inventory, feed or revive pets. The charming action makes a pet do a trick. Dismissed pets fade away. |
| Trade transports | ✅ Supported | Haul one stack of goods. Transports can get stuck and drop their cargo if they die or you dismiss them. |

## Events / special

Join team battles, fight for a fortress or explore a dungeon with friends.

| Feature | Status | Notes |
|---|---|---|
| Fortress war | ✅ Supported | Fight daily for your guild. Break through the gates and destroy the fortress heart to take control. The world map shows how the gates and towers are holding. |
| Capture the flag | ✅ Supported | From level 20, sign up with So-Ok at 08:00, 20:00 or 22:00 server time. Win the key and bring the flag home. |
| Battle arena | ✅ Supported | From level 20, see the Arena Manager to fight for points or flags. Trade your Arena Coins in Hotan. |
| Jupiter temple | ✅ Supported | At level 110, enter each wing up to three times a day without a job suit. The camp has a supply shop. |
| Job temple | ✅ Supported | From level 105, enter with a job suit. The rooms open twice daily. Anubis, Isis and Haroeris open to the side whose quests won more reputation, shown in its own window. |
| Pharaoh's tomb (King's Valley) | ✅ Supported | From level 100, bring a party of 2–8 without job suits. Each difficulty allows two runs a day. |
| Legendary Roc | ✅ Supported | From level 80, bring the quest key on Mondays at 15:30–15:40 server time. Break the seals to summon Roc. |
| Holy Water Temple | ✅ Supported | Walk there from the King's Valley gate, hunt its monsters and take its quests. |
| Alexandria | ✅ Supported | Explore the town, shop, trade and take its quests. |
| Forgotten World | ✅ Supported | Open a Dimension Hole to enter Togui Village, Flame Mountain or the Wrecked Ship. |

## UI / HUD

Scale the HUD for high-DPI displays, customize hotbars and track quests, buffs and party members.

| Feature | Status | Notes |
|---|---|---|
| High-DPI scaling | ✅ Supported | Enlarge menus, chat and the HUD with UI Scale in Video settings. |
| Hotbar | ✅ Supported | Switch between four pages with F1–F4. Use skills, items or gear from a slot. |
| Drag to hotbar | ✅ Supported | Drag skills, actions and items onto a bar, then swap or clear slots. |
| Additional quick slot bars | ✅ Supported | Use up to five movable bars alongside your main hotbar. The four extra bars each have up to five pages. |
| Saved hotbar | ✅ Supported | Each character’s layout is kept on the server and follows it to another PC. |
| Character window | ✅ Supported | See how buffs change your combat stats and spend points on Strength or Intelligence. |
| Player info (HP/MP/Berserk) | ✅ Supported | Track HP, MP and Berserk orbs beside your portrait. |
| Buff bar | ✅ Supported | Hover for bonuses and time left. Right-click to cancel eligible buffs. |
| Target window with buffs | ✅ Supported | See the target’s HP and rank. Hover over status icons for details. |
| Quest window | ✅ Supported | Track objectives, timers and quest locations. Tick up to three quests to keep them on the screen. |
| System message window and banners | ✅ Supported | System messages, notice banners and area names |
| Action window | ✅ Supported | Sit, switch movement modes, use emotes or start a trade. |
| Right-click player menu | ✅ Supported | Right-click another player to whisper, trade, invite, add a friend or follow. |
| NPC talk and message boxes | ✅ Supported | Conversations and boxes use the original windows. |
| Option window: Video | ✅ Supported | Adjust graphics presets, brightness and viewing distance. |
| Option window: Audio | ✅ Supported | Volume sliders |
| Option window: Key Map | ✅ Supported | Select an action and press a new key to rebind it. |
| Option window: Setting (Game) tab | ✅ Supported | Hide names, refuse whispers and requests, show state bars and more. |
| Collection book | ✅ Supported | Collect the Forgotten World’s 32 talismans, read their stories and finish their quests. |
| Option window: Extra Settings | ✅ Supported | Toggle the ping and FPS display, trade portraits and exchange log, and infinite camera zoom. The display stays over the pet icons. |
| Keybinds | ✅ Supported | Customize 33 shortcuts and the stall network key. Settings stay on your PC. |
| Escape menu and Help window | ✅ Supported | Open settings, browse help and the quests for your level, return to login or exit the game. |
| New player's guide | ✅ Supported | Short pages on the first login, step, fight, level and more. Read them again in the Help window. |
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
| Fade-in of characters | ✅ Supported | Players, monsters, pets and NPCs fade in over two seconds, and out when they leave your view. |
| Berserk look | ✅ Supported | Your character grows and its hair flares up in place of your helmet or hat. Your name and guild rise with it. |
| Camera | ✅ Supported | It starts, turns, zooms and rides along as in the original. |
| Camera shake | ✅ Supported | Heavy skills can shake the camera on impact. |
| Cloth and hair (Dynamic Animation) | ✅ Supported | Turn on animated hair, robes, wings, capes and flags in Video settings. |
| Worn item effects | ✅ Supported | See glowing talismans, spinning ornaments and moving wings. |
| Crowd rendering | ✅ Supported | The graphics card animates crowds of characters. |
| Level of detail and culling | ✅ Supported | Objects outside the view are skipped. Distant monsters, people and pets use the simpler shapes from the game files. |

## Audio

Hear regional music, ambient sounds and combat effects.

| Feature | Status | Notes |
|---|---|---|
| Zone music | ✅ Supported | Hear regional music and seasonal tracks at Christmas and Halloween. |
| Ambient sounds | ✅ Supported | Hear the sounds of each region. |
| Combat and skill sounds | ✅ Supported | Swings, hits and skill sounds |
| Footsteps and voices | ✅ Supported | Footsteps change with the surface. Characters react to hits and death. |
| Volume controls | ✅ Supported | Per-channel volume in the Audio tab |

## OpenFilter

OpenFilter is an optional web panel and proxy for TrueSRO servers.

| Feature | Status | Notes |
|---|---|---|
| In-game menu and rankings | ✅ Supported | Open the server menu under the minimap to check job rankings. |
| Category stack limits | ✅ Supported | Set stack sizes by item category. Other categories keep their usual limits. |
| Durability controls | ✅ Supported | Turn equipment wear on or off without changing current durability. |
| Weather controls | ✅ Supported | Enable or disable regional rain and snow. |
| Seasonal event schedules | ✅ Supported | Switch decorations on or off, or schedule start and end dates for each event. |
| Minimap button layout | ✅ Supported | Shortcuts sit in two columns below the compass, with no gaps. Server owners set the order. |
| Rates and restrictions | ✅ Supported | Change EXP, gold and drop rates, block skills or items and set cooldowns. |
| Scheduled notices | ✅ Supported | Send a server announcement now or repeat it on a schedule. |
| Player moderation | ✅ Supported | Kick, mute or ban players from the panel. |
| Connection limits | ✅ Supported | Cap connections per address and restrict simultaneous logins. |
| Chat filters | ✅ Supported | Filter words and set message length limits. |
| Auto-equip | ✅ Supported | The minimap button gives Seal gear and upgrades it on teleport. Higher-degree gear stays on. The button hides after the last upgrade with OpenFilter v0.3.1. |
| Automatic rewards | ✅ Supported | Award silk or items for leveling up, killing uniques or enhancing gear. |
| Character and guild pages | ✅ Supported | Look up players and guilds, online or offline, with their equipment, bags, pets and storage. |
| Live maps | ✅ Supported | Follow players on world and dungeon maps, using your own game files. |
| Discord and webhook alerts | ✅ Supported | Get a message about bans, kicks, GM commands or any event you choose. |
| Audit trail | ✅ Supported | See who banned, muted or kicked a player, or changed a server rule, and when. |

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
| Standalone server downloads | ✅ Supported | Start a temporary local world on Windows, Linux or macOS without installing Go. |
| Postgres persistence | ✅ Supported | Save characters, gear, skills, quests, storage, guilds and friends. |
| Docker Compose setup | ✅ Supported | Start the server and database with one command. |
| Server auto-update | ✅ Supported | Check for updates automatically and roll back if the new server fails to start. |
| Max players | ✅ Supported | Defaults to 10,000 players. Adjust the player limit in OpenFilter or with `-max-players`. |
| Gifts for new players | ✅ Supported | Give new accounts silk and new characters gold and items. Off by default; change it in OpenFilter without a restart. |
| Rates | ✅ Supported | Tune EXP, SP, party rewards, gold and drops up to 1,000×. |
| Server rules | ✅ Supported | Set level requirements, cooldowns, job limits and other gameplay rules. |
| Control API | ✅ Supported | Connect optional tools such as OpenFilter to manage a running server. |
| Control API grants and game events | ✅ Supported | Send players messages, items and currency. Track milestones such as level-ups and unique kills. |
| Control API reads | ✅ Supported | Look up guilds, storage and character details, including appearance and equipment stats for offline players. |
| Control API admin changes | ✅ Supported | Adjust a character’s level, experience, skill points and gold. |
| Scoped rules | ✅ Supported | Restrict skills, items, trades or PvP in specific areas. |
| GM commands | ✅ Supported | Teleport, give items, spawn monsters, send notices and remove PINs or lift PIN lockouts. |
| GM kick and ban commands | ✅ Supported | Kick a player or block and unblock accounts. |
| Monitoring | ✅ Supported | Watch the server with Prometheus metrics and the Grafana dashboards that come with it. |
| Crowd performance | ✅ Supported | Tested with 10,000 hunting bots on one server, with single-digit ping. |

## Plugins & customization

Extend the server and the bot, and customize game data, branding and asset packs.

| Feature | Status | Notes |
|---|---|---|
| Server plugins | ✅ Supported | Run your own programs beside the server through the [control API](docs/CONTROL_API.md). They can follow game events, give rewards, and show players menus and windows. OpenFilter works this way. |
| Client plugins | 🟡 Partial | [oBot plugins](https://github.com/TrueSRO/oBot/blob/dev/docs/PLUGINS.md) run in a sandbox and act for your character. Name them in the built-in macro’s profile, or in oBot’s when it plays beside the client. A server can deliver plugins and a starting profile with the game. They can’t add their own windows yet. |
| Plugin API and SDK | ✅ Supported | Write oBot plugins in Rust or Python, [OpenFilter rules](https://github.com/TrueSRO/OpenFilter/blob/dev/docs/EXTENDING.md) in Rust, or use the control API from any language. |
| Data-driven game tables | ✅ Supported | Customize items, monsters, skills, shops, teleports and quests through data files. |
| Server options | ✅ Supported | Choose which gameplay systems your server runs. |
| Custom NPCs | ✅ Supported | Add your own NPCs from a file: name, look and greeting, a store with your prices, and trips to other places. |
| Asset packs (.pk3) | ✅ Supported | Add custom content with .pk3 packs while keeping the original archives intact. |
| Client server list | ✅ Supported | Customize the server list, addresses and login screen. |

## Bots

Automate hunting and town trips where the server allows it.

| Feature | Status | Notes |
|---|---|---|
| External Bot | ✅ Supported | Run oBot without the game client on servers that allow it. The desktop app and the command-line program come with the game. |
| Macro Bot | ✅ Supported | Set up automatic hunting, skills, imbues, potions, pickup, party play and trips to town. Each character has its own setup. |
| Map travel and training | ✅ Supported | Left-click to travel or right-click to set a training spot. Change dungeon floors manually. |
| Declared bots and the bot policy | ✅ Supported | Allow declared bots, limit them or allow only the built-in bot. Undeclared bots can go undetected. |
| Bot bridge (a bot program beside the client) | ✅ Supported | Connect a local bot to the client when both the player and server allow it. |
| Built-in bot (oBot inside the client) | ✅ Supported | Set up automatic combat and looting. Track kills, EXP, gold and deaths per hour. |
| Practice fortress war | ✅ Supported | Run a practice battle between bot guilds on a test server with `swarm war`. `swarm dungeon` and `swarm temple` send bot parties through the Jupiter and Job temples. |

## Launcher

Install, update and start the game. Server owners can design their own.

| Feature | Status | Notes |
|---|---|---|
| Comes with the game | ✅ Supported | Start the game from the launcher in the download for Windows, Linux or macOS. It needs no server and downloads nothing by itself. |
| Options before the start | ✅ Supported | Set the resolution, brightness, graphics, sound and language before the game starts. |
| The original’s look | ✅ Supported | A custom design comes first. Otherwise the launcher uses the original artwork from your game files, or the built-in Sunset design if any artwork is missing. |
| The whole game from one file | ✅ Supported | A server can hand out the launcher alone. In an empty folder it downloads everything the server offers, from the game’s program to its archives. |
| Downloads only what changed | ✅ Supported | Several pieces load at once. A download that was cut off goes on where it stopped, and a failed update leaves the old game as it was. |
| Updates itself | ✅ Supported | A new launcher in a release replaces the old one. |
| Signed releases | ✅ Supported | Every file is checked against the server’s signature before it is installed. Server owners use their own key, or can switch the check off. |
| Any patch server | ✅ Supported | Name one in the game’s settings or build it into the launcher: any address and port, over HTTP, HTTPS or HTTPS with client certificates. The [format](https://github.com/TrueSRO/OpenLauncher/blob/dev/docs/FORMAT.md) is open, and any web server can host the files. |
| Bot, plugins and settings | ✅ Supported | A release can bring oBot, its plugins and starting settings along. Settings that players changed stay theirs. |
| Notices | ✅ Supported | Write news in OpenFilter, with colors and bold text. Players read it in the launcher. |
| Launcher designer | ✅ Supported | Arrange pictures, texts and buttons in OpenFilter, choose the icon and build the launcher for Windows, Linux and macOS. |
| Releases in OpenFilter | ✅ Supported | Add files, choose the version or let it count up, and publish. Only the newest release is stored. |
| Six languages and sharp text | ✅ Supported | English, Arabic, German, Spanish, Korean and Turkish, at the size your display is set to. |

## Client platforms

Play on Windows, Linux or macOS with your own game files.

| Feature | Status | Notes |
|---|---|---|
| Windows | ✅ Supported | Download the 64-bit Windows build for Windows 10 or newer. |
| Linux | ✅ Supported | Download the 64-bit Linux build for systems with glibc 2.34 or newer. |
| macOS | ✅ Supported | Requires Apple silicon. Allow the app once in Privacy & Security. |
| DirectX 12 renderer (Forward+) | ✅ Supported | The usual Windows renderer. Some Intel graphics start with Vulkan. |
| Vulkan renderer (Forward+) | ✅ Supported | The default on Linux and an option on Windows. |
| OpenGL renderer (Compatibility) | ✅ Supported | Use OpenGL if DirectX 12 and Vulkan are unavailable. |
| Black 3D view notice | ✅ Supported | If the world renders black, the game offers to switch to OpenGL at the next start. |
| Auto-updater | ✅ Supported | Check for new releases at startup and choose whether to update. Only updates signed by the project are offered; the address, the check and the trusted keys can be changed. |
| Bring your own game files | ✅ Supported | Use your own Data, Map and Media archives in the pk2 folder. |

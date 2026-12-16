# The macro

This page is listed only when the bot's library (oBot's, a separate and optional file) is beside
the game. The macro then plays your character for you inside the game: it hunts, picks up, drinks
potions, keeps buffs on, and more, as its **profile** says. It is never on by itself.

## Opening it

- The clock icon on the screen, beside the item chest's icon, opens and closes the Macro window.
  It brightens under the mouse, darkens while pressed, and glows while the macro is on.
- The **Macro** entry in the Action window does the same.
- Escape -> System -> **Macro**.

The window's title is the server's name followed by "Macro", such as "OpenSRO Macro". Closing
the window does not stop the macro.

## The Macro window

- **Start / Stop** turns the macro on and off. The game asks the server first; a server that
  allows no bots refuses, and the window says so. While the macro is on, "Bot on" stays on the
  screen, and you can still play by hand.
- **Macro** page: four rows, as the original macro's: **Auto-Potion**, **Auto-Skills**,
  **Auto-Hunt** and **Auto-Party**. Each has a switch that turns it on and off (its badge says
  on or off) and an **Options** button. A switch's change is saved to the profile at once, and it
  is used from the next **Start**. Under them, **Go to** sends your character somewhere (below).
- **Status** page: the status, where the profile file is, what the macro is set to do
  (Behaviours), the figures of the run, and its log, the newest line at the bottom. The figures
  are the time the macro has run, the kills, the experience and gold earned, what was picked up,
  the items used and the deaths; after the first minute an hourly rate follows, such as
  `(450/h)`. Then the level, with the levels gained, and how much durability the most worn item
  you wear has left. They stay after **Stop** until the next **Start**.
- An alert (below) is written in the log as `Alert: ...` and shown across the screen.
- Once the macro knows your character's skills, its log lists them as a profile names them: each
  skill's name, the highest level known, and its id.
- **Profile** page: the profile's text, to write by hand (below).

## The Macro page

- **Options** opens the settings window in the Macro window's place, at that row's tab. Its
  tabs are **Auto-Potion**, **Auto-Skills**, **Auto-Hunt**, **Auto-Pickup**, **Return to town**
  and **Auto-Party**. **Save** writes every tab to the profile and **Cancel** drops the changes;
  either way the Macro window comes back. A wrong value, such as a word in a number, is named on
  its tab, and nothing is saved.
- Switching a row off keeps its settings in the window: switching it on again brings them back.
  Settings saved while a row is off are kept the same way, and used once it is on.
- **Auto-Skills** holds the attack skills, which Auto-Hunt uses, and the buff skills.
  **Auto-Party** holds the party's settings. Switching either on with nothing chosen opens its
  tab: choose, then **Save**, and it comes on.
- The page writes the whole profile file anew. A comment (a `#` line) in the file is not kept,
  and the page says so when it drops one.
- While the **Profile** page holds text that is not saved, the Macro page changes nothing: save
  or revert that text first.

## Go to

- Write a place as the minimap's X and Y (`6437 1029`), or a monster's name (`Mangyang`, or a
  part of it, such as `tiger`), and press **Go** or Enter. The macro must be on.
- A third number hunts there: `6437 1029 40` walks there and then hunts within 40 of the place,
  as if it were the profile's hunting area. A hunting area's name from the profile (`hunt.areas`,
  below) goes to that area to hunt.
- To a place, your character walks there across the whole map, around what stands in the way,
  and takes a town's gate, a ferry or an airship when that is quicker (`[travel]`, below).
  To a monster, it walks to the nearest place your game puts that kind of monster at, then to
  the next, until one is in sight, and then to it.
- While it goes, the macro does nothing else, and **Go** reads **Stop**. The note under the rows
  says what the order was taken as and how it ended: there, no way leads there, stopped on every
  way there, none of that kind at any of its places, or stopped.
- Going to a place or a monster does not move your hunting area: once there, **Auto-Hunt** goes
  back to its own area, across the map if it is far. Going there to hunt, or to a hunting area,
  does.
- With no profile saved yet the page shows the example's settings, and the first change saves
  them as the profile.

**Auto-Potion** tab: HP and MP potions under a percentage; vigor potions under a
percentage of HP or of MP; Universal and Purification Pills for the states they cure; for a pet,
HP potions under a percentage, food under a hunger percentage, and resurrection; and the
**Summon Trigger**: the pets to call out (their items' ids) and whether they attack and fetch.
While the macro runs with Auto-Potion on, the game's own Auto Potion (in the Option window)
drinks nothing, so the two never drink at once. With Auto-Potion off, or the macro stopped, the
game's Auto Potion works as it is set.

**Auto-Skills** tab: the character's acquired skills on the left; **Add >**, **< Remove**,
**Up** and **Down** fill the attack list and the buff list on the right. The attack list's first
skill is preferred. While a skill re-uses, the next one that is ready is used. The list of acquired skills fills once the game has the character's skills.

**Auto-Hunt** tab: the monsters to hunt (a name, several separated by commas, or `any`), the
ones to hunt first, the ones to leave alone by name and by rank, **Leave monsters others
fight**, and berserk. **Leave monsters others fight** is ticked at first: the macro leaves alone
a monster that struck at another player or that another player used a skill on in the last 10
seconds. One that strikes your character is still fought, and so is one your character hit
first. Your party and your own pets are not other players. **Configure
Hunting Range**: **All**, or 30 to 100 m around an X and Y as the minimap shows them. **Here**
writes in the X and Y the minimap shows now; in a dungeon the minimap shows none, so type them.
**Configure Auto-Return**: back to town after a number of hours. **Configure Auto-Resurrect**: a
Resurrection Scroll, rising where the character fell, and a wait.

**Auto-Pickup** tab: what to leave lying, sealed items, and whether the pet alone picks up.
**Return to town** tab: the NPC, repair, what to sell and what to keep in stock. **Auto-Party**
tab: whose invitations to accept, the friends, whom to invite, and the party's settings.

A group with a box in its heading (Auto-Pickup, Return to town, Summon Trigger, Configure
Auto-Resurrect) is used when the box is ticked; unticked, the profile has none of it.

Each setting is one of the profile's keys below.

## Writing the profile by hand

The profile is a text of sections. The **Profile** page holds it:

- **Save** writes it (the file `obot.toml` in the game's user folder) and says whether the macro
  will start with it. It is saved either way, so you can stop half-way; a profile that is not
  right keeps the macro from starting, with the same words.
- **Check** says the same without saving.
- **Example** puts a profile to start from in the field: it hunts anything with the plain
  attack, picks up, and drinks potions. It asks first when the field holds other text.
- **Revert** reads the saved profile again. It asks first when that drops changes.
- **Not saved** at the top right means the field differs from what is saved. The text stays in
  the field when you leave the page or close the window, until the game is closed.
- A saved profile is used from the next **Start**. A macro that is on keeps the profile it
  started with.
- With no profile saved yet the field starts with the example: **Save**, then **Start**.
- While you type in the field the game's keys do nothing (but F1-F12 and PrintScreen). Escape,
  or a click on the world, gives the keys back to the game. Copy, cut, paste, undo and select
  all are Ctrl+C, Ctrl+X, Ctrl+V, Ctrl+Z and Ctrl+A.

## How a profile reads

- A section starts with its name in square brackets, such as `[hunt]`, and its keys follow, one
  a line: `key = value`.
- A section that is left out is off. A line that starts with `#` is a comment: put `#` before a
  line to turn it off, take it away to turn it on.
- Text values are in double quotes, lists in square brackets.

A small profile:

```
[hunt]
monsters = "any"

[loot]
gold_only = false

[potions]
health_below = 60
mana_below = 30
```

## The sections and their keys

**[hunt]** -- fight monsters (Auto-Hunt).

- `monsters`: a monster's name, several separated by commas (`"Mangyang, Wolf"`), or `"any"`
  (the default). A monster that strikes the character is fought whatever its name.
- `skip = ["Wolf"]`: names of monsters to leave alone.
- `skip_ranks = ["giant", "unique"]`: ranks of monsters to leave alone: `"champion"`, `"unique"`,
  `"giant"`, `"titan"`, `"elite"`.
- `prefer = ["Mangyang"]`: names of monsters to fight before the others.
- `area = { x = 6452.0, y = 786.0, radius = 50.0 }`: fight only inside this circle, and walk
  back to its centre when it is empty. `x` and `y` are the X and Y the minimap shows; the radius
  is in the same units. (`x` and `z` instead of `x` and `y` give the centre in the map's own
  units, ten to one of the minimap's, as oBot's own documents do.)
- `skills = [{ name = "Strike Smash" }, { id = 41, reuse_seconds = 4.0 }]`: skills to use on
  the monster, the preferred first, by their name as the game shows it or by their id (the log
  lists your character's). A name uses the highest level of the skill your character knows.
  `reuse_seconds` goes before the reuse time in the game files. Without any, the plain attack.
- `areas`: hunting areas by name, each its own `[[hunt.areas]]` block with `name`, `x`, `y`
  and `radius` as `area` has them, and `levels = [10, 20]` for an area of those levels. With
  levels, the character goes to the area for its level at the start and on to the next as it
  levels. Any area can be gone to by its name with **Go to**.
- `berserk = true`: go berserk whenever the gauge is full in a fight.
- `return_after_minutes = 60`: after this many minutes, read a return scroll and hunt no more.
  Potions, buffs and pets go on.

**[loot]** -- pick up what drops (Options, Auto-Pickup).

- `gold_only = true`: pick up gold and leave every item.
- `skip = [4]`: item ids to leave lying.
- `leave = ["potions", "other"]`: kinds of item to leave lying: `"equipment"`, `"potions"`,
  `"return_scrolls"`, `"other"`. Gold is always picked up.
- `degree_at_least = 8`: leave equipment under this degree.
- `seals = true` (the default): a Seal item is picked up whatever `leave` and `degree_at_least`
  say.
- `by = "pet"`: the picking pet alone picks up while it is out (with `fetch = true` under
  **[pets]**); the character picks up only while it is not. The default, `"both"`, has the two
  pick up.

**[potions]** -- drink and cure (Auto-Potion).

- `health_below = 60`, `mana_below = 30`: an HP or MP potion under this percentage.
- `vigor_health_below = 40`, `vigor_mana_below = 20`: a vigor potion, which restores both, under
  this percentage of health or of mana.
- `universal_pill = true`: a Universal Pill while frozen, frostbitten, shocked, burning, poisoned
  or a zombie.
- `purification_pill = true`: a Purification Pill against the other states it ends, such as
  sleep, root, slowness, fear and bleeding (not stun). After one it waits 20 seconds, the pill's
  reuse time.
- `pet_health_below = 50`: a pet HP potion for a fighting pet, a ride or a transport under this
  percentage of its health.
- `pet_hunger_below = 30`: feed a growing pet when its hunger gauge is under this percentage.
- `pet_revival = true`: bring a dead pet back with a revival potion.

**[buffs]** -- keep buffs on the character (Auto-Skills).

- `skills = ["Castle Shield", 113]`: the skills whose buff is kept on, by name or id, as for
  **[hunt]**.

**[town]** -- go to town when supplies run low or the bag fills (Options, Go to town).

- `stock = [{ item = 4, at_least = 5, up_to = 50 }]`: items to keep, by id. With fewer than
  `at_least` the character reads a return scroll, and in town buys up to `up_to`. Keep the
  return scroll itself in the stock, or there is none for the next trip.
- `npc = "NPC_CH_POTION"`: the NPC to walk to before trading, by the key of its kind. When it is
  not in view soon after the scroll's arrival, the character trades where it stands.
- `sell = [900, 901]`: item ids to sell at each visit.
- `repair = true`: have everything repaired at each visit.
- `max_stacks = 40`: also go to town when the bag holds this many stacks.
- `worn_below = 20`: also go to town when an item you wear has less than 20 percent of its
  durability left. With `repair = true` the visit has it repaired.
- After the visit the hunt walks back to its `area`.

**[travel]** -- going somewhere.

- `teleports = false`: always walk. By default a gate, a ferry or an airship is taken when that
  is quicker than walking by half a minute; from level 21 the game charges its fee.

**[alerts]** -- what is told at once, in the log and across the screen: the character died, a
whisper, a game master spoke, a unique came into view, the game was lost.

- `off = ["unique"]`: the kinds not told: `died`, `whisper`, `game_master`, `unique`,
  `disconnected`.

**[revive]** -- a dead character asks to be revived at its return point (Auto-Hunt).

- `at_present_point = true`: where it lies instead.
- `scroll = true`: read a resurrection scroll first, once a death, when the bag holds one.
- `wait_seconds = 30`: lie this many seconds first, for another player to revive the character.

**[party]** -- parties (Options, Party).

- `accept`: whose invitations are accepted: `"nobody"` (the default), `"friends"` or
  `"everybody"`. The others are declined.
- `friends = ["Ann"]`: the players `accept = "friends"` means, written exactly as the game writes
  them.
- `invite = ["Bob"]`: players to invite when they are near.
- `exp_share`, `item_share`, `anyone_invites` (`true` or `false`): the kind of party the
  character forms.

**[pets]** -- pets (Options, Pets).

- `call = [9001, 9002]`: the ids of the items whose pets to call out.
- `attack = true`: the fighting pet attacks each monster the character lands a blow on.
- `fetch = true`: the picking pet fetches what lies on the ground near the character.

## What is not there

- **[server]** and **[bridge]** are for oBot's own program. The game is logged in and plays its
  own character: a profile that has either is refused.
- **[game]** is not needed: the bot reads the game's own files.

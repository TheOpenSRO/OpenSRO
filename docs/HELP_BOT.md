# The bot

This page is listed only when the bot's library (oBot's, a separate and optional file) is beside
the game. The bot then plays your character for you inside the game: it hunts, picks up, drinks
potions, keeps buffs on, and more, as its **profile** says. It is never on by itself.

## The Bot window

Escape -> System -> **Bot**.

- **Start / Stop** turns the bot on and off. The game asks the server first; a server that allows
  no bots refuses, and the window says so. While the bot is on, "Bot on" stays on the screen, and
  you can still play by hand.
- **Status** page: the status, where the profile file is, what the bot is set to do
  (Behaviours), the figures of the run, and its log, the newest line at the bottom. The figures
  are the time the bot has run, the kills, the experience and gold earned, what was picked up,
  the items used and the deaths; after the first minute an hourly rate follows, such as
  `(450/h)`. They stay after **Stop** until the next **Start**.
- Once the bot knows your character's skills, its log lists them as a profile names them: each
  skill's name, the highest level known, and its id.
- **Profile** page: the profile's text, to write in the game (below). **Status** brings the first
  page back.
- Closing the window does not stop the bot.

## Writing the profile

The profile is a text of sections. The **Profile** page holds it:

- **Save** writes it (the file `obot.toml` in the game's user folder) and says whether the bot
  will start with it. It is saved either way, so you can stop half-way; a profile that is not
  right keeps the bot from starting, with the same words.
- **Check** says the same without saving.
- **Example** puts a profile to start from in the field: it hunts anything with the plain
  attack, picks up, and drinks potions. It asks first when the field holds other text.
- **Revert** reads the saved profile again. It asks first when that drops changes.
- **Not saved** at the top right means the field differs from what is saved. The text stays in
  the field when you leave the page or close the window, until the game is closed.
- A saved profile is used from the next **Start**. A bot that is on keeps the profile it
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

**[hunt]** -- fight monsters.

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

**[loot]** -- pick up what drops.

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

**[potions]** -- drink a potion under a percentage.

- `health_below = 60`, `mana_below = 30`.

**[buffs]** -- keep buffs on the character.

- `skills = ["Castle Shield", 113]`: the skills whose buff is kept on, by name or id, as for
  **[hunt]**.

**[town]** -- go to town when supplies run low or the bag fills.

- `stock = [{ item = 4, at_least = 5, up_to = 50 }]`: items to keep, by id. With fewer than
  `at_least` the character reads a return scroll, and in town buys up to `up_to`. Keep the
  return scroll itself in the stock, or there is none for the next trip.
- `npc = "NPC_CH_POTION"`: the NPC to walk to before trading, by the key of its kind. When it is
  not in view soon after the scroll's arrival, the character trades where it stands.
- `sell = [900, 901]`: item ids to sell at each visit.
- `repair = true`: have everything repaired at each visit.
- `max_stacks = 40`: also go to town when the bag holds this many stacks.
- After the visit the hunt walks back to its `area`.

**[revive]** -- a dead character asks to be revived at its return point.

- `at_present_point = true`: where it lies instead.

**[party]** -- parties.

- `accept`: whose invitations are accepted: `"nobody"` (the default), `"friends"` or
  `"everybody"`. The others are declined.
- `friends = ["Ann"]`: the players `accept = "friends"` means, written exactly as the game writes
  them.
- `invite = ["Bob"]`: players to invite when they are near.
- `exp_share`, `item_share`, `anyone_invites` (`true` or `false`): the kind of party the
  character forms.

**[pets]** -- pets.

- `call = [9001, 9002]`: the ids of the items whose pets to call out.
- `attack = true`: the fighting pet attacks each monster the character lands a blow on.
- `fetch = true`: the picking pet fetches what lies on the ground near the character.

## What is not there

- **[server]** and **[bridge]** are for oBot's own program. The game is logged in and plays its
  own character: a profile that has either is refused.
- **[game]** is not needed: the bot reads the game's own files.

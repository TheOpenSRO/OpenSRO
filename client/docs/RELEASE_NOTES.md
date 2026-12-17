# Release notes

## v0.1.728 (2026-12-17)

Item stack limits by category

- The shop and storage windows now use the stack limits set by your server.
- Operators can change limits in OpenFilter, including potions, ammunition and alchemy materials. Existing stacks keep their quantities.

## v0.1.727 (2026-12-17)

Targeting flying monsters and keeping oBot on the hunt

- Hover over Death Karra, Dark Karra and other affected monsters to see the sword cursor. Click their bodies to select them or double-click to attack.
- The built-in oBot 0.2.6 leaves distant loot alone so it can fight nearby monsters. It still collects local drops and can pick up items you return to.

## v0.1.726 (2026-12-17)

Crossing the Karakoram arch

- You can stop, turn around or click again on the bridge under the Karakoram Entrance arch without sinking into the road or hitting an invisible wall.
- Update the client and server together so both keep you on the same walkway.

## v0.1.725 (2026-12-17)

Your negative effects below the buff bar

- See poison, burn, frostbite, zombie and other harmful effects in the top left without selecting yourself.
- The icons stay below your buffs and disappear when the effect ends or you cure it.
- Only the client needs this update.

## v0.1.724 (2026-12-16)

Christmas music beyond the town gates

- Christmas now cycles through all four carols in your game files, in town and out in the fields.
- Walking through the town gate keeps the current song playing. Dungeons and arenas keep their own music.
- Only the client needs this update.

## v0.1.723 (2026-12-16)

Christmas in Jangan and other towns

- Fixed missing trees, wreaths, gifts and other seasonal decorations in town, including central Jangan.
- Town music now switches to the seasonal track when the game files provide one. Turning the event off brings back the usual music.
- Christmas brings five minutes of snow every half hour outdoors. The weather switch in OpenFilter still works.
- Update both the client and server for all three changes.

## v0.1.722 (2026-12-16)

Regional weather, seasonal decorations and minimap buttons

- Rain and snow come and go with the regional climate. Server admins can switch weather off in OpenFilter.
- Admins can turn Christmas, Halloween, summer and China open beta decorations on or off, or schedule each set. The scenery changes while you play.
- Buttons below the minimap now line up in pairs under the South marker. Admins can rearrange them in OpenFilter.
- Update the client and server together for live changes. Servers need climate tables for weather and the updated OpenFilter for the new controls.

## v0.1.721 (2026-12-16)

Finish attack animations when hit

- When a monster hits you during a normal attack or skill, your character now reacts and finishes the attack animation. Repeated hits no longer cut the swing short while its effect plays.
- Only the client needs updating.

## v0.1.720 (2026-12-16)

a sprint from a rooftop no longer drops you through the building

- Fixed: the Warrior's sprint attack, used on high ground such as the bandits' den, could send the character about 240 units straight down, through a roof or under the ground. The sprint now stays level with where you stand.
- This happened to any sprint there, by hand or by the macro.
- Server update; the client is unchanged.

## v0.1.719 (2026-12-16)

Live inventory updates and item cooldowns

- Take and Take All in the Item Chest now put items in view immediately. You can leave the inventory open and watch the free space change.
- Mall purchase dialogs and the Magic POP bag follow inventory changes. Trades, stall purchases and warehouse transfers also refresh your gold balance.
- The skill window updates your skill points and level requirements when your character gains points or levels outside combat.
- Potions, pills and other timed items now show a cooldown sweep in the inventory. Stacks that share a cooldown match the hotbar, even when you move a stack or switch pages.
- Only the client needs updating.

## v0.1.718 (2026-12-16)

the Macro window shows your skills before the macro is started

- The Macro window's Auto-Skills page lists your character's skills as soon as the window is opened. Before, the list stayed empty until the macro had been started or the Skill window opened.
- If the settings are already open when the skills arrive, the list fills in place and the skills you had chosen stay as they are.
- Client update only; the server is unchanged.

## v0.1.717 (2026-12-16)

in-game windows for server tools, and character renames

- Server tools and filters can now give players their own menu button, windows and on-screen countdown lines, and hear what players pick and press. Nothing shows unless a tool asks for it, and every such window is marked as coming from the server.
- Server operators' tools can now rename a character. A player who is online is disconnected and saved first, then logs in under the new name; guild, friends, letters and academy follow at once.
- A character's old name is now retired for good after any rename, including the name-change scroll, as in the original game.

## v0.1.716 (2026-12-16)

Smoother travel between waypoints

- Go Here and the macro now pick up your current speed even if you started them after using a speed buff. This fixes long pauses between waypoints.
- The bot follows speed changes when you walk, run, mount or dismount. This also works with a bot attached through the client bridge.
- Only the client needs updating.

## v0.1.715 (2026-12-16)

Go Here and Set Training Place on the map

- Click open ground on the world map or a local map and choose Go Here: the macro walks the character there, across the whole map.
- Go Here works with the macro off too. Only the trip runs, none of your saved macro settings start, and it ends on arrival or when you press Stop.
- Right-click the map for Set Training Place, which saves that spot as the Auto-Hunt centre for the next macro start. The saved radius is kept.
- Dragging the map and clicking its links work as before. The two choices are not offered in a dungeon or while picking a return teleport.
- Client update only; the server is unchanged.

## v0.1.714 (2026-12-16)

the macro stops touring the towns, finds long walks, and hunts where you send it

- The macro no longer teleports from town to town when it finds no walk to where it is going. It never returns to a teleport it has already used on the same trip, and if nothing is left it says so and stays put.
- Long walks across the map are found, and much faster. A walk from Hotan that was not found after 13 seconds is now found in under a second.
- With hunting on, the place you send the macro with Go-to becomes its hunting area. Before, it walked back to the area in your profile. Your profile file is not changed.
- Without hunting, the character stays where Go-to took it.
- The built-in macro is oBot 0.2.5.
- Client update only; the server is unchanged.

## v0.1.713 (2026-12-16)

the macro no longer climbs Jangan's gate or hops from town to town

- A walk the macro asks under a roof, such as through Jangan's gate, stays on the ground. Before, the character could be put on top of the gate.
- The macro no longer takes a teleport to another town and straight back, or leaves a spot a short walk from where it is going for a town across the world.
- A teleport that is refused for a moment, as during a loading screen, is asked again instead of being given up for a longer way round.
- Everything the macro does is now written to the game's log file as lines that start with "BOT:", so a report of odd behaviour can be read from the log afterwards.
- The built-in macro is oBot 0.2.4.
- Client update only; the server is unchanged.

## v0.1.712 (2026-12-16)

the macro takes the ferry and finds its ways faster

- Going somewhere, the macro takes a ferry or a gate when the way on foot is long or goes round and round, not only when it looks quicker in a straight line. Sent from Jangan to outside Donwhang, it now takes the ferry.
- The macro finds long ways much faster, in about a second where it took up to half a minute, and no longer walks into a dead end and back on the way.
- While fighting, the macro already looks for the way to its next monster, so it waits less after a kill.
- The macro no longer stands for five seconds at some points of its way, asking the same walk again.
- The built-in macro is oBot 0.2.3.
- Client update only; the server is unchanged.

## v0.1.711 (2026-12-16)

the exchange request box closes when the request ends

- The exchange request box now closes when the request ends: when it times out after 30 seconds, when the asker cancels, or when the asker logs out.
- Client update only; the server is unchanged.

## v0.1.710 (2026-12-16)

murder penalty timing as in the original, and small fixes

- A murderer's total PK count now starts falling only once the murder penalty has been worked off, as in the original game.
- Pressing berserk during the few seconds of protection after arriving no longer says "The berserk gauge is not full yet."
- Server operators' tools now see a character's real berserk orb count right after login, and setting a character's total PK count starts its 48-hour countdown at once.

## v0.1.709 (2026-12-16)

no more falling into the void at login, and more character changes for operators

- Logging in where you logged out, far from a town, no longer sometimes drops you into an empty void (more likely on slower computers).
- Server operators' tools can now change a character's title or custom title, its murder record (including clearing a murderer), its berserk orbs and its buffs, seen at once by the player and those around it.

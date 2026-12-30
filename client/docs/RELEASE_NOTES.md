# Release notes

## v0.1.894 (2026-12-29)

Thousands of players over a few connections

- For server owners: OpenFilter v0.3.6 can carry all players to the server over a few shared connections, where each player had one of their own. In a test with 10,000 players, sending took the server a third less processor time. With a few hundred players there is little difference.
- It is off until you set `shared_links` in OpenFilter's settings. Everything works as before without it.
- Only the server changed. Your v0.1.892 game works with it as it is.

## v0.1.893 (2026-12-29)

More room for many players on one server

- For server owners: the server read most of its item, skill and equipment data by copying it each time. It now shares one copy. With 10,000 players in a test, the monsters' part of the work also takes a third less time.
- Nothing changes in the game itself.
- Only the server changed. Your v0.1.892 game works with it as it is.

## v0.1.892 (2026-12-29)

The game in Korean and Arabic

- Korean (한국어) and Arabic (العربية) are new choices under the globe on the login screen. Menus, items, quests, OpenSRO's own windows and the help are in both; what the game has no text for stays in English.
- Arabic text runs from right to left everywhere, in the chat and while you type too. The windows keep their places, as in the original.
- Texts that are damaged in the game's Korean files are shown in English, and brackets that are the wrong way round in its Arabic texts are put right.
- The macro understands Korean and Arabic names. Where two skills have the same name in your language, the one you pick in the Macro window is now the one it uses.
- Korean and Arabic letters use the font the game asks for, or a font of your computer. If there is none, that language is not in the list.
- Only the game changed. It works with the servers that are running now.

## v0.1.891 (2026-12-29)

Help in German, Spanish and Turkish, and the macro works in every language

- The Help window's Playing and Macro pages are now in German, Spanish and Turkish.
- The macro now finds the skills you choose when the game is in German, Spanish or Turkish. Before, it only knew their English names and could not use them.
- You can write monster and skill names in a macro profile in your own language or in English.
- More texts are translated, such as "Bot on", Auto-Party and the messages of Go to.
- Only the game changed. It works with the servers that are running now.

## v0.1.890 (2026-12-29)

The gifts for new players can be changed while the server runs

- Server owners can now switch the gifts for new players on or off and change the silk, gold and items without a restart. OpenFilter v0.3.5 has them on its Game server page.
- The start options from v0.1.889 still work. They now set what the server begins with.
- Only the server changed. Your v0.1.888 game works with it as it is.

## v0.1.889 (2026-12-29)

A welcome gift for new players, as an option for server owners

- Server owners can now give every newly registered account some silk, and every new character gold and items in its bag.
- All of it is off by default. The new options are -new-account-silk, -new-character-gold and -new-character-items.
- Only the server changed. Your v0.1.888 game works with it as it is.

## v0.1.888 (2026-12-29)

Specialty prices survive a restart, and a GM's uniques fight back

- The specialty traders keep their stock when the server restarts, so their prices no longer jump back. As in the original, the server saves what has changed every ten minutes.
- Uniques that a GM puts down with /spawnunique now attack. They use their own skills, like the uniques out in the world.
- The notes now say what happens to a transport's goods when its rider dies: they are lost with the transport, as they already were.
- Thanks to Zeidev for #89, #90, #91 and #92.
- Only the server changed. Your v0.1.887 game works with it as it is.

## v0.1.887 (2026-12-29)

Portals and locked doors react exactly where the original's do

- Portals you walk into, like the Qin-Shi Tomb's and the Donwhang cave's, now take you when you step onto their own spot. Before, most reacted a little too early, and the Job Temple's two much too early.
- Capture the Flag's locked doors now stop you at the door's own shape, from both sides.
- In places like the Zealots Hideout, a room's monsters now wake when you walk through its doorway, not already when you come near it.
- The server has the same rules. It needs an update to use them.

## v0.1.886 (2026-12-29)

A value limit for trade goods, as an option

- For server owners: with the new option -trade-cart-limit, a trade transport carries goods only up to a certain value, as in a special mode of the original. The limit grows with the trader's highest level. A purchase past it is cut to what still fits, or refused when nothing fits. The option is off by default, so nothing changes unless you turn it on.
- Thanks to Zeidev for #88.
- Only the server changed. Your v0.1.885 game works with it as it is.

## v0.1.885 (2026-12-29)

Fortress gates, doors and towers stop you exactly where the original does

- A shut gate, a barricade and a closed dungeon door now stop you at their own shape, not at a straight line across the way.
- Hearts, towers, defensive positions and headquarters keep you out at the original's edge. If you already stand there you can walk out.
- The server has the same rule. It needs an update and a new navigation export to use it.

## v0.1.884 (2026-12-29)

Walls, bridges and doorways work as in the original

- You stop at walls, buildings and rocks where the original stops you, and walk over every bridge, stair and doorway it lets you walk over.
- You no longer end up under a bridge you are crossing, or inside a rock or building with no way out.
- Your pets stop where you do. Monsters and other players are drawn stopping where the original draws them.
- Dungeon rooms join as in the original.
- The server has the same walk. It needs an update and a new navigation export to use it.

## v0.1.883 (2026-12-29)

A deleted character's record is kept

- When a character's seven days after deletion are over, the server marks its record as deleted for good and no longer removes it. For players nothing changes: the character is gone, can't be restored, and its name is free again.
- For server owners: take a database backup before this update. An older server started on the updated database removes the marked records again.
- Only the server changed. Your v0.1.882 game works with it as it is.

## v0.1.882 (2026-12-28)

The camera matches the original, and infinite zoom

- You now enter the world with the original's view: almost level and a little closer, instead of looking down from above. Teleports keep the view you have.
- On a horse or another mount the camera sits higher, as in the original.
- Two spots with a camera view of their own have it again when you arrive there.
- New under Option, Extra Settings: Infinite camera zoom. It is off by default. With it on, the mouse wheel zooms out as far as you like.
- Only the client changed; no server update is needed.

## v0.1.881 (2026-12-29)

Monster attacks show their skill effects

- Earth Ghost Bug now shows both hits of its attack. Soil Ghost Bug shows its single hit.
- Monsters play their windup and impact effects. Damage numbers follow each hit, including when a projectile reaches you.
- Update the client only. No server update is needed.

## v0.1.880 (2026-12-28)

A party shares the profit of a trade run

- When a trader sells goods at a profit in a party, hunters of the party who are near get a part of the profit and job experience, as in the original. Each further trader near raises the profit by 5 %.
- Thieves in a party share the price and the job experience of the goods they sell evenly, with 5 % more for each further thief near.
- Only members count who are alive, in the same area, near the seller and in their job suit. Before, the seller kept everything.
- If a member's share can't be saved, the sale is undone and the goods stay on the transport.
- Thanks to Zeidev for #87.
- Only the server changed. Your v0.1.879 game works with it as it is.

## v0.1.879 (2026-12-28)

A pickup pet says why it takes nothing

- The icon of a pickup pet turns dark blue when it cannot pick anything up. Hover over it for the reason: pickup is switched off, the pet's inventory is full, or yours is. It turns normal again once there is room or pickup is switched on.
- The world map button on the minimap has its hover text.
- Only the client changed; no server update is needed.

## v0.1.878 (2026-12-28)

Names stand in the world again

- A name no longer disappears when its character is partly out of sight. A post, wall or tree covers only the letters behind it, and the rest stays readable, as in the original.
- The same goes for titles, guild lines and crests, job and party marks, and the names of dropped items.
- This works with the Vulkan and Direct3D 12 renderer (Forward+). With the OpenGL one (Compatibility), a name still shows or hides as a whole, but it now stays when any part of it is in the clear, even if the character is hidden.
- The Auto Run action writes its sentence again instead of "world.auto_run" (since v0.1.875).
- Only the client changed; no server update is needed.

## v0.1.877 (2026-12-28)

Appoint a new party master

- The party leader can hand the party to another member: click the member's row in the party window, press Appoint Party master and confirm. An entry in party matching goes along to the new leader.
- The party window's buttons sit where the original has them now: Invite, Set, Party match and Appoint in one even row.
- This needs an updated server. On an older one the Appoint button stays grey.

## v0.1.876 (2026-12-28)

Long texts shown whole under the mouse, and more hover help

- A label, column header or button whose text is too long now ends in dots, and pointing at it shows the whole text. English works like the other languages now: "Purpose" and "Member" in party matching, and long entries in the collection book such as Togui Village.
- Pointing at Party match in the party window shows its key, also when you have changed it.
- An empty equipment or avatar slot says what goes in it: Head, Chest, Shield, Ring and so on. The shield slot says Arrows/Bolts while you hold a bow or a crossbow.
- More hover help from the original: the pet window's tabs, the stall's title and greeting buttons, the friend and guild help marks, and the macro window's Options buttons.
- Only the client changed; no server update is needed.

## v0.1.875 (2026-12-28)

OpenSRO's own texts in German, Spanish and Turkish

- Everything OpenSRO adds to the game now follows your language: the macro window and its settings, the extra options and their explanations, the login, download and update messages, the character PIN, shop and skill messages, the chat commands and most messages from the server.
- All these texts are in one file for each language (client/locale). Adding a language, or changing any text of the game, only needs an edit there.
- The help pages, the debug tools and the macro's own log are still in English.
- Only the client changed; no server update is needed.

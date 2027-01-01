# Release notes

## v0.1.911 (2026-12-31)

The game now checks the signature of every update

- Every new version is now signed by the project. Before the game offers an update, it checks that signature, and after the download it checks the file again. An update that isn't ours is never installed.
- For you nothing else changes: the game still asks before it updates, and you don't have to set up anything.
- This version itself still arrives the old way. The check starts with the next one.
- For server owners who hand out their own client: you can change the update address, turn the check off and use your own keys. docs/SIGNED_UPDATES.md explains how.
- Only the game changed. Your server doesn't need an update for this.

## v0.1.910 (2026-12-31)

The game is now called TrueSRO

- OpenSRO is now TrueSRO. It is the same game and the same project, under a new name.
- Your game updates as usual. Your settings, hotkeys, saved login name and screenshots come along.
- If you already have the game, its program keeps the file name OpenSRO, so your shortcuts still work. New downloads are called TrueSRO.
- For server owners: settings are now called TRUESRO_*. The old OPENSRO_* names still work. Your database keeps its name.
- For server owners: the metrics are now called truesro_*. Update your dashboards and alerts together with the server.

## v0.1.909 (2026-12-31)

Updates now come from opensro.org

- The game now looks for new versions on opensro.org instead of GitHub. If the project's name or address changes later, your game still finds its updates.
- For you nothing changes: the game still asks before it updates, and still checks every download.
- For server owners: a server that updates itself with `deploy/update.sh` now asks opensro.org for the source as well. Forks and checkouts with a deploy key keep their own address.
- Only the game and the update script changed. Your server doesn't need an update for this.

## v0.1.908 (2026-12-31)

Quests in the Job Temple

- The two guild agents stand in the Job Temple's hall. Their quests win Anubis' reputation for your side.
- Quests can be taken, handed in and given up inside temples and other instances. Before, picking a quest there did nothing.
- Academy requests work inside instances too.
- For server owners: `swarm dungeon` and `swarm temple` send parties of bots through the Jupiter temple and the Job Temple.

## v0.1.907 (2026-12-31)

New emoji are drawn everywhere

- The client now brings its own emoji font. The newest emoji, such as the distorted face, no longer show as a box with a code in it.
- Emoji look the same on Windows, macOS and Linux.
- Families, skin tones and country flags are drawn as one picture, also in notices across the screen.
- The download is about 10 MB larger because of the font. It is Google's Noto Color Emoji, under the SIL Open Font License.

## v0.1.906 (2026-12-31)

Copy and paste everywhere

- Copy, cut and paste work in every text box now, not only in the chat: guild and academy notices (subject and text), letters, stall and party titles, searches, names, amounts and the login. Pasted notices and letters keep their line breaks.
- Mark text with the mouse, double-click a word, or press Ctrl+A for all of it. A letter you received can be copied too. A password can be pasted but never copied.
- Pasted text gets the same safety check as all other text and is cut to the space that is left.
- Long notices, letters, stall names and greetings in Korean, Arabic and other languages are no longer refused although they fit the box.
- Arabic chat messages read correctly behind a player's name: the closing sign and any English words stand where they belong.
- Seven doors in the Forgotten World's Togui Village stood far from their doorways, and players could walk through the shut passage. They are in their place now and block the way until they open.
- For server owners: the longer texts and the doors need the new server.

## v0.1.905 (2026-12-31)

Text that cannot break the game

- Every text a player sends now goes through one check on the server before anything else reads it: chat, letters, notices, stall and party titles, names and searches.
- Broken text, control characters, invisible characters and characters that turn a line back to front are taken out. A letter can no longer carry hundreds of accents and cover the screen. Korean, Arabic, Turkish, emoji and every other language work as before.
- An account name or GM command with an invisible character in it is refused, so nobody can pass for another name.
- The database has a guard of its own. A damaged text can no longer make saving fail.
- The game client cleans the texts it receives too, whichever server it plays on.
- A chat line holds at most 300 characters on the server. The chat box still takes 100.
- For server owners: update OpenFilter to v0.3.9 as well, so its chat rules read the same text as the server.

## v0.1.904 (2026-12-31)

Add your own NPCs to a server

- Server owners can add NPCs of their own from one file: a name, any NPC's look, a place and a greeting.
- They can run a store with prices you choose, and take players to other places for a fee and from a level you set.
- The file is explained in docs/CUSTOM_NPCS.md, with an example to start from. Mistakes in it are named in the server's log, and the server starts anyway.
- Only the server changed. Players see these NPCs without an update.

## v0.1.903 (2026-12-30)

Copy system messages and trade texts too

- Marking and copying now also works in the system message window and in the trade window's log: drag over the text and press Ctrl+C, or right click a message to copy all of it.
- A double click marks a single word, in the chat, in the chat line and in those two windows.
- Only the game changed. It works with the servers that are running now.

## v0.1.902 (2026-12-30)

Mark part of a chat message with the mouse

- Hold the left button and drag over the chat to mark text, across several messages if you like. Ctrl+C or a right click on the mark copies it.
- The chat line works the same way: drag to mark a part, then copy, cut, replace or delete it.
- A click on a message still starts a whisper, now when you let go of the button. A right click on unmarked text still copies the whole message.
- Only the game changed. It works with the servers that are running now.

## v0.1.901 (2026-12-30)

Names in OpenGL mode are covered letter by letter, and it runs faster

- With Renderer set to Compatibility, a name over a player, monster, NPC or item no longer vanishes when something stands partly in front of it. Only the covered letters are hidden, as in the normal graphics mode.
- Compatibility also draws more frames a second, because it no longer checks every name's view with rays. In our test with 2,500 monsters a frame took 77 ms instead of 101 ms.
- Only the game changed. It works with the servers that are running now.

## v0.1.900 (2026-12-30)

Blue NPC names and player names in the right-click menu

- NPC names now appear in the original light blue, whether the name comes from the game files or the server.
- Right-clicking a player you already selected now shows their name in the menu every time.
- Only the client needs an update.

## v0.1.899 (2026-12-30)

NPC names and circular quest markers

- Irina and Sansan now have their names just above their heads. All NPCs use the height in the game data, including those who sit down.
- A yellow question mark means a new quest is available. A gray question mark means a quest is in progress. A yellow exclamation mark means you can turn one in. Older game files without the circles still show scrolls.
- Thanks to Zeidev for documenting the fortress war commands in #95.
- Only the client needs an update.

## v0.1.898 (2026-12-30)

The town banner names the guild that holds the fortress

- When you walk into Jangan or the Hotan Palace, the banner now also names the guild that holds the town's fortress, and its guild master. That is how the original shows it.
- If nobody holds the fortress, the line is still there with empty names, also as in the original.
- Thanks to Zeidev for #94.
- Only the game changed. The server doesn't need an update for it.

## v0.1.897 (2026-12-30)

Copy and paste in the chat

- Paste into the chat with Ctrl+V or Shift+Insert, on a Mac with Cmd+V. A text of several lines becomes one line, and nothing is sent before you press Enter.
- Ctrl+C copies the line you are typing, Ctrl+X cuts it and Ctrl+A marks it.
- Right-click a message in the chat to copy all of it. A left click still starts a whisper.
- This works in the chat line and in the window for a message to all players.
- Only the game changed. It works with the servers that are running now.

## v0.1.896 (2026-12-30)

Dead monsters no longer stay standing

- In rare cases a monster killed just as you came near it stayed on your screen, and could not be attacked. It now always falls.
- For server owners with OpenFilter's `shared_links`: the server puts more messages into each send. In a test with 10,000 players over four links, sending took it about 15% less processor time, with no added delay.
- Only the server changed. Your v0.1.895 game works with it as it is.

## v0.1.895 (2026-12-30)

Lights and glows no longer vanish when partly covered

- The glow of a lamp, burner or teleport gate stays when a post, an arch or a person covers part of it. Before, the whole glow went out as soon as its middle was covered, or left the screen.
- Nothing glows through walls: what stands in front covers exactly what is behind it.
- The sun's flare fades step by step behind a roof or a tree. Before, it went out at once.
- Only the game changed. It works with the servers that are running now.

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

# Release notes

## v0.1.919 (2027-01-01)

The launcher, tried with a full-size game

- The launcher has TrueSRO's icon, in the folder and in the task bar.
- It speaks Arabic, and Arabic news and server names stand in the right order.
- Installing from a patch server asks for no more space than the game takes, doesn't seem to hang near the end, and waits when the server can't be reached instead of giving up.
- For people who run a server with `deploy/update.sh`: it now takes only updates signed with TrueSRO's key. It needs `gpg` for that. If your server follows another repository, nothing changes.

Your server doesn't need an update.

## v0.1.918 (2027-01-01)

Monster names and distant fog

- Names now sit above Yeoha, Decayed Yeoha and other monsters whose bodies hid their names. This also applies to monster disguises.
- Distant ground blends into the fog without a dark strip where the map ends.

Your server doesn't need an update.

## v0.1.917 (2027-01-01)

The launcher looks like the original and can install from your server

- **TrueSRO Launcher** now looks like the original launcher when your own game files include its pictures. Otherwise it keeps the TrueSRO look.
- It can install and update the whole game from a patch server set in `setting/config.yaml`. It downloads only what changed. Without that setting it downloads nothing, as before.
- Home, Guide and Movie can open your own pages, set in the same file.
- The top left shows the server's name and version, the same line as on the login screen.
- With a patch server set, the game no longer looks for TrueSRO's own updates, so the two can't get in each other's way.

For server owners: the lines to add are in the [client setup guide](https://github.com/TrueSRO/TrueSRO/blob/dev/docs/CLIENT_SETUP.md#the-launcher).

Your server doesn't need an update.

## v0.1.916 (2027-01-01)

Servers can deliver plugins and a bot profile

- A server's launcher can now bring bot plugins with the game. They go into the game's `plugins` folder, and what they say appears in the Bot window's log.
- A server can also bring a starting profile for the built-in bot. It is used by characters that have no profile yet. A profile you saved is never changed.
- Plugins run in a sandbox: they act for your character and can't reach your files.

For server owners: OpenFilter's [operator guide](https://github.com/TrueSRO/OpenFilter/blob/dev/docs/OPERATOR_GUIDE.md) shows where the files go.

Your server doesn't need an update.

## v0.1.915 (2027-01-01)

A launcher comes with the game

- **TrueSRO Launcher** is now in the download. It sets resolution, brightness, graphics, sound and language as the original's does, then starts the game. You can still start the game directly.
- On Windows and Linux an update brings it in by itself. On macOS it is in the `Launcher` folder of a new download.
- This launcher downloads nothing and points to no server. The game keeps updating itself as before.
- Server owners can build a launcher of their own, which installs and updates the whole game, with [OpenFilter v0.4.0](https://github.com/TrueSRO/OpenFilter/releases/tag/v0.4.0).

Your server doesn't need an update.

## v0.1.914 (2027-01-01)

The game takes over what you choose in the launcher

- This prepares the game for the coming launcher. Resolution, brightness, graphics, sound and language chosen there are used when the game starts.
- What you change later in the game stays, and the launcher shows it the next time.
- A game that a launcher keeps up to date no longer looks for updates itself.
- Without the launcher nothing changes, and your server doesn't need an update.

## v0.1.913 (2026-12-31)

The game opens with the original's loading window

- While the game loads, you now see the original's small window with its changing pictures. The game window opens once the intro is ready.
- The Godot start picture is gone. On Windows the program now has its own icon and is called TrueSRO in the Task Manager.
- The login screen shows the server's name and version at the bottom left. At the bottom right it says "Powered by TrueSRO"; a click opens truesro.com.
- For server owners: you can show your own name, version and start pictures. deploy/README.md explains how.
- Only the game changed. Your server doesn't need an update for this.

## v0.1.912 (2026-12-31)

The game checks the signature of every update

- Every new version is now signed by the project. The game checks that signature before it offers an update, and checks the file again after the download.
- v0.1.911 was built but never offered in the game, because its signature was missing. This version takes its place.
- For you nothing else changes, and you don't have to set up anything. The check starts with the update after this one.
- Only the game changed. Your server doesn't need an update for this.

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

# ![TrueSRO](docs/images/truesro.jpg)

<p align="center">
  <a href="https://discord.gg/kFeVtDX35"><img alt="Join TrueSRO on Discord" src="https://img.shields.io/badge/Discord-5865F2?style=for-the-badge&amp;logo=discord&amp;logoColor=white"></a>
  <a href="LICENSE"><img alt="MIT license" src="https://img.shields.io/badge/License-MIT-257749?style=for-the-badge"></a>
  <a href="https://truesro.com/"><img alt="TrueSRO website" src="https://img.shields.io/badge/Website-B8301F?style=for-the-badge"></a>
  <a href="https://github.com/TrueSRO/TrueSRO/releases"><img alt="Total downloads across all TrueSRO releases" src="https://img.shields.io/endpoint?url=https%3A%2F%2Fraw.githubusercontent.com%2FTrueSRO%2FTrueSRO%2Fbadges%2Fdownloads.json&amp;style=for-the-badge"></a>
</p>

TrueSRO is an independent, open-source implementation of Silkroad Online, built from scratch.
Play on an existing server, host a world for friends, or contribute to the Godot client and Go server.

**[Download](https://github.com/TrueSRO/TrueSRO/releases/latest)** ·
[Screenshots](https://truesro.com/#gameplay) ·
[Features](FEATURES.md)

Lead a trade caravan between towns, guard it as a hunter, or raid it as a thief.
Form a party to explore Forgotten World, hunt [unique monsters](https://truesro.com/#uniques),
or compete in [Capture the Flag and Battle Arena](https://truesro.com/#events).

## Play on a server

**You’ll need your own Silkroad Online game files.** They’re separate from the client,
which runs without a Godot installation.

| Download the latest client (ZIP) | Launch |
| --- | --- |
| [Windows 10+ (x64)](https://github.com/TrueSRO/TrueSRO/releases/latest/download/truesro-windows.zip) | `TrueSRO.exe` |
| [Linux (x64, glibc 2.34+)](https://github.com/TrueSRO/TrueSRO/releases/latest/download/truesro-linux.zip) | `TrueSRO.x86_64` |
| [macOS (Apple silicon)](https://github.com/TrueSRO/TrueSRO/releases/latest/download/truesro-macos.zip) | `TrueSRO.app` |

1. **Unzip the download** into a folder you can write to.
2. **Copy your game files** into the included `pk2` folder. At minimum, copy `Data.pk2`,
   `Map.pk2` and `Media.pk2`. On macOS, keep `pk2` beside `TrueSRO.app`.
3. **Launch TrueSRO**, or open **TrueSRO Launcher** to set options and the language first. Choose a server from **LIST** or enter the address from your
   server operator. The default port is `15779`.
4. **Sign in** and create or select a character. For a new account, enter a username and
   password and select **Register** first.

[Client setup and troubleshooting](https://github.com/TrueSRO/TrueSRO/blob/dev/docs/CLIENT_SETUP.md) ·
[Controls and gameplay](https://github.com/TrueSRO/TrueSRO/blob/dev/docs/HELP_PLAYING.md)

## Run a local server

Download and extract the server ZIP, then copy your own `Media.pk2` into its `pk2` folder
so you can create a character. A local test needs no Go installation or database.

| Server download | Start from the extracted folder |
| --- | --- |
| [Windows (x64)](https://github.com/TrueSRO/TrueSRO/releases/latest/download/truesro-server-windows.zip) | Double-click `truesro-server.exe` |
| [Linux (x64)](https://github.com/TrueSRO/TrueSRO/releases/latest/download/truesro-server-linux.zip) | Run `./truesro-server` |
| [macOS (Apple silicon)](https://github.com/TrueSRO/TrueSRO/releases/latest/download/truesro-server-macos.zip) | Run `./truesro-server` |

Leave it running and connect the client to `127.0.0.1:15779`. With no arguments the
downloaded server accepts local connections only. **Stopping it clears your test world.**

The ZIP includes tools for [loading your own game data](server/README.md#reference-data).
See the [server setup guide](https://truesro.com/server/) to save progress with PostgreSQL.

## Contribute

- **Report a bug.** Type `/copy` in chat, review the report for private information, and
  [open an issue](https://github.com/TrueSRO/TrueSRO/issues/new) with steps to reproduce it.
- **Work on the code.** Start with the [Godot client](client/), [Go server](server/README.md)
  or [Rust asset readers](native/README.md). Follow the [contribution guide](CONTRIBUTING.md)
  and open pull requests against `dev`.

Please keep game files out of contributions. See the [asset and code policy](docs/LEGAL.md).

## Disclaimer & Acknowledgments

TrueSRO is an independent, community-driven open-source project. It is not affiliated with,
endorsed by, sponsored by, or officially connected to WEMADE MAX Co., Ltd., Joymax, or any
official Silkroad Online publisher.

Silkroad Online is a registered trademark of WEMADE MAX Co., Ltd. All original game assets,
artwork, characters, music, trademarks, and other intellectual property remain the property
of their respective owners.

TrueSRO's [MIT license](LICENSE) applies exclusively to its original source code. No rights
to third-party intellectual property are granted.

The client ships Google's [Noto Color Emoji](https://github.com/googlefonts/noto-emoji) font under
the [SIL Open Font License 1.1](client/fonts/OFL.txt).

**With respect and appreciation to the original developers, artists, and creators of
Silkroad Online, whose work inspired this project and brought together a community
that continues to thrive today.**

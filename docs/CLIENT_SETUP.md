# Client setup and troubleshooting

[Download TrueSRO](https://github.com/TrueSRO/TrueSRO/releases/latest) ·
[Controls](HELP_PLAYING.md) · [Debug tools](DEBUG_TOOLS.md) · [Project overview](../README.md)

## Before you start

Windows and Linux builds require a 64-bit x86 processor with SSE4.2. Use Windows 10 or later,
or Linux with glibc 2.34 or later. The macOS build requires Apple silicon.

Unzip the whole release into a folder you own. Keep the executable, libraries and data files
together so the client can find them and save updates. Copy your own game archives into `pk2`.
For example, a Windows installation includes these files.

```text
truesro-windows/
├── TrueSRO Launcher.exe
├── TrueSRO.exe
├── TrueSRO.pck
├── obot-gui.exe
├── obot.exe
└── pk2/
    ├── Data.pk2
    ├── Map.pk2
    └── Media.pk2
```

- **Effects and music.** If you have `Particles.pk2` and `Music.pk2`, copy them into the same folder.
- **Game cursors.** Optionally place your own `sro_client.exe` in `pk2` or beside TrueSRO.
  The client [reads the cursors](protocol/CURSOR.md) from that file. Otherwise it uses the system pointer.
- **Missing files.** Check the filenames and capitalization, particularly on Linux.
  Keep the archives intact. TrueSRO reads them directly.

### oBot

The bot runs inside the game: **Bot** in the System menu. Its own programs come with the game
too: `obot-gui` is the desktop app and `obot` is for the command line. On macOS they are in the
`oBot` folder. They play without the game being open;
[oBot's guide](https://github.com/TrueSRO/oBot#readme) explains how to set them up.

### The launcher

**TrueSRO Launcher** sets the resolution, brightness, graphics, sound and language, then starts
the game. You can also start the game directly. On macOS the launcher is in the `Launcher` folder;
leave that folder beside `TrueSRO.app`. This launcher downloads nothing unless
`setting/config.yaml` names a patch server:

```yaml
launcher:
  address: https://patch.example.org
  key: signing-key.asc
```

With the address and the key file from your server, both in `setting`, the launcher installs the
game and keeps it up to date. A server may also offer a launcher of its own that needs neither.

The launcher looks like the original when your archives (`.pk2` or `.pk3`) hold all of the original
launcher's pictures. Under `launcher:`, `home`, `guide` and `movie` set the pages those buttons
open, each with `https://` or `http://`. They don't need a patch server.

### First launch on macOS

Keep `pk2` and any `setting` folder beside `TrueSRO.app` in Finder. The app is signed ad hoc
and isn't notarized by Apple. If macOS blocks the first launch, verify that you downloaded
the official release before choosing **System Settings → Privacy & Security → Open Anyway**.

If the app can't find the archives or save an update, quit it. macOS can launch a downloaded
app from a temporary read-only location. Move the app out of its folder and back with Finder,
then reopen it.

## Connect to a server

Use **LIST** to choose a server if your installation has a configured list. Otherwise enter a
hostname or `host:port`. The client remembers the last address and uses port `15779` if you omit it.

- **On this computer**, start a [local server](LOCAL_DEVELOPMENT.md) and enter `127.0.0.1:15779`.
- **On another computer**, ask the operator for its address. The address `127.0.0.1` always points
  to your own computer.

On an TrueSRO server, enter a username and password and choose **Register** to create an account.
Once registration succeeds, log in. Some servers handle registration on their own website.

## Fix a black screen or a graphics crash

Try **Option → Video → Renderer (on restart) → Compatibility**, choose **Apply** and restart.
If you can't reach the menu, run `truesro-compatibility.bat` on Windows or
`./truesro-compatibility.sh` on Linux from the game folder. Compatibility requires OpenGL 3.3.

| Platform | Default graphics path |
| --- | --- |
| Windows | DirectX 12 on most systems. Some Intel graphics start with Vulkan. |
| Linux | Vulkan |
| macOS | Metal |

On Windows, **Option → Video → Graphics API (on restart)** lets you switch between DirectX 12
and Vulkan. Try DirectX 12 if resizing the window crashes Vulkan. If neither renderer starts,
check your graphics driver. For a crash with Forward+, try launching with `--render-thread safe`.

### How the client remembers the renderer

Windows can try the other graphics API before falling back to OpenGL. On Linux, keep
`libtruesro_native.so` beside the executable for the Vulkan startup check. If the game detects
a black 3D view or a previous graphics device failure, it can offer Compatibility for the next start.

The client saves renderer choices in `override.cfg`. A setting in `setting/config.yaml` takes
priority at startup. To force Compatibility, add this key under `display`.

```yaml
display:
  renderer: compatibility
```

To return to Forward+, set `renderer: forward_plus`, or remove the override in the YAML file
and choose **Forward+** in the menu. The Windows `graphics_api` setting accepts `vulkan` or
`d3d12`. Check the `RENDERER:` log line for the active renderer and driver. The `BLACKVIEW:`
line records the black-screen check.

## Recover after an update

The client checks for new releases when it starts. You choose whether to install one.
If the updated client won't start, keep a backup of the entire game folder. The simplest
recovery is to unzip the last working version from [Releases](https://github.com/TrueSRO/TrueSRO/releases)
into a fresh folder and copy your own `pk2` and `setting` folders across.

On Windows and Linux, an interrupted update may also leave backups with the suffix `.old-update`.
With the client closed, check that you have a complete set from the same update. Move the new
files aside and restore the backups to their original names.

- Both systems use `TrueSRO.pck`.
- On Windows, also restore `TrueSRO.exe` and `truesro_native.dll`.
- On Linux, also restore `TrueSRO.x86_64` and `libtruesro_native.so`.

If you're unsure which files belong together, use a fresh copy of the release. See the
[updater log examples](NATIVE_ON_WINDOWS.md#what-an-update-logs) for details.

## Report a problem

Type `/log` in chat to open the log folder, or `/copy` to copy a diagnostic report.
If the game closes before you can type, look for `TrueSRO log file:` in the startup output.
Common log locations include the following.

- Windows — `%APPDATA%\Godot\app_userdata\TrueSRO\logs\truesro.log`
- Linux — `~/.local/share/godot/app_userdata/TrueSRO/logs/truesro.log`
- macOS — `~/Library/Application Support/Godot/app_userdata/TrueSRO/logs/truesro.log`

Review the report for private details before sharing it. Include the client version, what you
did, what you expected and what happened. Leave game files out of [bug reports](https://github.com/TrueSRO/TrueSRO/issues/new).

# Client setup and troubleshooting

[Download OpenSRO](https://github.com/TheOpenSRO/OpenSRO/releases/latest) ·
[Controls](HELP_PLAYING.md) · [Debug tools](DEBUG_TOOLS.md) · [Project overview](../README.md)

## Before you start

Windows and Linux builds require a 64-bit x86 processor with SSE4.2. Use Windows 10 or later,
or Linux with glibc 2.34 or later. The macOS build requires Apple silicon.

Unzip the whole release into a folder you own. Keep the executable, libraries and data files
together so the client can find them and save updates. Copy your own game archives into `pk2`.
For example, a Windows installation includes these files.

```text
opensro-windows/
├── OpenSRO.exe
├── OpenSRO.pck
└── pk2/
    ├── Data.pk2
    ├── Map.pk2
    └── Media.pk2
```

- **Effects and music.** If you have `Particles.pk2` and `Music.pk2`, copy them into the same folder.
- **Game cursors.** Optionally place your own `sro_client.exe` in `pk2` or beside OpenSRO.
  The client [reads the cursors](protocol/CURSOR.md) from that file. Otherwise it uses the system pointer.
- **Missing files.** Check the filenames and capitalization, particularly on Linux.
  Keep the archives intact. OpenSRO reads them directly.

### First launch on macOS

Keep `pk2` and any `setting` folder beside `OpenSRO.app` in Finder. The app is signed ad hoc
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

On an OpenSRO server, enter a username and password and choose **Register** to create an account.
Once registration succeeds, log in. Some servers handle registration on their own website.

## Fix a black screen or a graphics crash

Try **Option → Video → Renderer (on restart) → Compatibility**, choose **Apply** and restart.
If you can't reach the menu, run `opensro-compatibility.bat` on Windows or
`./opensro-compatibility.sh` on Linux from the game folder. Compatibility requires OpenGL 3.3.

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
`libopensro_native.so` beside the executable for the Vulkan startup check. If the game detects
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
recovery is to unzip the last working version from [Releases](https://github.com/TheOpenSRO/OpenSRO/releases)
into a fresh folder and copy your own `pk2` and `setting` folders across.

On Windows and Linux, an interrupted update may also leave backups with the suffix `.old-update`.
With the client closed, check that you have a complete set from the same update. Move the new
files aside and restore the backups to their original names.

- Both systems use `OpenSRO.pck`.
- On Windows, also restore `OpenSRO.exe` and `opensro_native.dll`.
- On Linux, also restore `OpenSRO.x86_64` and `libopensro_native.so`.

If you're unsure which files belong together, use a fresh copy of the release. See the
[updater log examples](NATIVE_ON_WINDOWS.md#what-an-update-logs) for details.

## Report a problem

Type `/log` in chat to open the log folder, or `/copy` to copy a diagnostic report.
If the game closes before you can type, look for `OpenSRO log file:` in the startup output.
Common log locations include the following.

- Windows — `%APPDATA%\Godot\app_userdata\OpenSRO\logs\opensro.log`
- Linux — `~/.local/share/godot/app_userdata/OpenSRO/logs/opensro.log`
- macOS — `~/Library/Application Support/Godot/app_userdata/OpenSRO/logs/opensro.log`

Review the report for private details before sharing it. Include the client version, what you
did, what you expected and what happened. Leave game files out of [bug reports](https://github.com/TheOpenSRO/OpenSRO/issues/new).

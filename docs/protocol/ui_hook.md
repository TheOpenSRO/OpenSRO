# The UI hook (round 949, OURS)

A tool drives a menu, windows and HUD lines on the players' clients through the control API
(`docs/CONTROL_API.md`, "The UI hook"). This page is the wire between the server and the client.
Everything here is OpenSRO's own design: the original game has nothing of the kind.

**Nothing without a tool.** The client says once that it can show the hook. The server sends it
something only when a tool has put up a menu, a window or a HUD line. With no tool, no UI packet
goes to any client, and the client shows no button.

## On the wire

Six messages in OpenSRO's own framing, in the low range beside the device and bot hellos. All
integers are little-endian. `str` is a `u16` byte length and that many bytes of UTF-8.

| Opcode | Direction | Body |
|---|---|---|
| `0x0140` `uihook.OpHello` | client -> server | `u8 version` (1). |
| `0x0141` `uihook.OpMenu` | server -> client | `u8 count`, then `count` x (`str id`, `str label`). The whole menu, replacing the one shown; `count` 0 takes the button away. |
| `0x0142` `uihook.OpWindow` | server -> client | `str id`, `str document`. One window, opened, or replaced in place when one of that id is up. The document is the window's JSON in its canonical form: only the known fields, no spaces, no HTML escaping, at most 32,000 bytes. |
| `0x0143` `uihook.OpClose` | server -> client | `str id`. The window closes (the tool's DELETE, or a new character entering). |
| `0x0144` `uihook.OpHud` | server -> client | `u8 set`, `str id`, `str text`, `u8 countdown`, `u32 ms`. `set` 1: the line is set or replaced; 0: removed (`text` empty, `countdown` and `ms` 0). With `countdown` 1 the client counts `ms` down to 0 by itself. |
| `0x0145` `uihook.OpReport` | client -> server | `u8 kind`, then by kind: 1 (a menu entry picked) `str entry`; 2 (a button pressed) `str window`, `str button`, `u8 n`, `n` x (`str input id`, `str text`), `u8 m`, `m` x (`str pick id`, `u16 row`); 3 (the player closed a window) `str window`. |

Test vectors (`server/internal/uihook` `TestMenu`, `TestHud`, `TestReports`; `client/scripts/ui/hud/server_window_test.gd`):
the hello is `01`; a menu pick of `events` is `01 06 00 65 76 65 6e 74 73`; a HUD line removed is
`00`, the id, `00 00`, then `00 00 00 00 00`.

**A button of its own (round 1181, client).** The entry `of.autoequip` is drawn as a button beside the
menu's, with `maxiguard\menu\images\autoequip.png`, `_focus.png` and `_onpress.png`, and is then not in
the menu. The pick is the same report 1. A client without those files, or an older one, shows it in the
menu.

### When

- **The hello**: once per connection, right after the client's login is accepted (OpenSRO's own
  login answer, or the gateway's login answer). The server takes it only from a logged-in
  session. A hello before the login, or one whose version is 0 or missing, is ignored. A version
  above the server's is taken as the server's own.
- **The menu** goes to a client that said hello when its character enters the world, when a tool
  puts a new menu up, and when the hello comes after the entry.
- **Windows and HUD lines** go when a tool puts them up or takes them down. They belong to the
  character: when a session's character enters the world again (after a return to character
  select), the server closes what an earlier character had up and forgets it.
- A teleport or a zone load sends nothing again: the client keeps what it has and draws it again.
- **Reports** are taken only from a client that said hello, whose character is in the world. The
  server drops (and counts in `opensro_ui_reports_dropped_total{reason}`) a report it cannot read,
  one naming a menu entry, window, button, input or pick the player was not sent (or a row past
  its rows), and any beyond 5 in one second. A close always takes the window off the server's
  list. A report the server takes becomes one event (`ui_menu`, `ui_action`, `ui_closed`).

### The client

- `client/scripts/net/ui_hook_net.gd` (`UiHookNet`, the `NetClient.ui_hook` module) reads and
  writes the messages and keeps the state: the menu, the windows' documents, the HUD lines with
  their end times. `NetClient` sends the hello after the login and forgets the state at a
  disconnect. A client on the original's wire (`retail` mode) never sends it.
- `client/scripts/ui/hud/server_ui.gd` (`ServerUi`, on `HudPanels`) draws it: the menu's button in
  the alarm column (the archive's guide icon), the windows (cascaded on first open), the HUD lines
  over the top centre of the screen. It reports the player's picks, presses and closes.
- `client/scripts/ui/hud/server_window.gd` (`ServerWindow`, a `HudWindow`) is one window, built
  from the game's System window frame and parts as the built-in bot's window is. Every window
  starts with the fixed anti-phishing line ("From the server. The game never asks for your
  password.") in the client's own words. A replace keeps the window's place, its tab, its tables'
  scroll and what the player typed. A table draws ten rows at a time: MEASURED, a 200-row window
  is built in about 3 to 4 ms on the render box.
- When the HUD is built again (a zone load), each window comes back where the player left it.

### Compatibility

- **An older server** drops the hello, as its handler chain drops any opcode nobody handles; it
  never sends `0x0141..0x0144`. The client shows no button.
- **An older client**, the original client and a bot with no client never send the hello. The
  control API refuses windows and lines for their characters (409 `ui_unsupported`) and sends them
  nothing. `GET /v1/players` shows `"ui": false` for them.
- **A newer document version**: the hello carries the client's version, and the server answers in
  its own. A client ignores a block kind it does not know.

### For a filter in front of the server

A filter that sits between the clients and the server (a proxy that passes only the opcodes it
knows) must pass, after the login:

- client -> server `0x0140` (exactly one byte) and `0x0145` (at most a few KiB);
- server -> client `0x0141`, `0x0142`, `0x0143`, `0x0144`.

Dropping `0x0140` turns the hook off for that client (the API answers `ui_unsupported`); dropping
`0x0145` loses the players' presses. A filter that wants to show its own windows does not need to
forge any of these: it calls the control API.

## In the code

- `server/internal/uihook/uihook.go`: the document, its checks and limits, the canonical form and
  the six messages.
- `server/internal/session/ui949.go`: each session's state, the hello and reports
  (`UIHandler`), the menu at the world entry (`uiAfterEnter`), and the control API's half
  (`ControlUI`).
- `server/internal/control/ui949.go`: the routes.

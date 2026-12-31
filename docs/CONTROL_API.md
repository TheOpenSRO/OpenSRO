# The control API (round 906, OURS)

A small HTTP/JSON API on the game server for an operator's tools: a control panel, a bot, a
proxy such as OpenFilter. You can read the status, the settings and who is online. You can change
the server rules live, send notices now or on a schedule, set the welcome line, and kick, mute
and ban. Since round 908 you can also follow a feed of what the server refuses and enforces by
itself: refused logins, kicks, a muted player's dropped chat, refused trades, and every mute and
ban (see "Events"). Since round 921 you can send one player a line, give silk to any account
and put an item into an online character's bag ("Grants"), and the feed also carries the
game's own facts: uniques, player kills, exchanges, stall sales, high pluses and level-ups.
Since round 923 a tool can also read characters, their items and pets, the account and guild
storage, the guilds and the unions, online or offline ("Reads"), and ask which optional route
groups this server offers and which are turned off ("Capabilities").

**The API offers primitives; policy lives in tools.** It says what happened and does what it is
told, one plain step at a time. It never decides why or when: silk per hour online, a reward for
a unique, a greeting for a new player, a leaderboard are a tool's own rules, built from these
steps. The game runs complete without any tool, and nothing in it waits for one.

The original game has nothing like this; all of it is OURS. It holds no game rule of its own.
Every change goes through the same code as the GM console (`internal/gm`): the same checks, the
same refusal texts and the same stores. A mute from the API is a GM `/restrict ... chat`. A ban is
a `/block` or a `/devban`, and a kick is a `/kick`. The settings are round 904's registry
(`internal/settings`), and the registry checks every value.

Code: `server/internal/control` (HTTP, tokens, state file), `server/internal/announce` (the
notice schedule), `server/internal/settings/fields.go` (the settings by name),
`server/cmd/server/control.go` (flags and wiring), `server/internal/session/control906.go`
(the player list), `server/internal/events` (the event feed, round 908). Round 921:
`server/internal/control/grants921.go` (the grants), `server/internal/gm/grant921.go` (the silk
grant), `server/internal/session/control921.go` (the grants' packets) and
`server/internal/session/events921.go` (the game's events). Round 923:
`server/internal/control/capabilities.go` (the route groups), `reads.go`, `characters.go` and
`guilds.go` (the reads), `server/internal/session/control923.go` (the live state),
`server/cmd/server/control923.go` (the read stores and `-control-disabled-routes`). Round 924:
`server/internal/control/writes924.go` (the writes), `server/internal/session/control924.go` (their
game side), `server/internal/guild/admin924.go` (the rename, level and union-leader stores) and
`server/cmd/server/control924.go` (the wiring and `-control-enabled-routes`).

## Turning it on

The API is **off by default**. It listens only when `-control-addr` is set:

| Flag | Environment | Default | Meaning |
|---|---|---|---|
| `-control-addr` | `OPENSRO_CONTROL_ADDR` | empty (off) | `host:port` to listen on, e.g. `127.0.0.1:9470`. Must be a loopback address (`127.0.0.0/8`, `::1`, `localhost`) unless `-control-allow-remote` is set. Otherwise the server refuses to start (exit 2). |
| `-control-allow-remote` | `OPENSRO_CONTROL_ALLOW_REMOTE` | off | Allow a non-loopback `-control-addr` (including `0.0.0.0` and `:port`). The API has **no TLS**: put your own TLS proxy and firewall in front before you set this. The server logs a warning at startup. |
| `-control-token-file` | `OPENSRO_CONTROL_TOKEN_FILE` | empty | **Required** when the API is on (exit 2 without it, or when the file is missing, empty or malformed). This file holds the bearer tokens; see below. |
| `-control-state-file` | `OPENSRO_CONTROL_STATE_FILE` | empty (changes are runtime-only) | A JSON file where the API keeps its setting overrides and the notice schedule; see "Persistence". |
| `-welcome-text` | `OPENSRO_WELCOME_TEXT` | empty (none) | The welcome line each character gets on entering the world. `{name}` becomes the character's name. At most 512 bytes. It is also the registry field `welcome_text`. |
| `-welcome-as` | `OPENSRO_WELCOME_AS` | `notice` | How the welcome is shown. `notice` is the GM notice's look, but sent to that character only: a "(Notice):" chat line and the banner (0x3026 type 7). `banner` is the OURS big notice 0x00D8 that `OPENSRO_LOGIN_NOTICES` uses. It is also the registry field `welcome_as`. |
| `-control-events-size` | `OPENSRO_CONTROL_EVENTS_SIZE` | `10000` | How many of the newest events the feed (`GET /v1/events`) keeps in memory, 1 to 1,000,000. See "Sizing the ring". A bad value stops the server (exit 2). |
| `-events-plus-min` | `OPENSRO_EVENTS_PLUS_MIN` | `5` | Round 921: the lowest plus a successful reinforce reports as a `plus_reached` event, 1 to 250. A bad value stops the server (exit 2). |
| `-control-disabled-routes` | `OPENSRO_CONTROL_DISABLED_ROUTES` | empty (none) | Optional route groups to turn off, comma-separated (round 923, e.g. `characters.read,storage.read`): their routes answer 403. It is also the registry field `control_disabled_routes`; see "Capabilities". An unknown group stops the server (exit 2). |
| `-control-enabled-routes` | `OPENSRO_CONTROL_ENABLED_ROUTES` | empty (none) | Round 924: the groups that are **off by default** to turn on, comma-separated: `items.take`, `guilds.manage`, `unions.manage` (taking items and gold; kicking a member, changing a master, disbanding a guild; a union's changes). It is also the registry field `control_enabled_routes`; `control_disabled_routes` wins over it. An unknown group stops the server (exit 2). |

The startup log shows `control API listening (round 906; docs/CONTROL_API.md) addr=... tokens=N
state_file=...`.

## Tokens

The token file has one token per line, either `name:secret` or just `secret`. A bare secret is
named `default`. Blank lines and lines starting with `#` are skipped.

- A name is 1-32 characters of `[A-Za-z0-9_.-]`, and names must be unique.
- A secret is at least 16 printable characters with no spaces. Make one with `openssl rand -hex 32`.

```
# /etc/opensro/control-tokens   (chmod 600)
panel:3f9c...e1
openfilter:a71b...0c
```

A request carries `Authorization: Bearer <secret>`. When there is no header, the scheme is not
`Bearer` or the secret is not in the file, the answer is **401** with
`WWW-Authenticate: Bearer realm="opensro-control"`. The server checks the token before it looks
at the path, so an unknown path without a token is also 401.

Tokens are compared in constant time. The server keeps only each secret's SHA-256 and compares
the presented token's hash against every entry, without stopping early. The secret never appears
in the log, in an error message or in an answer. Only the token's **name** does, as the audit's
`who`. A refused request logs one WARN line with the remote address, method and path. The server
warns at startup when the token file can be read by its group or others. To change tokens, edit
the file and restart the server.

## Requests and answers

Every path starts with `/v1`. Bodies are JSON, one object, and unknown fields are refused. The
limits are:

- a body of at most 64 KiB (413);
- headers of at most 8 KiB;
- 5 s to read the headers, 10 s to read the request, 15 s to write the answer;
- 10 s for a request to run.

Every error has the same shape:

```json
{"error": {"code": "refused", "message": "account bob (character Bram) is already blocked until ... ; /unblock it first"}}
```

| Status | `code` | When |
|---|---|---|
| 400 | `bad_request` | The body is not one JSON object, has an unknown field or a value of the wrong type, gives a target the wrong way or a length out of range, or the settings registry refuses a value. The message says why. |
| 401 | `unauthorized` | There is no valid bearer token. |
| 403 | `disabled` | The route's optional group is turned off on this server (round 923, `control_disabled_routes`), or (round 924) is off by default and not turned on (`control_enabled_routes`); see "Capabilities". The message names the setting. |
| 404 | `not_found` | Unknown path, no such schedule entry, no logged-in device with that tag, or (round 923) no character, account, guild or union with that name or id. |
| 405 | `method_not_allowed` | The path exists but not for this method. `Allow` lists the methods it takes. |
| 409 | a word (round 924) | A write the game's rules refuse: `trading`, `not_enough`, `storage_in_use`, `is_master` and the others in "Writes". The message says why and what to do. |
| 409 | `refused` | The GM rule refused the action. The message is the console's own text, for example "no character named X is in the world", "... is already chat-banned ...", "... is a GM account ...", "this PC is already banned ...". |
| 413 | `too_large` | The body is over 64 KiB. |
| 500 | `internal` | A store or the state file failed. Nothing was changed. |
| 503 | `unavailable` | This server has no such part, for example no device-ban store. |

## Endpoints

Times are RFC 3339 in UTC. "Target" means exactly one of `character` (a character's name),
`account` (an account's user name) or, where allowed, `device`. A `device` is the 12-hex tag that
`GET /v1/players` shows: any prefix of 8 or more hex characters that **exactly one** logged-in
device starts with, or the full 64-hex id. An offline device needs its full id.

A length is `{"minutes": N}` (1 to 5,256,000, that is 3650 days, the console's limit) or
`{"forever": true}`.

| Method | Path | Body | Answer (200 unless noted) | Errors |
|---|---|---|---|---|
| GET | `/v1/status` | none | `{"api":"v1","version","started_at","uptime_seconds","capacity","inspection","bot_policy","players_online","accounts_online","bots_online"}`. `players_online` counts characters in the world; `accounts_online` counts logged-in accounts. `capacity` and `inspection` are the live registry values. Round 907: `bot_policy` is the live policy on declared bots (`allowed`, `builtin` or `refused`) and `bots_online` counts the sessions whose client declared a bot and was accepted, at character select or in the world (`docs/protocol/bot_hello.md`); a bot that does not declare itself is not counted. | 401 |
| GET | `/v1/settings` | none | `{"settings":{<every field>},"overrides":[names],"persistent":bool}`. `overrides` lists the fields the API has changed from the boot values; `persistent` says whether a state file keeps them. | 401 |
| PATCH | `/v1/settings` | `{"<field>": value, ...}`, one or more. `null` drops a field's override, so the value from the flags at boot comes back. | `{"changed":[names whose value moved],"settings":{...},"overrides":[...],"persistent":bool}` | 400 for an unknown field, a wrong type or a value the registry refuses. Nothing changes: the patch is checked as a whole. 500 if the state file cannot be written; nothing changes then either. |
| GET | `/v1/players` | none | `{"count":N,"players":[{"name","account","account_id","character_id","level","zone","region","x","z","local","ip","device","connected_since","bot","hwan_level","job_suit","pk_state","berserk"}]}` sorted by name. `local` (round 927) is where the player stands as `PATCH /v1/characters/{name}` takes a position back; see "Region-local positions". `device` is the 12-hex tag, or `-` for a client that sent none. `connected_since` is when the account logged in. `bot` (round 907) is the kind of bot the character's client declared and the server accepted, `external`, `beside-client` or `builtin`; the field is absent when none is on. Round 931: `hwan_level` is the title (0 for none), `job_suit` the job suit worn (`trader`, `thief`, `hunter` or `none`), `pk_state` the PvP state (`neutral`, `assaulter` or `murderer`) and `berserk` whether a berserk runs now; see "Reads". | 401 |
| POST | `/v1/notice` | `{"text":"..."}` | `{"ok":true,"text":"<as sent>","reached":N}`. This is exactly the GM `/notice`: every character in the world gets a "(Notice):" line and the banner (S->C 0x3026, type 7, no sender). | 400 for empty text (after trimming), more than 512 bytes or invalid UTF-8 |
| GET | `/v1/notices/schedule` | none | `{"schedule":[{"id","text","every_minutes","start","end","next"}]}`. `next` is when the entry fires next, or `null` once it has ended. | 401 |
| POST | `/v1/notices/schedule` | `{"text","every_minutes"[, "start"][, "end"]}` | **201** `{"ok":true,"entry":{...},"schedule":[...]}` | 400: the text follows the notice's rule; `every_minutes` is 1-10080; `end` must come after `start`; at most 100 entries |
| PUT | `/v1/notices/schedule` | `{"schedule":[entries]}` | `{"ok":true,"schedule":[...]}`. Replaces the whole list and numbers it again from 1. | 400 when any entry is bad. It is all or nothing, and the message names the entry. |
| DELETE | `/v1/notices/schedule/{id}` | none | `{"ok":true,"removed":{...},"schedule":[...]}` | 404 when there is no such entry |
| POST | `/v1/kick` | target (`character` or `account`) | `{"ok":true,"message":"kicked Bram"}`. This is the GM `/kick`. A character must be in the world; an account's connection is ended wherever it is. | 409 "no character named X is in the world", "X is not connected" |
| POST | `/v1/mute` | target (`character` or `account`), length, `"reason"` (optional) | `{"ok":true,"message","punishment":{...}}`. This is the GM `/restrict <name> chat`: the account's chat ban. Each line the player sends is then dropped and answered with 0x3405 (the original's chat-ban answer). | 409 when already chat-banned or a GM account; 400 for the length |
| DELETE | `/v1/mute`, or POST `/v1/unmute` | target | `{"ok":true,"message"}` | 409 when not chat-banned |
| POST | `/v1/ban` | target (`character`, `account` or `device`), length, `"reason"` (optional) | Account or character: `{"ok":true,"message","punishment":{...}}`. This is the GM `/block`: the login block, the account's connection ended, and a later login refused with the reason and end date. Device: `{"ok":true,"message","device_ban":{...}}`. This is the GM `/devban`: every account on the PC is disconnected, and the PC's logins are refused before the password. | 409 when already blocked or banned, a GM account, a PC a GM is logged in from, or a client without a device id; 404 or 409 for a device tag that matches none or several |
| DELETE | `/v1/ban`, or POST `/v1/unban` | target. A `device` here may be the tag of an offline device (the console's `/devunban` rule). | `{"ok":true,"message"}` | 409 when not banned |
| GET | `/v1/bans` | none | `{"accounts":[punishment...],"devices":[device_ban...]}`: every account punishment in force (login blocks, chat bans, trade bans, from the API or the console; newest first) and every device ban in force. | 401 |
| GET | `/v1/events?after=<id>&boot=<boot>&limit=<n>&wait=<s>` | none | `{"boot","events":[event...],"next","reset","missed"}`, the events after `after`, oldest first. With `wait`, an empty answer waits up to that many seconds for the next event (a long poll). See "Events". | 400 for an unknown parameter or a value out of range; 503 without a feed |
| POST | `/v1/message` | target (`character` or `account`), `"text"`, `"as"` (optional), `"from"` (whisper only), `"request_id"` (optional) | `{"ok":true,"as","character","account"[,"from"][,"request_id"]}`. One line to one player in the world (round 921, "Grants"). | 400 for the text (the notice's rule), an unknown `as`, a `from` that is not a name; 404 when the player is not in the world; 409 when the player blocks whispers from that `from`; 503 without the session layer |
| POST | `/v1/silk` | target (`character` or `account`), `"amount"`, `"kind"` (optional), `"reason"` (optional), `"request_id"` (optional) | `{"ok":true,"account","account_id"[,"character"],"kind","amount","changed","balance","balances":{"silk","gift","point"},"online"[,"request_id"]}` (round 921, "Grants"). | 400 for the amount or kind; 404 when no such account or character; 503 without a silk store |
| POST | `/v1/items` | `"character"`, `"item"` (id or code name), `"count"` (optional, 1), `"plus"` (optional, 0), `"request_id"` (optional) | `{"ok":true,"character","account","item":{"id","code","plus","count"},"slots":[bag slots][,"request_id"]}` (round 921, "Grants"). | 400 for an item the table lacks, a count over its stack, a plus on a non-equipment item or over `max_plus`; 404 when the character is not in the world; 409 when the bag has no room (nothing is given); 503 without an item table |
| GET | `/v1/capabilities` | none | `{"api","version","routes":{"<group>":bool},"disabled":[...]}`: the optional route groups and whether each answers (round 923, "Capabilities") | |
| PATCH, POST, DELETE | `/v1/characters/{name}`, `/v1/characters/{name}/items/{bag}/{slot}`, `/v1/accounts/{name}/storage/items[/{slot}]`, `/v1/guilds/{guild}`, `/v1/guilds/{guild}/storage/items[/{slot}]`, `/v1/guilds/{guild}/members/{character}`, `/v1/guilds/{guild}/master`, `/v1/unions/{id}`, `/v1/unions/{id}/guilds/{guild}`, `/v1/unions/{id}/leader` | see "Writes" | The admin writes (round 924, "Writes") | 400, 403, 404, 409, 503 |
| GET | `/v1/characters`, `/v1/characters/{name}`, `/v1/characters/{name}/items`, `/v1/accounts/{name}/storage`, `/v1/guilds`, `/v1/guilds/{guild}`, `/v1/guilds/{guild}/storage`, `/v1/unions`, `/v1/unions/{id}` | `?q=&limit=&offset=` on the lists, none on the rest | Read-only views, online or offline (round 923, "Reads") | 400 bad parameter, 403 group turned off, 404 no such name or id |

A `punishment` is `{"serial","account_id","account","type":"login|login_inspection|trade|chat","reason","executor","begin","end"}`.
`end` is `null` for forever. A `device_ban` is
`{"serial","device":"<12-hex tag>","reason","executor","character","begin","end"}`. The full device
id is never shown. A record the API made has `executor` set to `control:<token name>`, and its
description reads `control API: <action> by token <name>`. A console record has the GM's account.

### Grants (round 921)

Three plain steps a tool builds its rules from. Each changes one player or account and says
exactly what it did. Each writes one audit line and one event naming the token (`by`:
`control:<token name>`).

**`POST /v1/message`**: one line to one player in the world, on the client's own packets. The
text follows the notice's rule (1 to 512 bytes of UTF-8 after trimming). `as` is:

| `as` | What the player sees | Packet |
|---|---|---|
| `system` (the default) | A "(Notice):" line in the chat and the notice banner: the GM notice's look, sent to that player alone (as the welcome's `notice`). | 0x3026 type 7 |
| `whisper` | A whisper "name(FROM):text" in the chat, from `from` (default: the server's name, the live setting `server_name` since round 936, "OpenSRO" by default). `from` is 1 to 32 bytes with no spaces; when the server's name has a space or is longer, a whisper must give `from` (400 otherwise). A player who blocks whispers from that name gets nothing, and the answer is 409. | 0x3026 type 2 |
| `banner` | OpenSRO's big notice across the screen (as the welcome's `banner`). | 0x00D8 (OURS) |

The original's blue warning banner takes a text key from the client's text table, not free
text, so it cannot carry a tool's line; `banner` is OpenSRO's own. The audit line keeps the
length (`bytes`), not the text, and the event never holds the text.

**`POST /v1/silk`**: adds `amount` to one balance of an account; a negative amount takes away,
never below 0 (`changed` is what actually moved). `amount` is a whole number, not 0, from
-1,000,000 to 1,000,000. Name the account (`account`) or one of its characters (`character`).
The account need not be online: the balance is the account's. When one of its characters is in
the world it sees the new balance at once (0x3154 with the change, then 0x3153 with the three
balances, as the GM's `/silk`), and `online` is true. `kind` is one of:

| `kind` | Balance | Where the player sees it |
|---|---|---|
| `silk` (the default) | own silk (`accounts.silk_own`) | the Item Mall's Silk row |
| `gift` | gift silk (`accounts.silk_gift`) | the Item Mall's Gift Silk row |
| `point` | silk points (`accounts.silk_point`), the third balance 0x3153 carries | the Item Mall's point row ("P"); spent on mall goods whose price takes points |

`reason` (at most 256 bytes) goes into the audit line and the event as it is.

**`POST /v1/items`**: puts `count` of an item into the bag of a character in the world, as the
GM's `/give` does, in one transaction with its plus; the client is then sent its bag. `item` is
the item table's id (a number, or a string of digits) or its code name (any case). `count` is 1
to the item's stack size; `plus` only on equipment, up to the live `max_plus`. The item goes to
the first slot with room (a stack first). A bag without room refuses the whole grant: nothing is
given and nothing drops to the ground. An offline character is not served (404): there is no
delivery chest yet (OPEN).

**`request_id`** (optional, all three): 1 to 64 of `A-Z a-z 0-9 . _ : -`, chosen by the tool, for
example `vote-2026-12-15-bob`. A retry with the same token, endpoint and `request_id` within 24
hours does nothing and answers the first answer again, with the header `Idempotent-Replay: true`;
a retry while the first is still running waits for it. The same `request_id` with a different
request is 409. For silk and items the id is also written in the game's own once-only ledger
(`economy_ops`) inside the grant's transaction, so the grant happens once even when the first
answer was lost or the server restarted between the two: such a retry answers
`"duplicate": true` and a `message` saying nothing was changed, with the balances (silk) as they
are now. A request that failed (400, 404, 409, 500) leaves nothing behind, and its retry runs
again. A message has no ledger: after a restart, its retry is sent again.

Audit lines:

```
level=INFO msg="control API" who=panel what=message target="character Aria" before=- after="{\"as\":\"system\",\"bytes\":27,\"character\":\"Aria\"}" result=ok
level=INFO msg="control API" who=panel what=silk target="account bob" before=- after="{\"amount\":250,\"balance\":250,\"changed\":250,\"kind\":\"silk\",\"reason\":\"weekly vote\",\"request_id\":\"vote-1\"}" result=ok
level=INFO msg="control API" who=panel what=items target="character Aria" before=- after="{\"item\":{\"id\":9001,\"code\":\"ITEM_TEST_BLADE\",\"plus\":3,\"count\":1},\"request_id\":\"drop-1\",\"slots\":[13]}" result=ok
level=INFO msg="control API" who=panel what=items target="character Aria" before=- after=- result=refused reason="no room in Aria's bag for 1 x ITEM_TEST_BLADE: nothing was given"
```

### The settings fields

`GET /v1/settings` lists every field of the registry by a stable snake_case name. The flags are
the boot values (`server/README.md`).

| Field | Type | Range | Flag |
|---|---|---|---|
| `exp_rate`, `party_exp_rate` | number (1 = 1x) | 1-1000 | `-exp-ratio`, `-exp-ratio-party` (a percentage there: 100 = 1x) |
| `sp_rate`, `party_sp_rate` | number; 0 follows the EXP rate | 0 or 1-1000 | `-sp-ratio`, `-sp-ratio-party` |
| `drop_item_rate`, `gold_rate` | number | 1-1000 | `-drop-item-ratio`, `-drop-gold-amount-coef` |
| `hwan_gain_factor` | number | 1-10 | env `OPENSRO_HWAN_GAIN_FACTOR` (a percentage there) |
| `max_players` | integer | 1-65535 | `-max-players` |
| `inspection` | bool | | `-inspection` |
| `max_users_per_ip` | integer, 0 = off | 0-65535 | `-max-users-per-ip`, read at **every login** since round 906 |
| `global_chat_min_level`, `exchange_min_level`, `stall_min_level`, `party_match_min_level` | integer, 0 = none | 0-255 | the `-...-min-level` flags |
| `party_create_min_level` | integer | 0-255 | `-party-create-min-level` |
| `global_chat_delay_seconds`, `exchange_delay_seconds`, `stall_delay_seconds` | integer seconds | 0-86400 | the `-...-delay-seconds` flags |
| `logout_seconds`, `logout_trade_seconds` | integer seconds | 0-255 | `-logout-seconds`, `-logout-trade-seconds` |
| `max_plus` | integer | 0-250 | `-max-plus` caps the base. An advanced elixir can add +1 or +2 |
| `level_cap` | integer, 0 = the level table's own | 0-255 | `-level-cap` |
| `welcome_text` | string, `{name}` substituted | 0-512 bytes | `-welcome-text` |
| `welcome_as` | `"notice"` or `"banner"` | | `-welcome-as` |
| `bot_policy` | `"allowed"`, `"builtin"` or `"refused"` | | `-bot-policy` (round 907), read at **every bot hello**: a change applies to the declarations from then on, sessions already accepted stay (`docs/protocol/bot_hello.md`) |
| `max_bots_per_ip` | integer, 0 = off | 0-65535 | `-max-bots-per-ip` (round 907), read at every bot hello |
| `blocked_skills` | array of skill ids or code names (strings or whole numbers); `[]` or `null` = none | at most 4096 entries | `-blocked-skills` (round 913, a comma-separated list there). An entry blocks its **whole skill group**: name any level of a skill and every level is blocked, learned or used. Read at every skill use and learn |
| `blocked_items` | array of item ids or code names | at most 4096 entries | `-blocked-items` (round 913), read at every item use |
| `blocked_jobs` | array of `"trader"`, `"thief"`, `"hunter"` (or 1, 2, 3; `"robber"` = thief) | | `-blocked-jobs` (round 913), read at every job join and every job suit put on |
| `control_disabled_routes` | array of route group names; `[]` = none | the groups `GET /v1/capabilities` lists | `-control-disabled-routes` (round 923): the control API's optional groups turned off, read at every request. An unknown name is refused |
| `control_enabled_routes` | array of route group names; `[]` = none | the groups `GET /v1/capabilities` lists | `-control-enabled-routes` (round 924): the groups that are off by default turned on (`items.take`, `guilds.manage`, `unions.manage`), read at every request. `control_disabled_routes` wins. Naming a group that is on by default changes nothing. An unknown name is refused |
| `max_jobs_per_ip`, `max_jobs_per_device` | integer, 0 = off | 0-65535 | `-max-jobs-per-ip`, `-max-jobs-per-device` (round 913): how many characters from one address (the PROXY-v2 real one behind a proxy) or one device may wear a job suit at once. GM accounts are exempt (the user's decision). Read when a suit goes on |
| `rules` | array of rule objects; `[]` or `null` = none | at most 256 rules | `-rules-file` (round 934; env `OPENSRO_RULES_FILE`): a JSON file holding the same array. Skills, items or actions refused only where a rule's scope holds; see "Scoped rules (round 934)". Read at every request a rule can refuse |
| `stack_sizes` | object, default `{}` | 1 to 32767 items per slot | Live limits for categories of stackable items. Each update replaces the object. Omitted categories keep their individual server limits. See [Stack sizes](#stack-sizes). |
| `durability_enabled` | boolean | default `true` | When false, weapons, shields and armour stop wearing in combat and a failed reinforcement cannot add a durability flaw. Repairs still work. Existing damage, item destruction and enhancement loss are unchanged. |
| `weather_enabled` | boolean | default `true` | Show the current regional weather. `false` clears rain and snow immediately on receipt. See [climate tables](protocol/weather.md) for `-climate-dir`. |
| `seasonal_decorations` | array of up to five objects | default `[]` | Each `set` may occur once. Omitted sets are off. The server evaluates the schedule even when the panel is closed. A set's event NPCs come and go with it (round 1103): `christmas` Santa So-Ok, `summer` the carnival managers, `newyear` four visitors in Jangan. |
| `minimap_buttons` | object | distinct integers 1 through 12 | Default `{"macro":1,"chest":2,"server_menu":3,"quests":4,"letters":5}`. Send all five keys. The numbers give the order, left to right, then down: the shown icons fill the places from the first without a gap (client round 1187; an older client keeps each at its own number). |
| `new_player_gifts` | boolean | default `false` | Whether new players start with the three gifts below (round 1294, OURS). The boot value is `true` when any of their flags is given. The amounts stay while it is off |
| `new_account_silk` | integer | 0-1,000,000,000 | `-new-account-silk` (env `OPENSRO_NEW_ACCOUNT_SILK`): own silk for an account registered from now on. Accounts that exist get nothing |
| `new_character_gold` | integer, 0 = the server's own start (1,000) | 0-1,000,000,000,000 | `-new-character-gold` (env `OPENSRO_NEW_CHARACTER_GOLD`): what a character created from now on carries |
| `new_character_items` | array of `"CODE_NAME:count"` (or `"id:count"`; no count = 1); `[]` = none | at most 32 entries, 1-100,000 each, items of the server's table | `-new-character-items` (env `OPENSRO_NEW_CHARACTER_ITEMS`): put into a new character's bag besides the clothes and weapon it chose. A count above the stack size takes several slots; what does not fit is left out, with a WARN line |
| `server_name` | string | 1-64 bytes of UTF-8 text, no control character, no space at either end | `-retail-shard-name` (env `OPENSRO_RETAIL_SHARD_NAME`, default `OpenSRO`; round 936): the server's name. The retail front door's server list (0xA101) names it at **every list**, so a client sees a change the next time it opens the list; the API's message uses it as the default whisper sender. A bad boot value stops the server (exit 2) |

The three world settings reach connected clients on the next one-second
tick. A decoration has a `set` (`christmas`, `halloween`, `summer`, `obt` or `newyear`)
and a `mode` (`on`, `off` or `scheduled`). A schedule requires RFC 3339
`start` and `end` timestamps with offsets. It includes the start and
excludes the end. An on or off entry may keep the pair for later. Each
PATCH replaces the full array. For example, this turns on summer and
schedules Christmas for one week.

```json
{"seasonal_decorations":[
  {"set":"summer","mode":"on"},
  {"set":"christmas","mode":"scheduled","start":"2027-12-24T00:00:00Z","end":"2027-12-31T00:00:00Z"}
]}
```

The answer shows a list in its canonical form: a decimal id as a number string (`"7001"`), a code
name in capitals, a job kind by its name (`"thief"`), each once, in the order given. The state
file keeps the list as it was sent and canonicalises it when it loads. An entry that is not a
known skill or item (or not a job kind) refuses the whole PATCH with 400 and names every bad
entry, for example `blocked items: no such item: "ITEM_GONE", "123456"`; the same list in a flag
or its environment variable stops the server at boot (exit 2).

What a player of a refused rule sees (round 913; `docs/WORLD_ISSUES.md` has the codes):

- **A blocked skill, used:** the skill is not cast, and the system line reads "The behavior is not
  allowed." (the client's own text for skill error 0x3044). **Learned or raised:** the learn is
  refused with the line "This skill cannot be learned on this server." (OURS) and no SP is spent.
  The rules apply to GM accounts too.
- **A blocked item:** the item is not used (nothing is spent) and the client's own "The selected
  item is unusable." shows as a banner and a system line (code 0x183e).
- **A blocked job:** the guild's join is refused with the client's own "The requested order
  cannot be carried out." (0x4817, a banner and a line), and no fee is taken. A character
  already in that job keeps it, but cannot put that job's suit on (0x18a3, the client's "Cannot equip job item.").
- **A job limit reached:** the suit is not put on (0x18a3). Joining a job is never limited,
  because it puts no suit on. A character already wearing a suit when it logs in past the limit,
  or when the limit is lowered, keeps it: nobody is kicked or stripped, and the limit counts at
  the next suit put on. GM accounts are exempt (the user's decision): a GM is never refused a
  suit by a job limit, and a GM's suit does not count against anyone else from the same address
  or device (the staff are the `-gm-accounts` list, as for the capacity); the blocked skills,
  items and jobs still apply to GMs. An unknown address, or a client with no device id, is never
  limited. The count
  is this server process's own (a cluster's other world servers are not counted).

**Login settings (round 936).** The server name is the one login setting that exists, and it is
live (`server_name` above). Two things read at restart only stay flags and are not settings:
the shard's id (`-retail-shard-id`) and the front door's addresses. **There is no captcha**:
OpenSRO's login asks no image code. The retail front door skips that step
(`docs/protocol/opcodes/gateway.md`) and OpenSRO's own login has none, so there is no captcha
setting; `GET /v1/capabilities` says so (`"login":{"captcha":false}`).

The registry's `Validate` sets the ranges, and a refusal quotes it, for example
`max players 0: want 1..65535`. The game reads a change at its next use. A rate applies to the
next kill, a level minimum to the next request. The capacity and inspection apply to the next
server-list status and the next login, and the per-IP limit to the next login. The welcome
applies to the next world entry.

### Scoped rules (round 934)

`rules` refuses a skill, an item or an action **only where a rule's scope holds** for the
character: in some regions, zones or instance worlds, in a town or out of one, in a job suit or
out of one. It is empty by default, and with no rule the game does exactly what it did before:
nothing is looked up. It is a generic primitive (OURS): the server knows no named policy, so a
tool or a third-party filter writes the rules it wants.

```json
PATCH /v1/settings
{"rules":[
  {"id":"no-cold-here","what":{"skills":["SKILL_CH_COLD_GIGONGSUL_B_01"]},
   "where":{"regions":[25000]},"message":"Cold skills are not allowed in this region."},
  {"id":"safe-towns","what":{"actions":["pk","stall"]},"where":{"town":true}},
  {"id":"no-deals-in-a-suit","what":{"actions":["exchange","trade"]},"where":{"job_mode":true}}
]}
```

| Key | Meaning |
|---|---|
| `id` | Required, unique: 1-64 of `A-Z a-z 0-9 . _ : -`. The events name the rule by it. |
| `what.skills` | Skill ids or code names, as `blocked_skills` takes them: an entry stands for its **whole skill group**. Refuses the skill's **use** (learning stays `blocked_skills`'). |
| `what.items` | Item ids or code names, as `blocked_items`: refuses the item's use. |
| `what.actions` | `exchange` (asking a player to exchange), `trade` (buying or selling goods at a specialty shop), `stall` (opening a stall, or entering one as a visitor), `party` (forming a party, inviting into one, a party-match entry or a request to join one), `pk` (striking another player or another player's pet or transport, by a blow or a skill: free PvP, a job fight, a guild war, a murder). Round 936: the teleport actions, see "Teleport rules and hours". Round 940: `berserk`, `trace`, `ride`, `restart`, `exit`, `drop`, `alchemy`, see "More actions (round 940)". |
| `where.regions` | 16-bit region ids (the reads' `region`, or `local.region`); a dungeon's id has bit 15 set and may be written negative, as the tables write it. |
| `where.zones` | Zone labels, as `GET /v1/players` reads them (`zone`), any case. |
| `where.worlds` | Instance world codes (the world's code in `-gameworld-dir`), any case: holds only inside a layer of that world. |
| `where.town` | `true`: in a town region; `false`: out of one. It needs the town table (`-regions-csv`); without it a rule with `town` never holds. |
| `where.job_mode` | `true`: wearing a job suit; `false`: not. |
| `message` | Optional, up to 256 bytes: a line the player is shown as well (a service line, OURS). |

**Matching.** A rule needs at least one entry in `what`. Every scope it gives must hold (a
region **and** a job suit), and any entry of a list will do (one of the regions). A rule with an
empty `where` holds everywhere. The rules are read in order; the first that refuses the thing and
holds answers. Where a character stands is its position now (the mover's point while it walks).
A two-sided action (an exchange, a party's formation or invitation, a fight) is refused when the
scope holds for **either side**; the one who asked is answered. GM accounts are not exempt (as
for round 913's lists).

**What the player sees** (the client's own words, the categories the client shows them under):

| Refused | Answer |
|---|---|
| a skill | round 913's skill refusal, "The behavior is not allowed." (0x3044); not cast |
| an item | round 913's "The selected item is unusable." (0x183e); nothing spent |
| `exchange`, `trade` | "The trade cannot be made normally." (0x181f, the exchange's and the item move's category 1; the closest fit, INFERRED) |
| `party` | "The request for the party denied." (0x2c0c, the party's category 2; INFERRED) |
| `pk` | "PK is disallowed on the current server." (0x3025, the engine's own answer when murder is off) |
| `stall` | no code of the stall's table fits (each names a cause), so round 904's way: a code the client shows nothing for, and the line "You cannot open a stall here." or "You cannot visit a stall here." (OURS) |

A rule's `message` is sent as a line too, and replaces the stall's default line. Each refusal is a
`rule_refused` event with `code: "scoped_rule"` and the rule's id in `rule` ("Events").

**Checked when set.** A refused PATCH (400) names the rule and the problem, for example
`rules: rule 0 ("x"): unknown action "duel" (want exchange, party, pk, stall, teleport, ...)`; an unknown
key is refused, a skill or item the tables do not have is refused as in
the blocked lists, and the same in `-rules-file` stops the server at boot (exit 2). The answer
and the state file show the rules canonical: code names in capitals, actions and zones in lower
case, world codes in capitals, a negative region as its 16-bit id, each list's entries once.

**Not scopes.** OpenSRO runs no fortress war (`server/internal/siege`), and no rule has been
written for the battle arena or Capture the Flag (rounds 1040, 1041), so there is no such scope: `fortress_war`, `arena` and `ctf` are
refused by name with the reason. Round 936 adds the teleport actions, a destination scope and
an hour scope (below) and the region read ("Regions").

**Not covered yet (OPEN):** a duel, buying through the stall network (no stall is entered), and the
global chat item.

### Teleport rules and hours (round 936)

Round 936 adds three generic parts to the same rules. Each is empty by default, and a rule
without them is what it was in round 934.

```json
PATCH /v1/settings
{"rules":[
  {"id":"no-gates-at-night","what":{"actions":["teleport_gate"]},
   "to":{"regions":[26265]},"when":{"hours":[["22:00","06:00"]],"days":["sat","sun"]},
   "message":"The gates are closed at night."},
  {"id":"stay-in-the-cave","what":{"actions":["teleport"]},"where":{"zones":["dungeon_1"]}},
  {"id":"evening-stalls","what":{"actions":["stall"]},"where":{"town":true},"when":{"hours":[[18,22]]}}
]}
```

**The teleport actions** (`what.actions`):

| Action | Refuses |
|---|---|
| `teleport` | every kind below |
| `teleport_gate` | a move through a Dimensional Gate or a teleport NPC (a ferry, a tunnel, a guide) |
| `teleport_walk_in` | walking into a dungeon's or a cave's teleport zone |
| `teleport_scroll` | a return scroll, a reverse return scroll (every option) and a thief den scroll |
| `teleport_portal` | a portal into an instance world |
| `teleport_recall` | answering yes to a summon: a guild master's recall, or a party master's recall into an instance world |

`where` stays where the character **stands** when it asks. `to` is where the teleport **arrives**.
A rule refuses teleports from a place, to a place, or from one to another.

| Key | Meaning |
|---|---|
| `to.regions` | 16-bit region ids of the arrival, as `where.regions` |
| `to.zones` | the zone label the character is kept under on arrival (`GET /v1/players`' `zone`, `GET /v1/regions`' `zone`) |
| `to.worlds` | an instance world's code: a portal's or a party recall's world |
| `to.town` | `true`: the arrival is a town region; `false`: it is not. Needs the town table, as `where.town` |
| `when.hours` | windows `[start, end]` on the **server's local clock**: `"HH:MM"` or a whole hour (`20` is `"20:00"`), from `00:00` to `24:00`. A window holds from its start up to, not including, its end. An end before the start runs past midnight. At most 24 windows; a window that starts where it ends, or at 24:00, is refused |
| `when.days` | `mon` ... `sun` (a full name is taken): the days the windows hold. A window past midnight belongs to the day it started on (Saturday's 22:00-06:00 holds until Sunday 05:59). `days` alone holds the whole of each day |

`when` applies to **every rule**: a skill, an item or a round-934 action can be refused only during
some hours too. `to` is only for a rule whose `what` names teleport actions alone (anything else is
refused with the reason). The server's clock and zone are in `GET /v1/capabilities`
(`rules.server_time`); a tool that wants another zone converts before it writes.

A return scroll's destination is the character's return point, read when the scroll is used. A
reverse scroll's is the stored point the option names. A recall's is where the master stood (a
guild's) or the master's world (a party's). Every check is made **when the player asks**: a scroll
whose cast began before a window opens still arrives.

**What the player sees** (each request's own refusal; nothing is charged, spent or moved):

| Refused | Answer |
|---|---|
| a gate, a walk-in | the teleport answer refused with a code no client table words (`0xF934`, OURS) and the reason the client shows for such a code: the rule's `message`, else "That teleport is not allowed." |
| a scroll | "Unable to use that item at this area." (0x18F5, the scroll's own area refusal); the scroll is not spent; the rule's `message` as a line |
| a portal | the portal's answer refused with `0xF934` (no words in the client) and a line: the `message`, else "That teleport is not allowed." |
| a guild recall | the answer's own refusal (0x18C1, "the recall failed") and the `message` as a line |
| a party recall | the answer refused with `0xF934` and a line; the summon is dropped |

Each is a `rule_refused` event (`code: "scoped_rule"`, `action` the teleport kind) with
`destination` ("Events").

**Not refused**, by decision: the GM console's moves and the API's position write (operator tools),
the return to the return point after death, an instance's exit and its expiry, and the server's
own safety warps (a player must not be stranded). GM accounts using a gate, a scroll or a portal
are refused as everyone is.

### More actions (round 940)

Round 940 adds seven actions to `what.actions`, the ones a filter could not refuse by itself. Each
is refused at the request that starts it, where the rule's scope holds for the character who asks
(`where`, `when`; `to` stays for teleports). With no rule nothing changes.

```json
PATCH /v1/settings
{"rules":[
  {"id":"quiet-town","what":{"actions":["drop","berserk","alchemy"]},"where":{"town":true}},
  {"id":"no-mounts-in-the-cave","what":{"actions":["ride","trace"]},"where":{"zones":["dungeon_1"]}},
  {"id":"stay-for-the-event","what":{"actions":["exit","restart"]},"where":{"regions":[25000]},
   "when":{"hours":[["20:00","21:00"]]},"message":"The event is on: stay until 21:00."}
]}
```

| Action | Refuses | What the player sees |
|---|---|---|
| `berserk` | going berserk: the request with a full gauge (a berserk already running is not ended) | the request's own reply, not activated, the orbs kept; a line: the `message`, else "You cannot go berserk here." The reply carries `0xF934` after its six bytes (OURS; a client that reads six bytes ignores it, and this client then does not say "not full yet") |
| `trace` | starting to trace (follow) another player, where the one who asks **or** the one traced stands | the trace's own refusal `{3, 0x4004}`, which the client shows nothing for, and a line: the `message`, else "You cannot trace here." |
| `ride` | mounting a ride or a transport, and summoning a ride (a ride exists to be ridden and is deleted when its rider gets down) | a mount: "Unable to ride on COS at this current status." (12, the client's own ride refusal); a ride's scroll: "The selected item is unusable." (0x183E), the scroll not spent. A transport's summon is **not** refused: the transport comes out unmounted and follows (a trader still needs it). A pet's summon is never refused by it. A rider already mounted is not put down |
| `restart` | the System menu's Restart (the countdown back to the login screen) | the countdown's reply refused `0xF934` (the client's logout table has no such code) and a line: the `message`, else "You cannot restart here." |
| `exit` | the System menu's Exit: **only the in-game countdown** | as `restart`, "You cannot exit the game here." Closing the game's window still quits; the server sees a lost connection and the character leaves the world as on any. A refused exit never keeps a player in the game |
| `drop` | putting an item or gold down on the ground | "The selected item is indisposable." (0x1838, the drop's own refusal; for gold too, INFERRED the closest), nothing taken; the `message` as a line when there is one |
| `alchemy` | starting any alchemy operation: an elixir reinforce, a magic or attribute stone, the avatar enchant, a socket operation (a cancel is never refused) | the operation's reply refused `0xF934` (no code of the client's alchemy table names a place), nothing spent; a line: the `message`, else "You cannot use alchemy here." This client shows no line of its own for that code |

Each refusal is a `rule_refused` event (`code: "scoped_rule"`, `action` the action) with a
`subject` where one helps: the COS's row or the scroll's code name (`ride`), the item's code name
or `gold` (`drop`), the operation (`alchemy`: `reinforce`, `magic_stone`, `attribute_stone`,
`avatar_enchant`), the other player's name for a trace refused where the one traced stands.

**Not refused**, by decision: a berserk, a ride or a trace already running when the character walks
into a scope (the rules refuse requests, as round 934's do); GM console commands and the control
API's own writes. GM accounts are refused as everyone is.

**Not an action** (none of these is a request this server handles separately): a duel, buying
through the stall network, the death's return to town (never refused: see "Teleport rules and
hours").

## Capabilities (round 923)

`GET /v1/capabilities` lists the **optional route groups** this build offers and whether each
answers now. A tool reads it once at start (and after a 403) and hides what is off, instead of
probing for 404s:

```json
{"api":"v1","version":"v0.1.693","routes":{"characters.read":true,"items.read":true,"storage.read":true,
 "guilds.read":true,"unions.read":false,"message":true,"silk":true,"items":true,"characters.write":true,
 "storage.write":true,"guilds.write":true,"items.take":false,"guilds.manage":true,"unions.manage":false},
 "groups":{"unions.read":{"on":false,"default":"on","state":"disabled"},
           "items.take":{"on":false,"default":"off","state":"off_by_default"},
           "guilds.manage":{"on":true,"default":"off","state":"on"}, "...": "one entry per group"},
 "disabled":["unions.read"],"enabled":["guilds.manage"]}
```

Round 924 adds `groups`: each group's `on` (as in `routes`), its `default` (`on` or `off`) and its
`state`: `on`, `disabled` (named in `control_disabled_routes`), `off_by_default` (not named in
`control_enabled_routes`) or `unavailable` (on by the settings, but this build or server lacks
the hooks or stores, so its routes answer 503). `enabled` is `control_enabled_routes`.

Round 934 adds `rules`: `{"count":2,"max":256,"what":["actions","items","skills"],"actions":["exchange","party","pk","stall","trade"],"where":["job_mode","regions","town","worlds","zones"]}`: how many scoped rules are set, the most the setting takes, and the vocabulary this build knows ("Scoped rules").

Round 936 adds to `rules` the keys `to` and `when` take, the day names (`days`) and the server's
clock, `server_time: {"now": "<RFC 3339, local>", "zone": "EST", "utc_offset_minutes": -300}`, on
which `when` is read. Round 940 adds `alchemy`, `berserk`, `drop`, `exit`, `restart`, `ride` and
`trace` to `rules.actions` (sorted, as the list always is). It also adds `login`: `{"server_name": "OpenSRO", "captcha": false}`, the live
server name and whether the login asks an image code (it never does).

Round 949 adds `ui`: `{"version":1,"kinds":[...],"limits":{...},"clients":3}`, the UI hook's
document version, block kinds and limits, and how many characters in the world have a client that
can show it ("The UI hook").

A group is `true` when this build serves all its routes, the operator has not turned it off and
the stores it reads are wired. The core routes (status, settings, players, notices, kick, mute,
bans, events) are always there and are not listed.

| Group | Routes |
|---|---|
| `characters.read` | `GET /v1/characters`, `GET /v1/characters/{name}` |
| `items.read` | `GET /v1/characters/{name}/items` |
| `storage.read` | `GET /v1/accounts/{name}/storage`, `GET /v1/guilds/{guild}/storage` |
| `guilds.read` | `GET /v1/guilds`, `GET /v1/guilds/{guild}` |
| `unions.read` | `GET /v1/unions`, `GET /v1/unions/{id}` |
| `regions.read` | `GET /v1/regions`, `GET /v1/regions/{id}` (round 936, "Regions") |
| `message`, `silk`, `items` | round 921's `POST /v1/message`, `/v1/silk`, `/v1/items` ("Grants"); each is `true` when its game hook is wired |
| `characters.write` | `PATCH /v1/characters/{name}` (round 924, "Writes") |
| `characters.dress` | `POST /v1/characters/{name}/autoequip` (round 1181, "Auto-equip") |
| `storage.write` | `POST /v1/accounts/{name}/storage/items`, `POST /v1/guilds/{guild}/storage/items` (gold in, items in) |
| `guilds.write` | `PATCH /v1/guilds/{guild}` |
| `items.take` | `DELETE /v1/characters/{name}/items/{bag}/{slot}`, `DELETE /v1/accounts/{name}/storage/items/{slot}`, `DELETE /v1/guilds/{guild}/storage/items/{slot}`; also every gold **decrease** (a negative `gold` on the gives, a lower `gold` on the character, a lower `storage_gold` on the guild) |
| `guilds.manage` | `DELETE /v1/guilds/{guild}/members/{character}`, `POST /v1/guilds/{guild}/master`, `DELETE /v1/guilds/{guild}` |
| `unions.manage` | `DELETE /v1/unions/{id}/guilds/{guild}`, `POST /v1/unions/{id}/leader`, `DELETE /v1/unions/{id}` |
| `ui.read` | `GET /v1/ui/menu`, `GET /v1/players/{character}/ui` (round 949, "The UI hook") |
| `ui.write` | `PUT /v1/ui/menu`, `PUT`/`DELETE /v1/players/{character}/ui/windows/{id}`, `PUT`/`DELETE /v1/players/{character}/ui/hud/{id}` |

A group is matched by method and path: `GET /v1/guilds/{guild}` is `guilds.read`, `PATCH` on the
same path `guilds.write` and `DELETE` `guilds.manage`.

**On by default or not (round 924).** The one table of what an operator must turn on:

| Group | Default | Why |
|---|---|---|
| every read group, `message`, `silk`, `items` | on | reads change nothing; the grants only give |
| `characters.write`, `storage.write`, `guilds.write` | on | they set values and give; a decrease of gold is `items.take`'s |
| `characters.dress` | on | it gives gear that sells for 1 gold, and takes nothing |
| `items.take` | **off** | it destroys items and gold |
| `guilds.manage` | **off** | it removes players from guilds and ends guilds |
| `unions.manage` | **off** | it removes guilds from unions and ends unions |
| `ui.write` | on | it shows players text and reports their presses; it changes nothing in the game |

The settings decide, in this order: a group named in `control_disabled_routes` is off; else a
group that is off by default is on only when named in `control_enabled_routes`; else it is on.
A route of a group that is off answers 403 `disabled`, and the message names the setting to
change.

**Turning a group off.** The list setting `control_disabled_routes` names the groups that are
off: the flag `-control-disabled-routes` (env `OPENSRO_CONTROL_DISABLED_ROUTES`, comma-separated)
at boot, and the registry field of the same name live (`PATCH /v1/settings
{"control_disabled_routes":["characters.read"]}`, kept by the state file like any setting). A
route of a group that is off answers **403** `disabled`, whatever the method, and the capabilities
say `false`. An unknown group name is refused (400 live, exit 2 at boot). Every token may change
it, as every token may change any setting: it is the operator's switch, not a permission system.

The table of groups is one list in `server/internal/control/capabilities.go` (`routeGroups`): a
round that adds an optional route adds a row there, and the route is then listed, switched and
counted with no code of its own.

## Reads (round 923)

Read-only views of characters, items, storage, guilds and unions, online or offline. They are
OURS. A read holds no rule, changes nothing and takes no lock on the game loop:

- Everything comes from the stores the game itself writes as it plays: the characters, the
  bags, the warehouse, the guilds. A read uses read-only calls only. A bag row from before
  durability was kept is shown with `durability: null`; it is not given one (the game's own read
  does that). An account waiting for its starting silk grant is not given it by a read.
- For a character **in the world** the position, the MP, the life and the level come from the
  running world (a snapshot of its entity and the mana tracker), so the answer follows the
  character as it moves. Such an answer says `"source": "live"`; one for a character that is not
  online says `"stored"`. Gold, EXP, SP, HP, the items and the rest are written to the stores the
  moment they change in the game, so the stores are the live values for those.
- A search runs one query on the database (two: the count and the page). It never walks the
  world.

The lists take `?q=&limit=&offset=` and nothing else (400 for any other parameter):

- `q`: a part of the name, compared without case: a prefix or a substring, at most 64 bytes.
  Empty lists everything. The names that **start** with `q` come first, then by name. `%` and `_`
  are plain characters.
- `limit`: 1-500, default 50. `offset`: 0-1,000,000.
- The answer carries `total` (every match) and `count` (this page).

A route that names something takes no parameter. A name in a path is 1-64 bytes, compared
without case. An unknown name or id is **404** `not_found`; a malformed one **400**.

| Method | Path | Answer (200) |
|---|---|---|
| GET | `/v1/characters?q=&limit=&offset=` | `{"q","limit","offset","total","count","characters":[{"id","name","account","account_id","level","race","online","guild","deleting"}]}`. `q` matches the character's name **or its account's**. `race` is `china` or `europe`; `guild` is `{"id","name"}` or `null`; `deleting` is a character pending deletion. |
| GET | `/v1/characters/{name}` | The character's state; see below. |
| GET | `/v1/characters/{name}/items` | `{"source","id","name","bag_size","equipment":[slot],"job_slot":[slot],"inventory":[slot],"avatar":[slot],"pets":[pet]}`. |
| GET | `/v1/accounts/{name}/storage` | `{"account","account_id","gold","size","items":[slot]}`: the account's warehouse and its stored gold. |
| GET | `/v1/guilds?q=&limit=&offset=` | `{"q","limit","offset","total","count","guilds":[{"id","name","level","gp","members","master":{"id","name"},"union_id"}]}`. `union_id` is `null` outside a union. |
| GET | `/v1/guilds/{guild}` | `{guild}` is an id or a name (a whole number is an id). See below. |
| GET | `/v1/guilds/{guild}/storage` | `{"guild_id","guild","gold","size","items":[slot]}`. `size` is the guild level's storage size. |
| GET | `/v1/unions` | `{"count","unions":[union]}`, by id. |
| GET | `/v1/unions/{id}` | One `union`. |

**One character** (`Aria`, in the world):

```json
{"source":"live","id":41,"name":"Aria","account":"alice","account_id":12,"online":true,
 "race":"china","gender":"china_man","ref_obj_id":1907,"scale":34,"level":32,"max_level":32,"exp":120455,"sp":3120,
 "gold":845000,"stat_points":0,"str":51,"int":78,"hp":1490,"max_hp":1490,"mp":1210,"max_mp":1650,
 "dead":false,"berserk_orbs":2,"zone":"jangan","region":25001,"x":2438.5,"y":-32.1,"z":102.3,
 "local":{"region":25001,"x":1478.5,"y":-32.1,"z":857.7},
 "guild":{"id":7,"name":"Lions","union_id":3},
 "job":{"kind":"trader","level":3,"exp":10200,"contribution":0,"alias":"Seller"},
 "silk":{"silk":100,"gift":5,"point":0},"deleting_since":null,
 "hwan_level":150,"custom_title":"","berserk":{"orbs":0,"active":true,"remaining_ms":41250},"job_suit":"trader",
 "pk":{"state":"neutral","daily":0,"total":1,"penalty":0,"keeper_seconds":170940},
 "buffs":[{"skill_id":3976,"code":"SKILL_ETC_ARCHEMY_POTION_SPEED_08_01","level":1,"remaining_ms":1785400},{"skill_id":7611,"level":2,"remaining_ms":null}],
 "not_kept":["created","last_logout"]}
```

- `sp` is the unspent skill points; `stat_points` the unspent stat points; `max_level` the
  highest level reached.
- `max_hp`, `mp` and `max_mp` are the running world's: OpenSRO does not keep MP (`internal/mana`),
  and the maxima take the worn gear's bonuses, which the world works out. They are `null` for a
  character that is not online.
- `zone` is the zone label the game keeps (a town's name, `x/y` for a raw region, a dungeon's
  label): the one the character was given at its entry or last zone change, which is what a
  position save writes, so the live and the stored answer agree; `region` the 16-bit region id
  where it stands, 0 for a zone without one. `x`, `y`, `z` are world
  coordinates in that zone's frame. An offline character's are where it was last saved (`""` and
  0 when the server runs without `-persist-position`).
- `local` (round 927) is the same place **region-local**: the region and the `x`, `y`, `z` inside
  it, the form `PATCH`'s `position` takes. **Send `local` back as `position`** to put another
  character where this one stands. `null` when nothing is saved, or inside an instance. See
  "Region-local positions".
- `job` is `{"kind":"none",...}` outside the job guilds. `silk` is the account's three balances,
  round 921's kinds (`silk`, `gift`, `point`).
- `not_kept` names what OpenSRO does not store, so it is never in an answer: the creation time
  and the last logout.

Round 931 added the character's title, berserk, murder record, job suit and buffs, each read as the
server keeps it (nothing is worked out for the read; what is not kept is `null`, not made up):

- `hwan_level` is the title: the engine's `_CHAR.HwanLevel` byte, which the client turns into the
  title left of the name (0 for none, 255 the custom title, whose text is `custom_title`; `""`
  otherwise). `null` on a server without the title store. Online or not.
- `berserk` (in the world only) is the berserk tracker's state: `orbs` held (0-5, the same as
  `berserk_orbs`, which a live answer then takes from the tracker), `active` for a berserk running
  now and its `remaining_ms` (0 when none runs). The tracker takes a character's count from the
  store the first time the game changes or uses its orbs; until then the live answer gives the
  stored count, which is then the live one (round 945; before, it read 0). The read itself changes
  nothing. A berserk does not outlive a logout, so a character that is not in the world has
  `berserk: null`; its stored orbs are `berserk_orbs`.
- `job_suit` (in the world only) is the job suit worn: `trader`, `thief`, `hunter` or `none`. The
  job itself (`job.kind`, `job.level`, its EXP) is in `job`, online or not. Offline, the suit is in
  `/items`' `job_slot`.
- `pk` is the murder record: `daily` (DailyPK, 0-15), `total` (TotalPK, 0-15), `penalty`
  (PKPenaltyPoint, 0-200000) and `keeper_seconds` (the penalty keeper's seconds left in the world,
  0 for none). For a character in the world they are its book in the world; otherwise the stored
  record. `state` is the PvP state, `neutral`, `assaulter` or `murderer`, which the server holds
  only while the character is in the world: `null` otherwise (and in the instant before the book is
  loaded at its arrival). `pk` is `null` on a server without the PK store.
- `buffs` (in the world only) is the character's buff book, oldest first: the skill's `skill_id`,
  its `code` in the skill table (absent when the table has no row), its `level`, and
  `remaining_ms`, `null` for a buff with no duration. A buff past its end by the game's own test,
  not yet removed, is left out. `null` for a character that is not in the world: the server keeps
  no buff book for it (the timed items' own timers are kept apart and are not read here).
- A character is not in the world on this process when its `source` is `stored`, as for the
  position.

**A slot** (every container):

```json
{"slot":6,"slot_name":"weapon","ref_id":3632,"code":"ITEM_CH_SWORD_01_A_DEF","count":1,"plus":7,"adv_plus":0,
 "durability":41,"variance":"0","magic_options":[{"id":11,"value":3,"code":"MATTR_STR"}]}
```

`slot` is the index in its own container: 0-12 for the equipment, and from 0 for the bag, the
avatar, the storage and a pet's bag (the bag's first slot is 0, as `/give` and `/item` count it;
the wire's inventory numbers start after the 13 equipment slots). `slot_name` is on equipment only (`helm`, `mail`, `shoulder`, `gauntlet`, `pants`, `boots`,
`weapon`, `shield`, `job_suit`, `earring`, `necklace`, `ring_left`, `ring_right`); the job suit's
slot (8) is listed apart as `job_slot`. `code` is the item table's code name. `plus` is the
`+N`, `adv_plus` the advanced elixir's plus on top of it. `durability` is the points left, `null`
for an item without durability. `magic_options` are the blue options as stored: the raw option id
and value, and the magic option table's code when the server has the table
(`-magic-options-csv`). `creator` appears on a specialty good (its buyer's name).

Since v0.1.857, character details include the stored `ref_obj_id` (body) and packed
`scale` (proportions). The items response includes `bag_size` when the store reports
capacity, excluding equipment. Every slot carries its packed `variance` as an unsigned
decimal string so a browser keeps every bit. An optional `model_item_id` changes
only the appearance. Optional `sockets` lists drilled sockets as
`{"slot":0,"level":1,"option":123,"stone":456}`. Slots start at zero. An empty
socket has zero level, option skill ID and stone item ID.

**A pet** is one of the character's COS, found through each pet summon item in the bag and each
ride or transport that is out:
`{"id","ref_id","name","level","summoned","alive","bag_size","items":[slot],"summon_slot"}`.
`summon_slot` is the bag slot of its summon item, `null` for a ride or transport. `items` is the
pet's own bag (an ability pet's).

**The storage** is kept **per account**, as in the original: every character of an account opens
the same warehouse and the same stored gold (`server/internal/storage`). So it is
`/v1/accounts/{account}/storage`, not under a character. `size` is the account's warehouse size
(50 until an expansion).

**One guild** (`/v1/guilds/Lions`):

```json
{"id":7,"name":"Lions","level":2,"gp":1500,"master":{"id":41,"name":"Aria"},
 "notice":{"title":"Hunt","body":"Tonight at nine"},
 "union":{"id":3,"leader":{"id":7,"name":"Lions"},"guilds":[{"id":7,"name":"Lions","slot":0},{"id":9,"name":"Tigers","slot":1}]},
 "storage_gold":9999,"storage_size":30,
 "members":[{"id":41,"name":"Aria","role":"master","permissions":4294967295,"permission_names":["invite","expel","storage","notice"],
  "nickname":"","level":32,"gp_donated":900,"contribution":0,"war_kills":0,"war_deaths":0,"online":true}]}
```

`role` is `master` or `member` (OpenSRO has no vice master). `permissions` is the member's mask
(1 invite, 2 expel, 8 storage, 16 notice; a master holds every bit) and `permission_names` its
known bits. `level` is the member's character level. `gp_donated` is the guild points the member
gave. A **union** is `{"id","leader":{"id","name"},"guilds":[{"id","name","slot"}]}`; the leader
is the guild in slot 0 (the one that formed the union; INFERRED in `internal/guild`).

**Never in an answer:** a password or its hash, a PIN, a token, a lock holder, a whole device id.
`server/internal/control/control923_test.go` walks every answer's JSON for such keys.

### Region-local positions (round 927)

Every place the API reports a position also carries it as **`local`**:
`{"region": id, "x": n, "y": n, "z": n}`, the frame the game's own warps and teleports use (a
region id and the point inside that region, `x` and `z` from 0 up to 1920). It is exactly what
`PATCH /v1/characters/{name}` takes as `position`, so **send `local` back as `position`**,
unchanged, to put a character there ("teleport to where X is", "teleport to this unique"):

```
GET /v1/characters/Bram   -> {..., "local":{"region":25000,"x":1260,"y":12.5,"z":1110}, ...}
PATCH /v1/characters/Aria    {"position":{"region":25000,"x":1260,"y":12.5,"z":1110}}
```

- It is in `GET /v1/characters/{name}` (live and stored), each player of `GET /v1/players`, and the
  events `unique_spawned`, `unique_killed` (the monster's place) and `pvp_kill` (the victim's place;
  the killer's if the victim's has none).
- The existing `zone`, `region`, `x`, `y`, `z` stay as they were: `x` and `z` there are the server's
  own world frame, which a write does not take.
- In a dungeon `region` is the dungeon's id with bit 15 set (32768 and up) and `x`, `y`, `z` are the
  dungeon's own coordinates; the write takes that form too.
- `y` is left out where the server keeps no height for the point: a monster in the field stands
  where each client puts it on its own terrain. Sent back without `y`, the write takes the
  navigation mesh's height there, as it does for any position without one.
- `local` is `null` (absent in an event) where a write cannot send a character: inside an instance
  (a write's position always lands in the open world), in a zone with no region, or for a stored
  character with no saved place.
- The server computes it with one conversion (`worldmap.LocalOf`); the write's answer
  (`values.position`) and the `character_changed` event use the same one.

### Regions (round 936)

`GET /v1/regions/{id}` reads what the server knows of one region; `GET /v1/regions` lists them
(group `regions.read`). They are read-only and take no lock on the game.

```json
GET /v1/regions/25000
{"region":{"id":25000,"dungeon":false,"x":97,"y":168,"zone":"jangan","known":true,
  "continent":"...","area":"...","town":true,"pvp":{"battlefield":false,"player_killing":false},
  "players":12,"rules":[{"id":"evening-stalls","as":"where","now":false},
  {"id":"no-gates-at-night","as":"to","now":true}]},
 "local_time":"2026-12-16T22:10:00-05:00"}
```

- `id`: the 16-bit region id. A dungeon's has bit 15 set and may be asked as a signed short
  (`-32767` is 32769). `x` and `y` are a field region's grid place, absent for a dungeon.
- `zone`: the label a character teleported there is kept under.
- `known`, `continent`, `area`: the town table's row (`-regions-csv`). A region the table lacks
  still answers (`known: false`) with what the server can say.
- `town`: the row's IsBattleField is 0. It is `null` without a town table, and `false` for a region
  the table lacks.
- `pvp.battlefield`: the row's IsBattleField. Player fights of every kind are refused where either
  side's region is not one. `null` without a table.
- `pvp.player_killing`: the server's `-player-killing`.
- `players`: how many characters stand there now (the open world and its dungeons; an instance's
  layers are not counted).
- `rules`: the scoped rules that hold there.
  - `as: "where"`: the rule's `where` holds for a character standing there. A teleport rule with
    a `to` and no `where` is listed only where it arrives, not in every region.
  - `as: "to"`: its `to` holds for a teleport arriving there.
  - `now`: whether its `when` holds at this moment.
  - `needs: ["job_mode"]`: the rule also needs something only a character can tell.
  - A rule naming instance worlds never holds in a region.
- `local_time`: the server's clock, the one `when` is read on.

The list takes `q` (part of the continent or area name, any case), `town` and `occupied` (`true`
or `false`), `limit` and `offset`. It answers `{"count","limit","offset","regions":[...],
"local_time"}`, sorted by id. The regions listed are those the town table has, those a character
stands in and those a rule names.

## Writes (round 924)

An operator's changes to characters, items, storage, guilds and unions, online or offline. They
are OURS: the game has no such API. Each change goes the game's own way:

- A character **in the world** (on this process) is changed through the running game, with the
  messages the game itself sends for that change, so the player sees it at once: the answer says
  `"source": "live"`. One that is not is changed in the stores (`"source": "stored"`) and sees the
  change when it enters.
- The game's rules are kept: a value the game cannot hold is a **400** naming the field; a change
  the game refuses is a **409** with a code (the table below).
- Every write takes a `request_id` (in the body; `?request_id=` on a DELETE, which has no body)
  and keeps round 921's two layers: a retry with the same id answers the first answer
  (`Idempotent-Replay: true`) while this process remembers it (24 h), and the database ledger
  refuses to apply the same id twice after a restart (the answer then says `"duplicate": true`
  and changes nothing). A change and its ledger key commit together; for the guild and union
  operations, whose stores keep their own transactions, the key is written right after the
  change, and a retry that comes after a restart in between meets the game's own refusal (the
  member is already out, the guild already gone).
- Every write is audited (`what=character|take|give|guild|guild kick|...`, `result=ok|refused`),
  and every change makes one event with `by` (`control:<token name>`) and `request_id`
  ("Events").

### Changing a character: `PATCH /v1/characters/{name}` (`characters.write`)

```json
{"level":{"set":40}, "exp":{"add":5000}, "sp":{"add":100}, "gold":{"add":-250},
 "stat_points":{"set":10}, "position":{"region":25000,"x":960,"z":960}, "request_id":"fix-81"}
```

Every field is optional, at least one is needed. A number is `{"set": n}` or `{"add": n}` (one of
the two, whole numbers; `add` may be negative).

| Field | Bounds | How it changes |
|---|---|---|
| `level` | 1 to the level table's top (at most 110), and `level_cap` when set | As the GM's level change: a level **up** gives the stat points, Str and Int of each level above the highest the character ever reached (3 points, 1 Str, 1 Int a level), heals, and is shown to everyone in view with the level-up effect (0x3054) and to the player with its level-up; a level **down** keeps the stat points, Str, Int and the highest level (READ). EXP becomes 0 unless `exp` is given too. 503 without a level table. |
| `exp` | `set`: 0 to the level's need minus 1; `add` below 0: not under 0 | An `add` above 0 is earned EXP: it levels up as a kill would (0x3056 with the level-up). |
| `sp` | 0 to 2147483647 | The game clamps there (READ). The player is sent its new total (0x304E kind 2). |
| `gold` | 0 to 9223372036854775807 | The purse has no other ceiling (READ). The player is sent its new total (0x304E kind 1). A **decrease** needs `items.take` (403 otherwise). Refused while the character trades (409 `trading`). |
| `stat_points` | 0 to 65535 | OURS bound: the level-up message carries them as 16 bits. |
| `position` | `"town"`, or `{"region": id, "x": n, "y": n, "z": n}` (`y` optional) | `x` and `z` are local to the region (0 to 1920), the game's own coordinates, and the answer's `values.position` uses the same form (the reads' `x` and `z` are in the server's own frame instead; round 927: send a read's or an event's `local` back as `position` unchanged, "Region-local positions"); a dungeon region (bit 15 set, or negative as the tables write it) takes its own coordinates. The point must be on the navigation mesh when the server loads one, and `y` defaults to the mesh's height. In the world the character is **warped** there as a teleport does (loading screen, the zone and its view); `"town"` is the return point a return scroll uses. Offline the place is stored, and refused (409 `position_not_kept`) on a server that keeps no positions (`-persist-position` off). |

Round 944 makes round 931's reads writable:

```json
{"hwan_level":{"set":3}, "pk":{"penalty":{"set":0},"state":"neutral"}, "berserk":{"orbs":{"set":5}},
 "buffs":{"remove":[8301]}, "request_id":"fix-82"}
{"custom_title":"Night Guard", "buffs":{"clear":true}, "request_id":"fix-83"}
```

| Field | Bounds | How it changes |
|---|---|---|
| `hwan_level` | 0 to 255 | The title (`_CHAR.HwanLevel`; 0 none, 255 the custom title), as the game's hwan level update: the byte stored on the character (READ s:0x4a9f40), its row's title (s:0x4a9e20) and 0x30DF `{u32 uid, u8 level}` to the character's view (s:0x4a9f70), so the player and every player in view see the new title on the name plate at once. 255 keeps the custom text the character has (400 when it has none: give `custom_title`). 503 without a title store. |
| `custom_title` | the custom title scroll's own text rule (at most 20 characters: letters, digits, single spaces and the scroll's punctuation) | The custom title, `hwan_level` 255 (another `hwan_level` with it is a 400): its text goes to the view first, as the scroll's use sends it (0x01A8, OURS), then 0x30DF 255. |
| `pk` | `daily` and `total` 0 to 15, `penalty` 0 to 200000 (each `set` or `add`); `state` only `"neutral"` | The murder record (round 897). In the world the counters go to the player as the engine's setters send them (0x30CD penalty, 0x30CE daily, 0x30D3 total, READ) and the PvP state follows the penalty as the engine's penalty setter leaves it (READ s:0x4eae70): above 0 a murderer (0x30BF kind 7 to the player and its view: the red name), none an assaulter while anyone is in its relation map, else neutral. `"state": "neutral"` clears a murderer or an assaulter: the penalty goes to 0, the relation map is emptied as a revive empties it (READ s:0x4df290) and the state ends as a penalty's end ends it (0x30BF kind 7, neutral); with a `penalty` above 0 it is a 400. A dead character keeps its state until it stands again. The 48 h keeper (`keeper_seconds`) follows the game's rule (round 945, READ s:0x4eae70): none while a penalty lasts, a new one when the penalty comes to 0 with a `total` above 0, a running one goes on, and a `total` of 0 drops it. A `total` set with no penalty and no keeper starts one at once, in the world or not (the game never leaves a TotalPK without its keeper once the penalty is 0). Offline the stored counters change (a character with no penalty enters neutral) and `state` is 409 `not_in_world`. |
| `berserk.orbs` | 0 to 5 | The berserk orbs (`_CHAR.RemainHwanCount`), stored; in the world the player's gauge is sent again (0x304E kind 4, as GObjPC::AddHwanCount sends it, READ s:0x4e4d00), so at 5 its Tab goes berserk. The game gives no orbs while a berserk runs: raising them then is 409 `berserk_active` (lowering is taken). |
| `buffs` | `{"remove": [skill_id, ...]}` (1 to 64 distinct ids, as the read's `buffs` names them) or `{"clear": true}` | In the world only (409 `not_in_world` otherwise: no buff book is kept for a character that is not in it). Each buff ends as an expiry or a cancel ends it: the buff end to the player and its view (the icon leaves the buff bar), the speed and the stats again. A `remove` naming a skill with no buff running refuses the whole change (409 `buff_not_active`). `clear` ends every buff, an item's running skill job (a speed drug) too; a skill job ended is forgotten, as the player's own cancel forgets it, so it does not come back at the next entry. A premium goes as one (round 1100): removing its buff also ends the Gold Time, daily scrolls and grants of the same scroll, and `clear` ends every premium, one whose buff is already gone too. |

The answer: `{"ok":true,"character","account","source","values":{"level","exp","sp","gold",
"stat_points","position":{"zone","region","x","y","z"},"hwan_level","custom_title","pk":{"state",
"daily","total","penalty","keeper_seconds"},"berserk_orbs","buffs":[{"skill_id","level",
"remaining_ms"}]},"changes":[{"field","from","to"}]}` (`pk.state` and `buffs` are `null` for a
character not in the world). `changes` lists what really moved (a level up also moves
`stat_points`); round 944's fields are `hwan_level`, `custom_title`, `pk.daily`, `pk.total`,
`pk.penalty`, `pk.state`, `berserk.orbs` and `buffs` (the skill ids before and after), each only
when the change named it (a buff running out by itself meanwhile is not the change's).

#### Renaming a character (round 950)

```json
{"name":"Ariadne", "request_id":"rename-17"}
```

`name` is alone in its request (`request_id` aside; any other field with it is a 400): a rename
closes the character's connection first. The game never renames a character in the world: the
game server's player object refuses a name change (READ), and the one rename it has is at
character select, before any world entry, through the shard database's rename procedure (READ).
So:

1. The new name passes the character creation rule (a 400 naming it): 2 to 12 characters (bytes),
   and the name filter (no space, no quote, none of the SQL words, none of the filter's refused
   characters or banned words).
2. It is no character's name and no retired name, case ignored (409 `name_taken`; the character's
   own name in another case too).
3. If the account is online on this server, in the world or at character select, its connection is
   closed (a `kicked` event, code `rename`; the player's client shows its own "disconnected" box)
   and the server waits until every disconnect step has run: the trade cancelled, the stall closed,
   the party left, the character **saved** and out of the world, the account let go. Only then
   does the rename start. While it runs the character cannot enter the world (its Start is refused
   as busy). A character in the world on another process of a cluster is 409 `in_world`, and so is
   one whose disconnect does not end within 10 s (nothing is renamed then). A second rename of the
   same character while one runs is 409 `rename_running`.
4. One database transaction renames every copy of the name: `characters.name`,
   `guild_members.character_name` (by id), `friendships.friend_name` (every friend list that holds
   the character, by id), `letters.sender_name` (the letters the character sent, by the old name)
   and `academy_members.char_name` (by id). The old name is **retired** (`character_retired_names`):
   as the original freezes it, no character may take it again, this one included. A failure
   anywhere undoes all of it. Kept as they are: the blocked-whisperer lists (as the original keeps
   them; the retired name can never be anyone else's), the items' creator strings (a specialty
   good's buyer's job alias, which a rename does not change), the logs and the event history.
5. The academy's members in the world see the new name at once (the camp's rename update); guild
   members and friends in the world see it at their next login (their lists are loaded at entry).

The answer adds `old_name`, `new_name` and `disconnected` (whether a connection was closed);
`source` is `stored` (the character is out of the world when the change is made); `changes` is
`[{"field":"name","from":old,"to":new}]`. The route then answers under the new name only: the
old name is 404. A `request_id` sent again answers the first answer (an `Idempotent-Replay`
header) under either name while the 24 h answer cache keeps it. The event is `character_renamed`.

A tool that renames from an in-game window can send the PATCH at once: the server takes the
player out and saves first. When the answer comes the character is out of the world with its
save committed, so any request sent on receipt of the answer (another PATCH, a read) sees the
stored record under the new name. The player logs in again and picks the renamed character.

### Auto-equip: `POST /v1/characters/{name}/autoequip` (`characters.dress`)

Round 1181 (OURS). Dresses a character in the world in the best Seal gear it may wear. The game
picks the pieces; the tool decides when.

| Field | Default | |
|---|---|---|
| `mode` | required | `all`: every eligible slot. `upgrade`: only pieces auto-equip gave, and only for better ones. |
| `plus` | 5 | 0 to the server's `max_plus`. |
| `stats` | 80 | White stats, percent of the range (0 to 100). |
| `grade` | `star` | `star`, `moon` or `sun`. |
| `below_top` | 1 | Degrees under the highest one the level cap allows: at cap 110 that is 11, so 1 gives up to degree 10. |
| `cleric_rod` | true | A European also gets a cleric rod in the bag, unless one is in its hand. |
| `request_id` | none | As for the grants. |

- Each slot gets its own best piece for the character's level, race and sex, so a set grows slot by
  slot as the character levels.
- The kinds follow what is worn: the armour's family, the weapon's type, a shield beside a one-handed
  weapon. A bare body or an empty hand takes them from the character's highest mastery, and so does
  worn armour the character's masteries allow no Seal piece of. A European with no mastery raised gets
  no armour: the game's own rule for wearing it. Job suits,
  avatars and ammunition are left alone.
- Both modes leave higher-degree gear equipped. Each slot is checked separately. A two-handed
  weapon cannot displace a higher-degree shield.
- `all` puts the character's replaced pieces in the bag. A piece auto-equip gave before is replaced where
  it is, worn or in the bag, and keeps a higher plus, its look and its sockets.
- Every piece carries a mark (`creator` `*auto-equip*` in the item reads). A marked piece sells to an
  NPC for 1 gold, is bought back for 1, and cannot be broken down into materials.
- All or nothing: without room in the bag nothing changes.

The answer: `{"ok":true,"character","account","mode","degree","worn":[{"slot","item"}],"bag":[item]}`.
`degree` is the highest the request allowed; `worn` and `bag` are what changed, empty when the
character already had the best. Refused with 409: `no_room`, `trading`, `stall_open`, `suit_change`.
404 for a character that is not in the world. A change writes an audit line; a request that changed
nothing does not.

To upgrade gear as players travel, send `upgrade` on the feed's `teleported`.

### Items in and out of storage: `storage.write` and `items.take`

`POST /v1/accounts/{name}/storage/items` and `POST /v1/guilds/{guild}/storage/items` (`{guild}`
is an id or a name) take round 921's item body, or gold:

```json
{"item":"ITEM_EXAMPLE_ELIXIR", "count":5, "plus":0, "request_id":"refund-3"}
{"gold":5000, "request_id":"refund-4"}
```

The item rules are `/v1/items`'s (in the table, `count` within its stack, `plus` only on
equipment and at most `max_plus`). An item is placed as the game stacks it and is refused whole
when there is no room (409 `storage_full`). A guild's storage holds what it may (409
`not_storable` otherwise) and opens at guild level 2 (409 `no_storage` below). A negative
`gold` takes gold out: that is `items.take`'s (403 otherwise). Answer: `{"ok":true,"container":
"storage"|"guild_storage","account"|"guild","item":{...},"slots":[...]}` or `{"gold","gold_after"}`,
and `refreshed`.

The takes (`items.take`, off by default):

| Route | Takes |
|---|---|
| `DELETE /v1/characters/{name}/items/{bag}/{slot}` | `{bag}` is `inventory` (or `bag`), `equipment` (slots 0 to 12 but 8) or `job_slot` (slot 8), as `GET .../items` names them. A worn item comes off without needing a bag slot. |
| `DELETE /v1/accounts/{name}/storage/items/{slot}` | the account's storage |
| `DELETE /v1/guilds/{guild}/storage/items/{slot}` | the guild's storage |

`?count=n` takes part of a stack (409 `not_enough` when the slot holds fewer); without it the
whole slot goes. The answer names what went: `{"ok":true,"container","slot","left",
"removed":{"ref_id","code","count","plus"}}` (with `character`/`account`/`guild`, `source`).

In the world, a bag slot taken whole reaches the player as the server's own item removal
(0xB034 type 0x0F, MEASURED); part of a stack sends the bag again (OURS). A worn item comes off as
an unequip does (the worn list, 0x3039 to the zone, the stats again). Refused: a bag item while
the character trades (409 `trading`), a pet's summon item while the pet is out (409 `pet_out`),
the job suit while the job mode is on (409 `job_mode`).

**Storage open during a change.** A guild's storage that a member has open refuses every change
(409 `storage_in_use`, naming the member): the game refuses the guild's own actions while its
storage is in use (READ). An account's storage is sent again (its list and gold) to the account's
character in the world after every give or take, open or not (`refreshed: 1`, OURS); what the
game does then is OPEN.

### Changing a guild: `PATCH /v1/guilds/{guild}` (`guilds.write`)

```json
{"name":"Pumas", "notice":{"title":"Raid","body":"At nine"}, "level":{"set":3}, "gp":{"add":500},
 "storage_gold":{"add":1000}, "request_id":"g-12"}
```

| Field | Rules |
|---|---|
| `name` | The game's guild name rule: 2 to 12 bytes (400), the name filter (409 `name_not_allowed`), not another guild's in any case (409 `name_taken`). |
| `notice` | `title` 1 to 128 characters, `body` 1 to 2048, neither with `'` or `"` (the game drops such a notice). |
| `level` | 1 to 5. A level down is refused while the guild has more members than the level holds (409 `too_many_members`) or an item in a storage slot the level does not keep (409 `storage_over_capacity`). |
| `gp` | 0 to 4294967295. |
| `storage_gold` | 0 up; a decrease is `items.take`'s (403). Refused while a member has the storage open (409 `storage_in_use`). |

The members in the world are sent the guild's changed fields (0x38F5 type 5: name, level, GP,
notice), a new name also as every member's guild line again, and the union's record (0x3102) to
a union guild's members. Answer: `{"ok":true,"guild":{"id","name"},"values":{...},"changes":[...],
"told": members in the world}`.

### Managing a guild (`guilds.manage`, off by default)

| Route | Body | The game's path, its refusals |
|---|---|---|
| `DELETE /v1/guilds/{guild}/members/{character}` | none (`?request_id=`) | The master's expel: 0x38F5 type 3 to every member in the world (the expelled one too), its guild line dropped, the guild penalty. 409 `is_master` (the master is never expelled; hand the guild over first), `not_member`, `storage_in_use` (the member has the storage open), `vote_running` (the member is on a running vote's list). |
| `POST /v1/guilds/{guild}/master` | `{"character":"Name"}` | The master's hand-over: the members' new classes and rights (0x38F5 type 0x16). 409 `already_master`, `not_member`, `vote_running` (a master-release vote runs). |
| `DELETE /v1/guilds/{guild}` | none | The master's disband: out of its union, the storage dropped, 0x38F5 disbanded to every member, the master's penalty. 409 `at_war` and `storage_in_use` (READ: the game refuses a disband at war and while the storage is in use). |

Answers: `{"ok":true,"op":"kick"|"master"|"disband","guild":{"id","name"},"told",...}` with
`character`, `from`/`to`, or `members` and `union_id`. A disband retried with its `request_id`
after the guild is gone answers the first answer.

### Managing a union (`unions.manage`, off by default)

| Route | Body | What happens |
|---|---|---|
| `DELETE /v1/unions/{id}/guilds/{guild}` | none | The leader's expel of a guild: 0x38F5 type 0x12 to the union as it was; fewer than two guilds left breaks the union (`broken: true`). 409 `not_in_union`, and `union_leader_guild` for the leading guild (the game has it leave only by breaking the union: disband the union instead). |
| `POST /v1/unions/{id}/leader` | `{"guild": id or "Name"}` | OURS: the game has no leader change (READ: the leader leaving breaks the union). The guild takes the leading slot, the old leader its slot; every member of every union guild is sent the union's record again (0x3102) and its guild line. 409 `not_in_union`, `already_leader`. |
| `DELETE /v1/unions/{id}` | none | The union broken: 0x38F5 type 0x12 broken to every member of its guilds, their guild lines again. 404 when there is no such union. |

Answer: `{"ok":true,"op","union_id","broken","guilds":[{"id","name"}],...}` with `guild` or
`from`/`to`.

### The refusals

| Code | Route | Meaning |
|---|---|---|
| `trading` | character gold, bag and equipment takes | the character is in a trade |
| `pet_out`, `job_mode` | bag and job slot takes | the summon item of a pet that is out; the job suit in job mode |
| `not_enough`, `not_enough_gold` | takes | the slot or the storage holds less |
| `position_not_kept` | character position | an offline character's place is not kept on this server |
| `no_such_place` | character position | a dungeon or region this server does not serve |
| `gold_changed` | character, guild | the gold changed between the check and the write; nothing changed |
| `storage_full`, `no_storage`, `not_storable` | gives | no room; a guild below level 2; an item a guild storage does not hold |
| `storage_in_use` | guild storage, guild patch, kick, disband | a member has the guild storage open |
| `name_taken`, `name_not_allowed` | guild name | another guild's name; the name filter |
| `name_taken` | character `name` | another character's name, a retired one, or its own (case ignored) |
| `in_world`, `rename_running` | character `name` | in the world on another server process, or not out within 10 s; another rename of it runs |
| `too_many_members`, `storage_over_capacity` | guild level down | the members or the storage do not fit the level |
| `is_master`, `already_master`, `not_member`, `vote_running`, `at_war` | guild management | as the game refuses |
| `not_in_union`, `union_leader_guild`, `already_leader` | union management | as above |
| `not_in_world` | character `pk` (`state`, or the character still arriving), `buffs` | the field exists only in the world |
| `berserk_active` | character `berserk.orbs` | more orbs while a berserk runs |
| `buff_not_active` | character `buffs.remove` | no buff of that skill is running |

## The UI hook (round 949, OURS)

A tool (a filter such as OpenFilter, a panel, an event bot) can put its own interface in front of
players with nothing more than this API:

- a **menu** every client shows behind one button on the HUD;
- **windows** for one player, each described by a small document of plain text, tables, lists,
  input fields, buttons and tabs;
- **HUD lines** for one player, with an optional countdown the client runs itself;
- what the player did with them comes back in the event feed (`ui_menu`, `ui_action`,
  `ui_closed`).

The server holds no feature of its own here. It checks the documents, keeps each player's windows
and lines, sends them on the game connection and reports the player's presses. With no tool
writing to these routes, no client shows a button and the server sends no UI packet at all. The
original game has nothing like this. The wire is in `docs/protocol/ui_hook.md`.

**What a player sees.** Windows use the game's own window frame, buttons, tabs, edit fields and
scroll bars. Every window, the menu's included, starts with a fixed line in the client's own
words and colour that the document cannot change or hide: "From the server. The game never asks
for your password." There is no password field and no way to make one. Everything is plain text:
no markup, links, pictures or colours. A text holding a control character, a bidirectional
override or isolate, or a line or paragraph separator is refused, so what the player reads is
what the tool wrote. Only a `text` block may hold line breaks (`\n`).

### The routes

| Route | Group | What |
|---|---|---|
| `GET /v1/ui/menu` | `ui.read` | `{"entries":[{"id","label"}],"clients":N,"auto_equip_visibility":true}`: the menu now, and how many characters in the world have a client that can show the hook. |
| `PUT /v1/ui/menu` | `ui.write` | Body `{"entries":[{"id":"events","label":"Events"}, ...]}`: the whole menu, replacing the one shown, sent at once to every capable client in the world and to each that enters later. `{"entries":[]}` takes the button away. Answers `{"ok":true,"entries":[...],"reached":N}`. |
| `GET /v1/players/{character}/ui` | `ui.read` | `{"character","account","ui":true,"version":1,"windows":["every"],"hud":[{"id","text","until"}]}`: whether the player's client can show the hook, and what the tool has up for them. |
| `PUT /v1/players/{character}/ui/windows/{id}` | `ui.write` | Body: a window document (below). Opens the window, or replaces the one of that id **in place**: it keeps its place on the screen, the tab shown, the rows scrolled to and what the player typed in inputs whose document gives no `value`. Answers `{"ok":true,"character","account","window","replaced":false,"bytes":715}` (`bytes`: the document as sent). |
| `DELETE /v1/players/{character}/ui/windows/{id}` | `ui.write` | Closes it. `{"ok":true,"character","account","window"}`. |
| `PUT /v1/players/{character}/ui/hud/{id}` | `ui.write` | Body `{"text":"Capture the flag in {time}","until":1797452842}`. A HUD line, set or replaced. `until` (optional) is a unix time in seconds: the client counts down to it, writing the time left (`2:28`, `1:02:05`, `0:00`) where the text says `{time}`, or after the text when it does not. A time already past shows `0:00`. Answers `{"ok":true,"character","account","hud","replaced"}`. |
| `DELETE /v1/players/{character}/ui/hud/{id}` | `ui.write` | Removes the line. |

When GET advertises `auto_equip_visibility`, one entry may include
`"auto_equip":{"grade":"star","below_top":1,"plus":5,"cleric_rod":true}`.
Use the same values as the Auto-equip request. The server compares the character's gear
with the final set for its level cap, mastery paths and item table. It checks again on
world entry, menu replacement and after a successful Auto-equip request. Once the last
pieces are issued, only that character stops seeing the entry. A later change to the
limits can make it available again. GET still returns the complete menu. The client
receives only the IDs and labels it can use. Without this object the entry stays visible.

`{id}` (a window's, a line's, an entry's, a button's, an input's) is 1 to 32 of `A-Z a-z 0-9 . _ :
-`. `{character}` is a character in this process's world.

Both groups are on by default. `GET /v1/players` has `"ui": true` for each player whose client
can show the hook, and `GET /v1/capabilities` has `ui` (below).

### The window document

```json
{"title": "Events tonight",
 "blocks": [
  {"kind": "text", "text": "Capture the flag starts at 21:00.\nSign your team up below."},
  {"kind": "tabs", "tabs": [
    {"label": "Sign up", "blocks": [
      {"kind": "input", "id": "name", "label": "Team name", "max": 16},
      {"kind": "list", "id": "side", "items": ["Red side", "Blue side"]}]},
    {"label": "Rewards", "blocks": [
      {"kind": "table", "id": "reward", "pick": true, "columns": ["Place", "Reward", "Silk"],
       "rows": [["1st", "Gold box", "50"], ["2nd", "Silver box", "30"]]}]}]},
  {"kind": "table", "columns": ["Event", "Time"], "rows": [["Capture the flag", "21:00"]]},
  {"kind": "buttons", "buttons": [{"id": "join", "label": "Join"}, {"id": "later", "label": "Later"}]}]}
```

`title` (1 to 48 characters) and `blocks` (at least one) are required. The blocks are drawn top to
bottom, and the window grows to fit them, up to a height past which its page scrolls. Each block
takes only its own kind's fields; any other field, anywhere in the document, is refused.

| `kind` | Fields | Drawn as |
|---|---|---|
| `text` | `text` (1 to 2,000 characters; `\n` breaks a line) | wrapped lines |
| `table` | `columns` (1 to 8 headers), `rows` (0 to 200; each at most as many cells as columns; a cell up to 64 characters), `pick` (`true`: the player can pick one row; then `id` is required) | a header and ten rows at a time with a scroll bar |
| `list` | `id`, `items` (0 to 200, each up to 64 characters) | a one-column table whose rows can always be picked |
| `input` | `id`, `label` (optional, up to 32), `value` (optional, up to `max`), `max` (1 to 64; 64 when left out) | the game's edit field; no password field exists |
| `buttons` | `buttons`: 1 to 8 `{"id","label"}` (labels up to 32) | a row of the game's small buttons, four to a line |
| `tabs` | `tabs`: 1 to 6 `{"label","blocks"}` | the game's tab buttons over the pages; one level only (no tabs inside a tab), and one tabs block per window |

The ids of a window's buttons, inputs and pickable tables and lists are one set: each is used
once. A window holds at most 32 blocks, those inside its tabs included.

A press of any button sends the whole window's state: every input's text and every pick, on every
tab. A replace that keeps an input's id and gives no `value` keeps what the player typed; a
`value` sets the field.

### Limits

Over a limit is **400** `over_limit`, and the message starts with the limit's name: `limit
table_rows: block 0 (table) has 201 rows; at most 200`. `GET /v1/capabilities` lists them by the
same names (`ui.limits`).

| Name | Limit |
|---|---|
| `menu_entries` | 16 entries |
| `label_chars` | 32 characters: an entry's, button's, tab's or input's label, a table's column header |
| `windows_per_player` | 8 windows open per player (a replace does not count) |
| `document_bytes` | 16 KiB (16,384 bytes) for the PUT's body |
| `document_parts` | 32 blocks per window |
| `title_chars` | 48 characters |
| `id_chars` | 32 characters |
| `text_chars` | 2,000 characters per text block |
| `table_rows` | 200 rows |
| `table_columns` | 8 columns |
| `cell_chars` | 64 characters per cell or list item |
| `list_items` | 200 items |
| `tabs` | 6 tabs |
| `buttons_per_row` | 8 buttons per buttons block |
| `input_chars` | 64 characters an input holds |
| `hud_lines` | 4 HUD lines per player (a replace does not count) |
| `hud_chars` | 80 characters per HUD line |
| `hud_until_days` | `until` at most 30 days ahead |
| `reports_per_second` | 5 presses, picks and closes per player in any one second |

Characters are Unicode code points. A body over the API's own 64 KiB is 413 `too_large`.

### The refusals

| Status, code | When |
|---|---|
| 400 `bad_request` | Not JSON, an unknown field, a field another kind's, a required field missing, a text that is not plain, an id used twice, a bad id. The message names the block (`block 2 (buttons) button 0 id: empty`). |
| 400 `over_limit` | A limit above, named. |
| 404 `not_found` | A DELETE of a window or line the player does not have. |
| 409 `not_in_world` | No character of that name is in this process's world. |
| 409 `ui_unsupported` | The character's client never said it can show the hook: the original client, a bot with no client, an older OpenSRO client. |
| 503 `unavailable` | This build or server lacks the hook. |

### What the player did: the feed

| `kind` | When | `code` | Other fields |
|---|---|---|---|
| `ui_menu` | The player picked a menu entry. | `player` | `character`, `account`, `account_id`, `entry` (its id). |
| `ui_action` | The player pressed a button in a window. | `player` | `character`, `account`, `account_id`, `window`, `button`, `inputs` (`{"name":"Lions"}`: every input of the window by id, as typed, cut to its `max`), `picks` (`{"reward":1}`: each pickable table or list with a row picked, by id, the row counted from 0). |
| `ui_closed` | The player closed a window with its X. | `player` | `character`, `account`, `account_id`, `window`. |

A press is checked against the window the server sent: a window the player does not have, a
button it does not have, an input or a pick it does not have (or a row past its rows) is dropped
and never reaches the feed. A closed window is gone on the server too (a later DELETE is 404).

**Rate limit.** A player's presses, picks and closes are taken at most 5 in any one second; the
rest are dropped and counted, and the next event shown carries the count in `suppressed`. A close
that is dropped still closes the window on the server. Dropped reports count in
`opensro_ui_reports_dropped_total{reason}`: `rate`; `unknown` (a window, button or entry the
player does not have); `unreadable`; `unsupported` (a report from a client that never said
hello); `not_in_world`.

### When a player travels or leaves

- A teleport or a zone load keeps every window and HUD line: the client draws
  them again where they were, with the same tab and typed text, and the countdown goes on.
- The menu is sent to each capable client when its character enters the world.
- At logout, or when the character changes, the windows and lines are dropped: the next character
  starts with none. A tool that wants them back puts them up again (`GET /v1/players` says who
  is there).
- The menu is kept in memory only: a restart forgets it (OPEN). Put it again at the tool's start.

### Capabilities

`GET /v1/capabilities` adds `ui`:

```json
"ui": {"version": 1, "kinds": ["text","table","list","input","buttons","tabs"],
       "limits": {"menu_entries": 16, "table_rows": 200, "...": "every limit above"}, "clients": 3}
```

`version` is the document version this server speaks; `clients` how many characters in the world
can show the hook now.

### Audit

The UI writes write a **DEBUG** audit line (a tool that keeps a window up to date writes many):
`msg="control API ui" who=openfilter what=window target="character Aria" window=every bytes=715
replaced=false result=ok`. `what` is `menu`, `window`, `window close`, `hud`, `hud remove`. No
text of a window, line or menu is logged, only its size.

## Events (round 908)

The server keeps a feed of what it refuses and enforces on its own, for a tool's panel to show:
a login it turned away, a connection it ended, a muted player's line it dropped, a trade it
refused by a ban or an operator's rule, and every mute, ban, unban and kick made with the GM
console or this API. Each rule adds its event at the one place it refuses or acts, so the feed
and the game cannot disagree. The feed is OURS.

The feed is a ring in memory of the newest `-control-events-size` events (10,000 by default).
It fills whether or not the API is on, and a restart empties it.

### Reading it

`GET /v1/events` takes four query parameters, all optional:

| Parameter | Default | Meaning |
|---|---|---|
| `after` | `0` | The last event id you have. The answer holds the events after it. `0` starts at the oldest event the ring holds. `latest` starts at the newest event now, so you get only what happens from here on. |
| `boot` | none | The `boot` of the page your `after` came from. When it is not this process's boot id, the server has restarted: the answer starts again from the oldest event and sets `reset`. |
| `limit` | `100` | At most this many events, 1 to 1000. |
| `wait` | `0` | When nothing is after `after`, wait up to this many seconds (0 to 30) for an event, and answer as soon as one comes. With 0, answer at once. |

The answer:

```json
{"boot": "9f3c51e07a2d44b8",
 "events": [{"id": 41, "time": "2026-12-15T10:02:03.512Z", "kind": "chat_dropped", "code": "chat_ban",
             "action": "chat", "character": "Bram", "account": "bob", "account_id": 2, "ip": "203.0.113.7",
             "device": "3f9c0a1b2c3d", "until": "2026-12-15T10:30:00Z"}],
 "next": 41, "reset": false, "missed": 0}
```

- `boot` is 16 hex characters, new at every start of the server.
- `next` is the id to send as `after` next time: the last event's id, or your own `after` when
  there was none.
- Ids count up from 1 in each process. After a restart they begin at 1 again. That is why a
  reader keeps `boot` with `next` and sends both. An `after` past the newest id also counts as a
  restart (`reset`), for a reader that sent no `boot`.
- `missed` is how many events after your `after` the ring no longer holds: you fell further
  behind than `-control-events-size`. The page then starts at the oldest event it still holds.

**The loop a tool runs** (one request per connection, no stream or websocket):

```
next, boot = "latest", ""
loop:
    GET /v1/events?after=<next>&boot=<boot>&wait=25
    show the events; if reset or missed > 0, say that some may be lost
    next, boot = page.next, page.boot
```

A long poll answers as soon as an event comes, or with an empty page when the wait ends, so a
client's timeout only needs to be a few seconds longer than its `wait`. (The server allows the
answer the wait plus 15 s to be written.) A server that stops ends the waits at once with what
they have.

### The event

Every event has `id`, `time` (RFC 3339, UTC), `kind` and `code`. The other fields are left out
when they do not apply:

| Field | Meaning |
|---|---|
| `action` | What was refused or dropped (see the kinds). |
| `character`, `account`, `account_id` | Who. For a refused login, `account` is the name as typed (there may be no such account). |
| `ip` | The player's address, when known. |
| `device` | The 12-hex device tag (round 905), never the whole id. |
| `message` | The text the player was shown, when the server sent text. |
| `message_key` | The client's own text the player was shown, by its key (for example `UIIT_MSG_STRGERR_CANNOT_BE_USED`), when the server sent a code the client words (round 913). |
| `subject`, `subject_id` | What the rule refused (round 913): the skill's or item's code name and id, or the job kind (`trader`, `thief`, `hunter`). |
| `limit` | The job limit that was reached (round 913). |
| `rule` | The scoped rule's `id` that refused (round 934, `code: "scoped_rule"`). |
| `destination` | Where a refused teleport would have arrived (round 936): `{"zone","region","local","world"}`. `region` and `local` as the event's own; `world` an instance world's code (a portal's, a party recall's). |
| `reason` | A punishment's reason: what a blocked player is shown at the login. |
| `until`, `forever` | A punishment's end, or `forever: true` for one without an end. |
| `by` | Who acted: `gm:<account>` (the GM console), `control:<token name>` (this API) or `server` (a rule of the server's own). |
| `serial` | The punishment's or device ban's record number (`GET /v1/bans` shows the same). |
| `suppressed` | How many events of the same kind and player the rate limit held back since the last one shown. |
| `request_id` | The grant's `request_id`, when the tool gave one (round 921). |
| `as` | How a message was shown: `system`, `whisper` or `banner` (round 921). |
| `amount`, `changed`, `balance` | A silk grant's amount as asked, what it really changed (less than asked, or 0, when a take reaches 0), and the balance of its kind after it (round 921). |
| `item` | `{"id","code","plus"[,"count"][,"adv_elixir"]}`: an item by the item table's id and code name (round 921). `count` is left out where it is always one item (`plus_reached`). |
| `monster` | `{"id","ref_id","code"[,"name"]}`: the monster's id in the world, its reference id and code name (round 921). |
| `zone`, `region`, `x`, `z` | Where it happened: the zone, the 16-bit region id (0 in a dungeon or instance) and the position in the zone's frame (round 921). |
| `local` | The same place region-local, `{"region","x","y","z"}`: what `PATCH /v1/characters/{name}` takes back unchanged as `position` (round 927, "Region-local positions"). No `y` for a monster in the field; absent inside an instance. |
| `killer`, `victim`, `seller`, `buyer` | `{"character"[,"account"]}`: a player in the event (round 921). `account` is left out when the server does not know it (a stall-network seller not in the world). |
| `party`, `party_kill` | A unique's killer's party members by character name (when the killer is in a party of two or more), and whether that party took the kill (round 921). |
| `sides` | An exchange's two sides: `[{"character","account","gold","items":[item...]}]`, each with what it GAVE (round 921). |
| `price` | A stall sale's price in gold (round 921). |
| `from`, `to` | A level-up's previous and new level (round 921). |
| `entry`, `window`, `button` | The UI hook's menu entry, window and button ids (round 949). |
| `inputs`, `picks` | A UI hook window's inputs as the player left them (`{"id":"text"}`) and its picked rows (`{"id":row}`, from 0) (round 949). |

An event never holds a password, a token's secret, the text of a chat line, letter or API
message, or a whole device id.

### The kinds

| `kind` | When | `code` | Other fields |
|---|---|---|---|
| `login_refused` | The server refused a login for its own reasons. | `blocked` (an account block), `blocked_other`, `device_banned`, `device_required`, `device_limit`, `ip_limit`, `full`, `inspection`, `already_connected`, `wrong_password_limit` | `account` as typed, `ip`, `device`, `message` (the words OpenSRO's own login reply shows; a client on the original's wire shows its own text for the same code), and for a block `reason` and `until`/`forever` (and `account_id`). |
| `kicked` | The server ended a connection. | `kick` (a GM's `/ban`, `POST /v1/kick`), `ban` (an account ban of an online player), `device_ban` (every account on a banned PC), `protocol` (the original's own disconnect for a request out of place: a stall leave outside a stall), `rename` (round 950: a rename took the player out; `character_renamed` follows once the save and the rename are done) | `character`, `account`, `ip`, `device`, `by`, `reason`. No `message`: the player's client shows its own "disconnected" box. |
| `chat_dropped` | A chat-banned player's line was dropped (and answered with 0x3405). | `chat_ban` | `action`: `chat`, `global_chat`, `letter`, `guild_notice`, `academy_notice`, or `stall_name` (the stall opened under the owner's name instead). `until`/`forever`. The client shows its own chat-ban message with the end. |
| `trade_refused` | A trade-banned player's request was refused (0x3405). | `trade_ban` | `action`: `exchange`, `stall_open`, `stall_enter`. `until`/`forever`. |
| `rule_refused` | An operator's rule (`GET /v1/settings`) refused an action: a level minimum or delay (round 904), a blocked skill, item or job, or a job limit (round 913), or a scoped rule (round 934). | `level_min`, `target_level_min` (the one asked to exchange is too low), `delay`; `blocked_skill`, `blocked_item`, `blocked_job`, `job_limit_ip`, `job_limit_device`; `scoped_rule` | `action`: `exchange`, `stall`, `global_chat`; `skill_use`, `skill_learn` (`blocked_skill`), `item_use` (`blocked_item`), `job_join`, `job_suit` (`blocked_job`; the limits are `job_suit` only). `message`: the line the player was shown (none for the global chat's level, whose text the client shows for the code; a refused learn's line); `message_key` for the client's own text. Round 913's codes carry `subject` (and `subject_id` for a skill or item), the job limits `limit`. `scoped_rule` (round 934): `rule` (the id), `action` (`skill_use`, `item_use`, `exchange`, `trade`, `stall`, `party`, `pk`; round 936 `teleport_gate`, `teleport_walk_in`, `teleport_scroll`, `teleport_portal`, `teleport_recall`, with `destination`, and `subject` the destination's code name, the scroll's code name, the world's code, or `guild_recall` / `party_recall`; round 940 `berserk`, `trace`, `ride`, `restart`, `exit`, `drop`, `alchemy`, with `subject` the COS's or scroll's code name, the item's code name or `gold`, or the alchemy operation), `subject` and `subject_id` for a skill or item, or `subject` the other character's name when the scope held where that one stands; `zone`, `region`, `x`, `z` and `local` are where the matching character stands. |
| `muted`, `unmuted` | A chat ban was set or lifted (`/chatban`, `/unchatban`, `POST /v1/mute`, `/v1/unmute`). | `account` | `account`, `account_id`, `character` (when named by it), `by`; when set: `reason`, `until`/`forever`, `serial`. |
| `trade_banned`, `trade_unbanned` | A trade ban was set or lifted (`/tradeban`, `/untradeban`). | `account` | As `muted`. |
| `banned`, `unbanned` | A login block or a device ban was set or lifted (`/block`, `/unblock`, `/devban`, `/devunban`, `POST /v1/ban`, `/v1/unban`), or the server raised the automatic block for wrong passwords (`by: "server"`). | `account` or `device` | As `muted`; a device ban has `device` (the tag), and `character` and `account_id` when it was taken from a character. |

Round 921's kinds. The grants' (each also has `by`, and `request_id` when one was given):

| `kind` | When | `code` | Other fields |
|---|---|---|---|
| `message_sent` | `POST /v1/message` reached a player. | the `as` | `as`, `character`, `account`. Never the text. |
| `silk_granted` | `POST /v1/silk` changed a balance (or would have: a take from 0 still counts). | the `kind`: `silk`, `gift`, `point` | `account`, `account_id`, `character` (when named by it), `amount` (as asked), `changed` (what really changed: a take stops at 0), `balance`, `reason`. A retry answered as a duplicate makes none. |
| `item_granted` | `POST /v1/items` put an item in a bag. | `api` | `character`, `account`, `item` (with `count`). A duplicate makes none. |

The game's own facts, each published at the one place the game decides it:

| `kind` | When | `code` | Other fields |
|---|---|---|---|
| `unique_spawned` | A unique monster appeared. | `nest` (its spawn point hatched it), `gm` (`/spawnunique`) | `monster`, `zone`, `region`, `x`, `z`, `local`. |
| `unique_killed` | A unique monster died. | `kill`, `no_killer` (nobody on its damage list is still in the world), `gm` (a `/kill` no player struck) | `monster`, `zone`, `region`, `x`, `z`, `local`; with a killer: `killer` (the player the world notice names: the most damage, a party's damage summed), `party` and `party_kill`. |
| `pvp_kill` | A player killed a player. | `free_pvp` (cape enemies), `job` (a job death: trader, thief, hunter), `guild_war`, `murder` (any other kill; the player-killing system) | `killer`, `victim`, and the victim's `zone`, `region`, `x`, `z`; `local` the victim's (the killer's when the victim's place has none). `action: "victim_murderer"` when the victim was a murderer. A kill by a player's pet counts as the owner's. A duel or a battle arena is not built, so neither appears yet. |
| `exchange_done` | An exchange was dealt. | `exchange` | `sides`. |
| `stall_sold` | A stall sold an item. | `stall`, `stall_network` (bought through the stall network), `open_market` (through the consignment market) | `seller`, `buyer`, `item` (with `count`), `price` (what the buyer paid). |
| `plus_reached` | A reinforce succeeded and the item's plus is `-events-plus-min` or higher. | `reinforce` | `character`, `account`, `item` (the plus it reached; `adv_elixir` is the advanced elixir's plus the item carries, 0 for none). A failure, or a success below the threshold, makes none. |
| `level_up` | A character gained a level. | `level` | `character`, `account`, `from`, `to`. One event per level-up the client is sent: a gain of several levels at once (a big kill, a GM's `/level`) is one event with `from` and `to` apart by more than one. |

Round 924's kinds, one for each write that changed something (each has `by` and, when given,
`request_id`; a duplicate makes none):

| `kind` | When | `code` | Other fields |
|---|---|---|---|
| `character_changed` | `PATCH /v1/characters/{name}` changed a value. | `api` | `character`, `account`, `source` (`live`, `stored`), `changes` (`[{"field","from","to"}]`). |
| `character_renamed` | A character's name changed (round 950), after the commit: the character is out of the world with its save done. | `api` (`PATCH /v1/characters/{name}` with `name`), `scroll` (the player's own name change scroll at character select; no `by`) | `old`, `new`, `character` (the new name), `account`. |
| `item_taken` | An item left a character's bag or equipment. | `api` | `character`, `account`, `container` (`inventory`, `equipment`, `job_slot`), `slot`, `item` (with `count`), `source`. |
| `storage_changed` | An item or gold went into or out of a storage. | `api` | `action` (`give`, `take`), `container` (`storage`, `guild_storage`), `account` or `guild` (`{"id","name"}`), `item` and `slot`, or `gold` (negative for a take). |
| `guild_changed` | `PATCH /v1/guilds/{guild}` changed a value. | `api` | `guild`, `changes`. |
| `guild_member_kicked` | A member was expelled. | `api` | `guild`, `character`. |
| `guild_master_changed` | The master changed. | `api` | `guild`, `changes` (`master` from, to). |
| `guild_disbanded` | A guild was disbanded. | `api` | `guild`, `union_id` (the union it left, 0 for none). |
| `union_changed` | A union changed. | `guild_removed`, `leader_changed`, `disbanded` | `union_id`, `guild` (the guild put out, or the new leader), `changes` (`leader`). |
| `ui_menu` | A player picked an entry of the UI hook's menu (round 949). | `player` | `character`, `account`, `account_id`, `entry`. |
| `ui_action` | A player pressed a button in a UI hook window. | `player` | `character`, `account`, `account_id`, `window`, `button`, `inputs`, `picks`. |
| `ui_closed` | A player closed a UI hook window. | `player` | `character`, `account`, `account_id`, `window`. |
| `teleported` | A player arrived by a teleport and its client has loaded (round 1181). Not at a login. Only for a client that can show the UI hook, so bots do not fill the ring. | the way, as `opensro_teleports_total` names it: `gate`, `return_scroll`, `revive`, `other` ... | `character`, `account`, `account_id`, `zone`. |

None of these kinds is rate limited: each is one fact of play, and the ring's size is the bound
(see "Sizing the ring"). A tool that needs fewer filters them itself.

An online player banned this way also gets a `kicked` event (`code: "ban"` or `"device_ban"`)
after the `banned` one. A refused action (already muted, a GM's account) makes no event; its
audit line has it.

**Not built, so not in the feed (round 931):** a battle arena's or a capture-the-flag match's
result. Both modes run since rounds 1040 and 1041, but no winner, side, kill count or
participant list is published yet.

**Not in the feed:**

- A wrong password. It is the player's own mistake, and anyone can type one for any name. Only
  the one that reaches `-login-failure-tolerance` is shown, because it closes the connection
  (`wrong_password_limit`), and so is the automatic block it raises (`banned`, `by: "server"`).
- A login the server could not decide because the account store failed (`failed`). That is the
  server's trouble, not a rule.
- The logout countdown, and a character leaving the world by its own logout or a lost connection.
- The GM console's other commands, and changes to the settings (the audit lines have those).

**Rate limit.** A muted player who keeps typing, or a client that retries a refused login in a
loop, must not flood the feed. These kinds show at most one event a minute per key:

| Kind | Key |
|---|---|
| `chat_dropped` | the account |
| `trade_refused` | the account and the action |
| `rule_refused` | the character, the action and the code (a `scoped_rule`: and the rule's id) |
| `login_refused` | the code, the account name as typed and the address |

The events held back are counted in the next shown event's `suppressed` and in
`opensro_control_events_suppressed_total`. When the player stops, the last count is never shown.
Kicks, mutes, bans and unbans are never held back, and neither are round 921's kinds.

Round 949's `ui_menu`, `ui_action` and `ui_closed` have their own limit: 5 a second per player,
the rest dropped and counted in the next one's `suppressed` and in
`opensro_ui_reports_dropped_total{reason="rate"}` ("The UI hook").

### Sizing the ring

The ring holds `-control-events-size` events whatever their kind. One slot is a fixed 504
bytes (MEASURED on amd64), plus the event's own strings and lists beside it: a level-up or a
silk grant about 0.1 KiB more, an exchange of 12 items a side about 1 KiB more. 10,000 events
(the default) is about 6 MiB; 100,000 about 60 MiB.

Since round 921 the game's own facts fill the ring much faster than the refusals did: on a busy
server every level-up, player kill and stall sale is one event. A reader that polls every few
seconds needs the ring to hold what happens in that time, plus room for a tool that was down for
a while. As a rule, size it for an hour of play: with a few hundred players, 50,000 to 100,000.
A reader that fell behind is told by `missed`, and nothing in the game waits for it.

## Persistence and precedence

Without `-control-state-file`, API changes live until the server stops. At the next start the
flags apply again.

With `-control-state-file <path>`, every change to the settings or the schedule is written at
once, atomically. The server writes a temporary file at mode 0600 in the same directory, syncs
it, renames it over the old one and syncs the directory. The file looks like this:

```json
{"version": 1, "settings": {"stall_min_level": 20, "welcome_as": "banner"}, "schedule": [{"id": 2, "text": "...", "every_minutes": 30}]}
```

**Precedence, from lowest to highest:**

1. the built-in defaults;
2. the flags and environment variables;
3. the state file's `settings`;
4. later PATCHes.

Only the fields in the file are overridden. A PATCH with `null` removes a field from the file, so
that field follows the flags again. An operator who changes a flag for a field the file overrides
must also clear the override (`PATCH {"field": null}`), or the file wins.

The server refuses to start (exit 2) when the file cannot be read, is not this JSON, names an
unknown field or holds a value the registry refuses. It does not silently drop an operator's
override. A schedule entry the file holds but that is no longer valid is skipped with a warning.
A missing file counts as empty.

The state file is read and applied, and the schedule runs, even while `-control-addr` is off. You
can stop the API and keep its changes.

## The notice schedule

Each entry is a notice sent by the server itself every `every_minutes`. With a `start`, it fires
at `start`, `start + every`, and so on. Without one, the first notice comes one interval after
the entry was added; after a restart it counts from the server's start. It stops at `end` if one
is given. A clock jump or a stall does not cause a burst of missed notices: the entry fires once
and goes back on its grid.

Each notice goes through the same path as `POST /v1/notice` and the GM `/notice`. It is logged as
`scheduled notice sent (control API schedule) id=N reached=M every_minutes=E`. The schedule runs in the process that serves the API; in
a cluster that is the world process.

## Audit and metrics

Each request that changes something writes one INFO line:

```
level=INFO msg="control API" who=panel what=mute target="character Aria" before=- after="{\"serial\":3,\"type\":\"chat\",...}" result=ok
level=INFO msg="control API" who=panel what=settings before="{\"stall_min_level\":0}" after="{\"stall_min_level\":20}" result=ok
level=INFO msg="control API" who=panel what=settings before="{\"max_players\":0}" after=- result=refused reason="max players 0: want 1..65535"
level=INFO msg="control API" who=panel what=kick target="character Bram" before=- after=- result=refused reason="no character named Bram is in the world"
```

`before` and `after` are compact JSON, and `-` stands for nothing. For a refused PATCH, `before`
holds the values that were asked for. `target` and `reason` appear only when they have a value.

`what` is one of:

- `settings`, `notice`;
- `schedule add`, `schedule replace`, `schedule delete`;
- `kick`, `mute`, `unmute`, `ban`, `unban`;
- `message`, `silk`, `items` (round 921; a replayed `request_id` writes none, a ledger duplicate
  writes one with `"duplicate":true`).

The status, settings, players, bans and events reads write no audit line. Round 923's reads
(characters, items, storage, guilds, unions, capabilities) each write one **DEBUG** line, not
INFO, because a panel makes many:

```
level=DEBUG msg="control API read" who=panel what=character target=Aria
level=DEBUG msg="control API read" who=panel what=characters query="q=ar&limit=20"
```

Every request, reads included, counts in `opensro_control_requests_total{endpoint, result}`:

- `endpoint` is the route's name: `status`, `settings_get`, `settings_patch`, `players`, `notice`,
  `schedule_get`, `schedule_add`, `schedule_put`, `schedule_delete`, `kick`, `mute`, `unmute`,
  `ban`, `unban`, `bans`, `events`, round 921's `message`, `silk`, `items`, round 923's
  `capabilities`, `characters`, `character`, `character_items`, `account_storage`, `guilds`,
  `guild`, `guild_storage`, `unions`, `union`, round 949's `ui_menu_get`, `ui_menu_put`,
  `ui_player`, `ui_window_put`, `ui_window_delete`, `ui_hud_put`, `ui_hud_delete`, round 1181's
  `character_autoequip`, or `unknown`. A request to a group that is
  turned off counts under the group's name (`characters.read`, `silk`) with the result
  `disabled`;
- `result` is `ok`, `bad_request`, `refused`, `unauthorized`, `not_found`, `method_not_allowed`,
  `too_large`, `internal`, `unavailable` or `disabled`.

The event feed counts each event in `opensro_control_events_total{kind}`, and each event the rate
limit held back in `opensro_control_events_suppressed_total{kind}` (round 908).

## No TLS

The API speaks plain HTTP. On loopback only processes on the same machine can reach it. Treat a
token like a root password for the game: whoever holds it can ban anyone. If a panel on another
machine needs the API, keep it on loopback and reach it through an SSH tunnel or a TLS reverse
proxy with its own authentication. `-control-allow-remote` exists for that proxy case; never
expose the port to the internet.

## For OpenFilter and other tools

- **Base URL**: `http://127.0.0.1:<port>/v1`, the server's `-control-addr`. Run the filter on the
  same host, or reach the API through a tunnel.
- **Token**: give the tool its own named entry (`openfilter:<secret>`). Its actions are then
  audited as `who=openfilter` and recorded as `executor=control:openfilter`, and you can revoke
  it alone. The tool should read the secret from a file or secret store at mode 0600, send it only
  in the `Authorization` header, and never log it.
- **What a filter usually needs**:
  - `GET /v1/players` for the address and device tag of each online player;
  - `POST /v1/ban {"device": "<tag>", ...}` or `{"account": ...}` to act on what it sees;
  - `GET /v1/bans` to mirror the ban lists;
  - `POST /v1/kick` to drop a connection;
  - `GET /v1/events?after=<next>&boot=<boot>&wait=25` in a loop, to show when the server itself
    refuses a login, kicks someone, drops a muted player's chat or refuses a trade ("Events").
    Keep `next` and `boot` from each answer. Give the request a timeout a few seconds longer
    than the wait: a 20 s timeout with `wait=15`, for example.
  Device tags are the same 12 hex characters as the login line's `device=`.
- **Rewards and messages** (round 921): `POST /v1/message`, `/v1/silk` and `/v1/items`, each with
  a `request_id` the tool makes once per reward (for example the vote's id), so a retry after a
  timeout never pays twice. The feed's `unique_killed`, `pvp_kill`, `level_up` and the others say
  what happened; the tool decides what, if anything, follows.
- **What a panel usually reads** (round 923): `GET /v1/capabilities` first, to hide what this
  server does not offer; `GET /v1/characters?q=` to find a player online or not; then the
  character, its items, its account's storage, its guild and union ("Reads"). Round 931: the
  character read also has its title, berserk, murder record and PvP state, job suit and buffs, and
  `GET /v1/players` the title, suit, PvP state and berserk of each player.
- **Admin changes** (round 924): `GET /v1/capabilities` says which write groups are on; the
  destructive ones (`items.take`, `guilds.manage`, `unions.manage`) are off until the operator
  names them in `control_enabled_routes`. Send a `request_id` with each write (`?request_id=`
  on a DELETE) and show the answer's `changes` or `removed` ("Writes").
- **A UI for players** (round 949): `GET /v1/capabilities` `ui` for the limits; `PUT /v1/ui/menu`
  once at start; a window or HUD line per player when the feed's `ui_menu` asks for it; the
  player's presses as `ui_action` in the feed. `GET /v1/players` says whose client can show it
  (`"ui": true`) ("The UI hook").
- **Auto-equip** (round 1181): `POST /v1/characters/{name}/autoequip` with `all` when a player asks
  for it, `upgrade` on the feed's `teleported` ("Auto-equip").
- **Errors**: retry only on 500 or 503, with the same `request_id`. A 409 is a final answer from
  the game's rules. Show its message to the operator as it is.

## Curl examples

```sh
H="Authorization: Bearer $(cat /etc/opensro/control-secret)"
curl -sS -H "$H" http://127.0.0.1:9470/v1/status
curl -sS -H "$H" -X PATCH -d '{"stall_min_level":20}' http://127.0.0.1:9470/v1/settings
curl -sS -H "$H" -X POST  -d '{"text":"Server restart in 10 minutes."}' http://127.0.0.1:9470/v1/notice
curl -sS -H "$H" -X POST  -d '{"text":"Vote for us!","every_minutes":60}' http://127.0.0.1:9470/v1/notices/schedule
curl -sS -H "$H" -X POST  -d '{"character":"Aria","minutes":30,"reason":"spam"}' http://127.0.0.1:9470/v1/mute
curl -sS -H "$H" -X POST  -d '{"account":"bob","forever":true,"reason":"botting"}' http://127.0.0.1:9470/v1/ban
curl -sS -H "$H" -X POST  -d '{"account":"bob"}' http://127.0.0.1:9470/v1/unban
curl -sS -H "$H" 'http://127.0.0.1:9470/v1/events?after=latest&wait=25'
curl -sS -H "$H" -X POST  -d '{"character":"Aria","text":"Thanks for voting!","as":"whisper","from":"VoteBot"}' http://127.0.0.1:9470/v1/message
curl -sS -H "$H" -X POST  -d '{"account":"bob","amount":50,"kind":"gift","reason":"vote","request_id":"vote-81723"}' http://127.0.0.1:9470/v1/silk
curl -sS -H "$H" -X POST  -d '{"character":"Aria","item":"ITEM_EXAMPLE_ELIXIR","count":5,"request_id":"evt-12"}' http://127.0.0.1:9470/v1/items
curl -sS -H "$H" http://127.0.0.1:9470/v1/capabilities
curl -sS -H "$H" 'http://127.0.0.1:9470/v1/characters?q=ari&limit=20'
curl -sS -H "$H" http://127.0.0.1:9470/v1/characters/Aria/items
curl -sS -H "$H" http://127.0.0.1:9470/v1/accounts/alice/storage
curl -sS -H "$H" http://127.0.0.1:9470/v1/guilds/Lions
curl -sS -H "$H" -X PATCH  -d '{"level":{"set":40},"gold":{"add":100000},"request_id":"fix-1"}' http://127.0.0.1:9470/v1/characters/Aria
curl -sS -H "$H" -X PATCH  -d '{"position":"town"}' http://127.0.0.1:9470/v1/characters/Aria
curl -sS -H "$H" -X POST   -d '{"gold":5000,"request_id":"refund-7"}' http://127.0.0.1:9470/v1/accounts/alice/storage/items
curl -sS -H "$H" -X DELETE 'http://127.0.0.1:9470/v1/characters/Aria/items/inventory/14?count=2&request_id=ticket-3'
curl -sS -H "$H" -X PATCH  -d '{"notice":{"title":"Welcome","body":"Raid at nine"}}' http://127.0.0.1:9470/v1/guilds/Lions
curl -sS -H "$H" -X PUT    -d '{"entries":[{"id":"events","label":"Events"}]}' http://127.0.0.1:9470/v1/ui/menu
curl -sS -H "$H" -X PUT    -d '{"title":"Events","blocks":[{"kind":"text","text":"Raid at nine"},{"kind":"buttons","buttons":[{"id":"join","label":"Join"}]}]}' http://127.0.0.1:9470/v1/players/Aria/ui/windows/events
curl -sS -H "$H" -X PUT    -d '{"text":"Raid in {time}","until":1797452842}' http://127.0.0.1:9470/v1/players/Aria/ui/hud/raid
```

## Limits

- **The UI hook (OPEN, round 949).** It reaches only characters on this process, and the
  menu is kept in memory only: a restart forgets it, and a tool puts it again at its start.
- **Clusters (OPEN).** `GET /v1/players` and `GET /v1/status` list and count the characters this
  process holds. In a cluster, characters on another world process are not listed. Run the API
  on the process players enter through. Kicks, bans and notices take the same paths as the GM
  console's commands there. The event feed, too, holds only this process's events: a chat
  dropped or a trade refused on another world process is in that process's feed. Round 921's
  `message` and `items` reach only characters on this process (404 otherwise); `silk` changes
  any account, but tells only a character on this process at once (another one sees it at its
  next balance push).
- **Writes on one process (OPEN).** Round 924's writes change a character in the world only on
  this process; one in the world on another process is changed in its stores as an offline one
  is (`source: stored`), and that process does not see the change until the character enters
  again (it may write its own values over it first).
  Run the API on the process players enter through.
- **No offline item delivery (OPEN).** `POST /v1/items` needs the character in the world; a
  delivery chest for offline characters is not built.
- **The feed is in memory.** A restart empties it, and a reader learns that from `boot`.
- **No login-time notice board.** The gateway's notice board (0xA104) still answers with an empty
  list. The welcome is sent on world entry.
- **The 512-byte notice limit** (OURS) applies to the GM `/notice` too, since both use one rule.
- **Token rotation** needs a restart.

## Stack sizes

**OURS.** An admin can send `{"stack_sizes":{"hp_potions":5000,"arrows":2500}}`
to the settings route. To keep the arrow setting and remove the potion
override, send `{"stack_sizes":{"arrows":2500}}`. Send `{"stack_sizes":null}`
to restore all defaults. With a control state file the settings persist.
OpenFilter is optional. Neither a patch nor a reset rewrites the item table.

Available keys are `hp_potions`, `mp_potions`, `recovery`, `cures`, `scrolls`,
`arrows`, `bolts`, `crates`, `fireworks`, `trade_goods`, `quest_items`,
`elixirs`, `stones`, `tablets`, `materials`, `elements`, `alchemy_other`,
`tickets`, `consumables` and `summons`. Only already stackable 3/3 items
participate. TypeID3 and TypeID4 select the category. The upper limit for
an override fits a positive signed 16-bit purchase count. A larger
existing baseline remains valid when there is no override.

Reducing a limit leaves held quantities intact. A stack at or above its
new limit cannot receive more. A split may create a stack up to the new
limit. The new limit applies to fresh placements and merges.

The server sends the resolved limits at world entry and after a change
on the next environment tick. Packet `0x38f1` starts with a zero-based
part number and total part count (two little-endian u16s), followed by up
to 640 pairs of item ID (u32) and limit (u16). The parts are sent as a
single ordered batch. Missing IDs have limit one. The client replaces
its lookup only on a complete snapshot and clears it on disconnect.

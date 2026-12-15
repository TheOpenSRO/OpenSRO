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
`server/cmd/server/control923.go` (the read stores and `-control-disabled-routes`).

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
| 403 | `disabled` | The route's optional group is turned off on this server (round 923, `control_disabled_routes`; see "Capabilities"). |
| 404 | `not_found` | Unknown path, no such schedule entry, no logged-in device with that tag, or (round 923) no character, account, guild or union with that name or id. |
| 405 | `method_not_allowed` | The path exists but not for this method. `Allow` lists the methods it takes. |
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
| GET | `/v1/players` | none | `{"count":N,"players":[{"name","account","account_id","character_id","level","zone","region","x","z","ip","device","connected_since","bot"}]}` sorted by name. `device` is the 12-hex tag, or `-` for a client that sent none. `connected_since` is when the account logged in. `bot` (round 907) is the kind of bot the character's client declared and the server accepted, `external`, `beside-client` or `builtin`; the field is absent when none is on. | 401 |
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
| `whisper` | A whisper "name(FROM):text" in the chat, from `from` (default: the server's name, `-retail-shard-name`, "OpenSRO"). `from` is 1 to 32 bytes with no spaces. A player who blocks whispers from that name gets nothing, and the answer is 409. | 0x3026 type 2 |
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
| `max_plus` | integer | 0-250 | `-max-plus` |
| `level_cap` | integer, 0 = the level table's own | 0-255 | `-level-cap` |
| `welcome_text` | string, `{name}` substituted | 0-512 bytes | `-welcome-text` |
| `welcome_as` | `"notice"` or `"banner"` | | `-welcome-as` |
| `bot_policy` | `"allowed"`, `"builtin"` or `"refused"` | | `-bot-policy` (round 907), read at **every bot hello**: a change applies to the declarations from then on, sessions already accepted stay (`docs/protocol/bot_hello.md`) |
| `max_bots_per_ip` | integer, 0 = off | 0-65535 | `-max-bots-per-ip` (round 907), read at every bot hello |
| `blocked_skills` | array of skill ids or code names (strings or whole numbers); `[]` or `null` = none | at most 4096 entries | `-blocked-skills` (round 913, a comma-separated list there). An entry blocks its **whole skill group**: name any level of a skill and every level is blocked, learned or used. Read at every skill use and learn |
| `blocked_items` | array of item ids or code names | at most 4096 entries | `-blocked-items` (round 913), read at every item use |
| `blocked_jobs` | array of `"trader"`, `"thief"`, `"hunter"` (or 1, 2, 3; `"robber"` = thief) | | `-blocked-jobs` (round 913), read at every job join and every job suit put on |
| `control_disabled_routes` | array of route group names; `[]` = none | the groups `GET /v1/capabilities` lists | `-control-disabled-routes` (round 923): the control API's optional groups turned off, read at every request. An unknown name is refused |
| `max_jobs_per_ip`, `max_jobs_per_device` | integer, 0 = off | 0-65535 | `-max-jobs-per-ip`, `-max-jobs-per-device` (round 913): how many characters from one address (the PROXY-v2 real one behind a proxy) or one device may wear a job suit at once. GM accounts are exempt (the user's decision). Read when a suit goes on |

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

The registry's `Validate` sets the ranges, and a refusal quotes it, for example
`max players 0: want 1..65535`. The game reads a change at its next use. A rate applies to the
next kill, a level minimum to the next request. The capacity and inspection apply to the next
server-list status and the next login, and the per-IP limit to the next login. The welcome
applies to the next world entry.

## Capabilities (round 923)

`GET /v1/capabilities` lists the **optional route groups** this build offers and whether each
answers now. A tool reads it once at start (and after a 403) and hides what is off, instead of
probing for 404s:

```json
{"api":"v1","version":"v0.1.690","routes":{"characters.read":true,"items.read":true,"storage.read":true,
 "guilds.read":true,"unions.read":false,"message":true,"silk":true,"items":true},"disabled":["unions.read"]}
```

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
| `message`, `silk`, `items` | round 921's `POST /v1/message`, `/v1/silk`, `/v1/items` ("Grants"); each is `true` when its game hook is wired |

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
| GET | `/v1/characters/{name}/items` | `{"source","id","name","equipment":[slot],"job_slot":[slot],"inventory":[slot],"avatar":[slot],"pets":[pet]}`. |
| GET | `/v1/accounts/{name}/storage` | `{"account","account_id","gold","size","items":[slot]}`: the account's warehouse and its stored gold. |
| GET | `/v1/guilds?q=&limit=&offset=` | `{"q","limit","offset","total","count","guilds":[{"id","name","level","gp","members","master":{"id","name"},"union_id"}]}`. `union_id` is `null` outside a union. |
| GET | `/v1/guilds/{guild}` | `{guild}` is an id or a name (a whole number is an id). See below. |
| GET | `/v1/guilds/{guild}/storage` | `{"guild_id","guild","gold","size","items":[slot]}`. `size` is the guild level's storage size. |
| GET | `/v1/unions` | `{"count","unions":[union]}`, by id. |
| GET | `/v1/unions/{id}` | One `union`. |

**One character** (`Aria`, in the world):

```json
{"source":"live","id":41,"name":"Aria","account":"alice","account_id":12,"online":true,
 "race":"china","gender":"china_woman","level":32,"max_level":32,"exp":120455,"sp":3120,
 "gold":845000,"stat_points":0,"str":51,"int":78,"hp":1490,"max_hp":1490,"mp":1210,"max_mp":1650,
 "dead":false,"berserk_orbs":2,"zone":"jangan","region":24998,"x":6438.5,"y":-32.1,"z":1062.3,
 "guild":{"id":7,"name":"Lions","union_id":3},
 "job":{"kind":"trader","level":3,"exp":10200,"contribution":0,"alias":"Seller"},
 "silk":{"silk":100,"gift":5,"point":0},"deleting_since":null,"not_kept":["created","last_logout"]}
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
- `job` is `{"kind":"none",...}` outside the job guilds. `silk` is the account's three balances,
  round 921's kinds (`silk`, `gift`, `point`).
- `not_kept` names what OpenSRO does not store, so it is never in an answer: the creation time
  and the last logout.

**A slot** (every container):

```json
{"slot":6,"slot_name":"weapon","ref_id":3632,"code":"ITEM_CH_SWORD_01_A_DEF","count":1,"plus":7,"adv_plus":0,
 "durability":41,"magic_options":[{"id":11,"value":3,"code":"MATTR_STR"}]}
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
| `killer`, `victim`, `seller`, `buyer` | `{"character"[,"account"]}`: a player in the event (round 921). `account` is left out when the server does not know it (a stall-network seller not in the world). |
| `party`, `party_kill` | A unique's killer's party members by character name (when the killer is in a party of two or more), and whether that party took the kill (round 921). |
| `sides` | An exchange's two sides: `[{"character","account","gold","items":[item...]}]`, each with what it GAVE (round 921). |
| `price` | A stall sale's price in gold (round 921). |
| `from`, `to` | A level-up's previous and new level (round 921). |

An event never holds a password, a token's secret, the text of a chat line, letter or API
message, or a whole device id.

### The kinds

| `kind` | When | `code` | Other fields |
|---|---|---|---|
| `login_refused` | The server refused a login for its own reasons. | `blocked` (an account block), `blocked_other`, `device_banned`, `device_required`, `device_limit`, `ip_limit`, `full`, `inspection`, `already_connected`, `wrong_password_limit` | `account` as typed, `ip`, `device`, `message` (the words OpenSRO's own login reply shows; a client on the original's wire shows its own text for the same code), and for a block `reason` and `until`/`forever` (and `account_id`). |
| `kicked` | The server ended a connection. | `kick` (a GM's `/ban`, `POST /v1/kick`), `ban` (an account ban of an online player), `device_ban` (every account on a banned PC), `protocol` (the original's own disconnect for a request out of place: a stall leave outside a stall) | `character`, `account`, `ip`, `device`, `by`, `reason`. No `message`: the player's client shows its own "disconnected" box. |
| `chat_dropped` | A chat-banned player's line was dropped (and answered with 0x3405). | `chat_ban` | `action`: `chat`, `global_chat`, `letter`, `guild_notice`, `academy_notice`, or `stall_name` (the stall opened under the owner's name instead). `until`/`forever`. The client shows its own chat-ban message with the end. |
| `trade_refused` | A trade-banned player's request was refused (0x3405). | `trade_ban` | `action`: `exchange`, `stall_open`, `stall_enter`. `until`/`forever`. |
| `rule_refused` | An operator's rule (`GET /v1/settings`) refused an action: a level minimum or delay (round 904), a blocked skill, item or job, or a job limit (round 913). | `level_min`, `target_level_min` (the one asked to exchange is too low), `delay`; `blocked_skill`, `blocked_item`, `blocked_job`, `job_limit_ip`, `job_limit_device` | `action`: `exchange`, `stall`, `global_chat`; `skill_use`, `skill_learn` (`blocked_skill`), `item_use` (`blocked_item`), `job_join`, `job_suit` (`blocked_job`; the limits are `job_suit` only). `message`: the line the player was shown (none for the global chat's level, whose text the client shows for the code; a refused learn's line); `message_key` for the client's own text. Round 913's codes carry `subject` (and `subject_id` for a skill or item), the job limits `limit`. |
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
| `unique_spawned` | A unique monster appeared. | `nest` (its spawn point hatched it), `gm` (`/spawnunique`) | `monster`, `zone`, `region`, `x`, `z`. |
| `unique_killed` | A unique monster died. | `kill`, `no_killer` (nobody on its damage list is still in the world), `gm` (a `/kill` no player struck) | `monster`, `zone`, `region`, `x`, `z`; with a killer: `killer` (the player the world notice names: the most damage, a party's damage summed), `party` and `party_kill`. |
| `pvp_kill` | A player killed a player. | `free_pvp` (cape enemies), `job` (a job death: trader, thief, hunter), `guild_war`, `murder` (any other kill; the player-killing system) | `killer`, `victim`, and the victim's `zone`, `region`, `x`, `z`. `action: "victim_murderer"` when the victim was a murderer. A kill by a player's pet counts as the owner's. A duel or a battle arena is not built, so neither appears yet. |
| `exchange_done` | An exchange was dealt. | `exchange` | `sides`. |
| `stall_sold` | A stall sold an item. | `stall`, `stall_network` (bought through the stall network) | `seller`, `buyer`, `item` (with `count`), `price` (what the buyer paid). |
| `plus_reached` | A reinforce succeeded and the item's plus is `-events-plus-min` or higher. | `reinforce` | `character`, `account`, `item` (the plus it reached; `adv_elixir` is the advanced elixir's plus the item carries, 0 for none). A failure, or a success below the threshold, makes none. |
| `level_up` | A character gained a level. | `level` | `character`, `account`, `from`, `to`. One event per level-up the client is sent: a gain of several levels at once (a big kill, a GM's `/level`) is one event with `from` and `to` apart by more than one. |

None of these kinds is rate limited: each is one fact of play, and the ring's size is the bound
(see "Sizing the ring"). A tool that needs fewer filters them itself.

An online player banned this way also gets a `kicked` event (`code: "ban"` or `"device_ban"`)
after the `banned` one. A refused action (already muted, a GM's account) makes no event; its
audit line has it.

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
| `rule_refused` | the character, the action and the code |
| `login_refused` | the code, the account name as typed and the address |

The events held back are counted in the next shown event's `suppressed` and in
`opensro_control_events_suppressed_total`. When the player stops, the last count is never shown.
Kicks, mutes, bans and unbans are never held back, and neither are round 921's kinds.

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
  `guild`, `guild_storage`, `unions`, `union`, or `unknown`. A request to a group that is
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
  character, its items, its account's storage, its guild and union ("Reads").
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
```

## Limits

- **Clusters (OPEN).** `GET /v1/players` and `GET /v1/status` list and count the characters this
  process holds. In a cluster, characters on another world process are not listed. Run the API
  on the process players enter through. Kicks, bans and notices take the same paths as the GM
  console's commands there. The event feed, too, holds only this process's events: a chat
  dropped or a trade refused on another world process is in that process's feed. Round 921's
  `message` and `items` reach only characters on this process (404 otherwise); `silk` changes
  any account, but tells only a character on this process at once (another one sees it at its
  next balance push).
- **No offline item delivery (OPEN).** `POST /v1/items` needs the character in the world; a
  delivery chest for offline characters is not built.
- **The feed is in memory.** A restart empties it, and a reader learns that from `boot`.
- **No login-time notice board.** The gateway's notice board (0xA104) still answers with an empty
  list. The welcome is sent on world entry.
- **The 512-byte notice limit** (OURS) applies to the GM `/notice` too, since both use one rule.
- **Token rotation** needs a restart.

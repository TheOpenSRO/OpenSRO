# The consignment market

Round 1046. A player leaves items with the market keeper (`NPC_OPEN_MARKET_JUEL`, interaction id 0x23);
they are sold while the player is away and paid out later. `s:` is the game server, `c:` the client; READ
unless marked. Server: `internal/openmarket`, `internal/session/openmarket.go`. Client:
`scripts/net/open_market_net.gd`, `scripts/ui/hud/open_market_*.gd`.

## 1. Rules

- The keeper's line sends 0x7046 {npc, 0x23}; the server sets INTERACTMODE 9 (`s:0x51b580`), which every
  request below but 0x750E needs.
- An entry is on sale for 3 days (`s:0x478050`), a ticket's extra time added. A sold or expired entry waits
  28 days for its owner, then it is deleted (`s:0x4789d0`).
- 10 entries an account, more with a ticket (`s:0x478c00`); prices 1 to 9,999,999,999 (`s:0x47aa80`).
- Fees by price (`s:0x47a410`, defaults `s:0x478e30`): below 1,000,000 nothing; from there a deposit of 1 %
  when the entry is put up and 3 % of a sale, or the ticket's own percentage. A sale pays price + deposit -
  fee. An entry taken back, or expired, loses its deposit.
- A search returns at most 500 rows, ten a page.

## 2. Packets

| Opcode | Body |
|---|---|
| C 0x7506 | u8 kind (0 search, 1 own), str seller, u32 pid, u32 ref: an entry's item |
| S 0xB506 | 1, u8 kind, str seller, u32 pid, item |
| C 0x7507 | empty: close |
| C 0x7508 | u8 n, n x {u8 slot, u32 qty, u32 ref, u32 group, u64 price}: put up |
| S 0xB508 | 1, u8 n, n x {u8 slot, u8 status, u32 pid, u32 ref, u64 deposit, u64 fee, u32 end} |
| C 0x7509 | u8 mode (1 one entry, 0 every expired one), [u32 pid]: take back |
| S 0xB509 | 1, u8 n, n x {u32 pid, u8 slot, item} |
| C 0x750A | str seller, u32 pid, u32 ref: buy |
| S 0xB50A | 1, u32 pid, u8 slot, item |
| C 0x750B | u8 n, n x u32 pid: settle |
| S 0xB50B | 1, u8 n, n x u32 pid |
| C 0x750C | u8 mode (1 first, 2 new, 3 page), u8 page, u32 group, u8 class, str name: search |
| S 0xB50C | 1, u8 n, u8 pages, n x {u32 pid, str seller, u8 status, u32 ref, u32 qty, u64 price, u32 end} |
| C 0x750E | empty: the own entries, once a world entry |
| S 0xB50E | 1, u8 n, n x {u32 pid, u8 status, u32 ref, u32 qty, u64 price, u64 deposit, u64 fee, u32 end} |
| S 0x350D | u8 n, n x {u32 pid, u32 ref, u8 status, u32 end}: sold, expired, deleted |
| S 0x3530, 0x3531 | u32 ref, u32 seconds: a ticket begins, its time |
| S 0x3532 | u32 ref: it ends |

Status: 0 on sale, 1 sold, 2 expired, 0xFF gone. A refusal is {2, u16 code}, texts of category 34
(`c:0x7b8b40`). A slot counts from the first worn one: 13 is the bag's first.

## 3. The ticket

`ITEM_MALL_OPEN_MARKET_TICKET` (3/3/13/19): Param1 its seconds, Param2 the places it adds, Param3 the
seconds it adds to a sale, Param4 its fee in percent.

## 4. The window

`CNIFOpenMarket` (190), `res_ui\open_market_main.2dt`: search, registration and settlement under three
tabs. A search needs a class and a type, and a degree where the type has them. An item dropped on a free
row opens the price box; it then waits, its bag slot dimmed, until Register sends all of them.

## 5. The boxes

`res_ui\open_market_1_1.2dt` the price, `1_2` a cancel, `1_3` the fee with its check box, `1_4` a purchase.
OURS: the longer English lines wrap; the original's areas hold one line each.

## 6. The notice window

`CNIFOpenMarketAlramWnd` (197), `res_ui\open_market_2.2dt`, behind an icon by the minimap while a ticket
runs: the own entries on sale, sold and expired, one section open at a time.

## 7. OURS

- An action is one database transaction; when it fails the request is refused, where the original logs the
  player out.
- More items than free places are refused 0x7017; the original asks for one free place only.
- A ticket's end shortens only the entries it lengthened; the original shortens every one.
- An entry of an absent owner expires on time; the original does it at the next login, with the same times.
- A purchase's price is shown, not typed.

The keeper stands where the server's own placement data puts her; without a row for her the market cannot
be opened.

# Shared links between the proxy and the server

Status: OURS (round 1300). The original has nothing of the kind; no player sees a
difference.

A proxy on the server's machine reaches it through the socket of `-proxy-socket`.
Every connection there is either

- **one player's own**: it opens with a PROXY protocol v2 header, and everything
  after it is the player's stream; or
- **a shared link**: it opens with the 16 bytes `OPENSRO-LINK/1\r\n` and carries
  many players.

The server answers a link's 16 bytes with the same 16 bytes. A server from before
the links closes the connection without a word, as it does for any bad header; the
proxy then opens one connection for each player. A proxy need not wait with
anything else: it sends no frame before the answer.

## Frames

Both directions, all numbers little-endian:

| Offset | Type | Field |
|---|---|---|
| 0 | u32 | length of the payload, at most 65,536 |
| 4 | u32 | player |
| 8 | u8 | kind |
| 9 | | payload |

| Kind | From | Payload | Meaning |
|---|---|---|---|
| 1 open | proxy | none | a new player |
| 2 data | both | bytes | the next bytes of the player's stream |
| 3 close | both | none | the sender is done with the player |
| 4 credit | both | u32 | how many more data bytes the other side may send |

- The proxy numbers the players of a link upwards and never uses a number twice.
- A player's stream from the proxy opens with the PROXY v2 header that would open a
  connection of its own. The same time limit holds for it.
- Frame borders mean nothing: a stream may be cut anywhere.
- After a side has sent close it sends nothing more for that player and passes over
  what still arrives. What was sent before the close is still delivered.

## Windows

Each player has 262,144 bytes of credit in each direction to begin with. Data uses
it up; the receiver gives it back once the bytes are read (both ends do so when half
a window has been read). So a player whose client reads slowly fills its own window
and nobody else's, and the server's own limits for slow players apply to it as they
do on a connection of its own.

## Errors

An unknown kind, a longer payload, a credit that is not four bytes, data past the
window, credit past a full window, or a number that is not above the last one ends
the whole link and with it every player on it. Frames for a player who is gone are no
error: they crossed the close.

## Why

With a connection for each player, every message to every player is a write in the
server and a read in the proxy. On a link, what all its players are sent while the
last write is under way leaves in the next one. Nothing is held back for that: an
idle link lets the goroutines that are ready to run queue what they have, once
(round 1303), and writes, with no timer in it.

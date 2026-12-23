extends RefCounted
class_name Heartbeat

## Round 1047 (OURS): the connection's own check. A logged-in client sends the
## ping 0x00FC with TOKEN every EVERY_MS, standing still or not; the server
## echoes it, and ends a connection that sent one and then nothing for a
## minute (server/internal/session/ping.go). The client gives a server that
## echoed one the same minute. A server that never echoes is not judged.

const TOKEN := 0xffffffff
const EVERY_MS := 10000
const DEAD_MS := 60000

var _on := false
var _echoed := false
var _sent := 0
var _heard := 0

func start(now: int) -> void:
	_on = true
	_echoed = false
	_sent = now - EVERY_MS
	_heard = now

func stop() -> void:
	_on = false

## Any packet of the server's.
func heard(now: int) -> void:
	_heard = now

func echoed() -> void:
	_echoed = true

## Whether to send one now; it counts as sent.
func due(now: int) -> bool:
	if not _on or now - _sent < EVERY_MS:
		return false
	_sent = now
	return true

## Whether the server is gone. Judged after a frame's reads, so what waited in
## the socket while the game was busy counts.
func dead(now: int) -> bool:
	return _on and _echoed and now - _heard >= DEAD_MS

package session

// The logout countdown (round 904): the System menu's Exit and Restart.
//
// READ, both binaries (s: SR_GameServer.exe, c: sro_client.exe):
//
//	C->S 0x7005 {u8 mode}             1 Exit, 2 Restart (CIFSystemWnd's buttons
//	                                  c:0x6f5260 -> 1, c:0x6f51f0 -> 2, both
//	                                  through c:0x81f030)
//	S->C 0xB005 {1, u8 seconds, u8 mode}   the countdown started
//	S->C 0xB005 {2, u16 code}         refused: 0x0801 UIIT_MSG_LOGOUT_ERR_CANT_
//	                                  LOGOUT_IN_BATTLE_STATE, 0x0802 UIIT_MSG_
//	                                  LOGOUT_ERR_CANT_LOGOUT_WHILE_TELEPORT_
//	                                  WORKING (the client's category 0xf,
//	                                  c:0x7ba2e3)
//	C->S 0x7006 {}                    cancel (c:0x81f100)
//	S->C 0xB006 {1} | {2, u16 0}      cancelled / not counting (s:0x50f130)
//	S->C 0x300A {}                    the countdown ran out (c:0x86d550 ->
//	                                  0x788180: mode 1 quits, mode 2 restarts)
//
// The server (GObjPC::FUN_0050eff0, s:0x50eff0): in the battle state
// (chardata +0xd) the request is refused 0x0801 -- unless the job state
// (slot 0x11c) is 4 and neither pc+0x21ec, a fortress at war nor pc+0x1cbc's
// +0x44 says otherwise; a running teleport (slot 0x120, GetTeleportState) is
// 0x0802. Otherwise FUN_0050ef70(1) halts the mover (slot 0x6a8), cancels an
// exchange (0x182b, exchange_verify.md) and sets the countdown, pc+0x202c, to
// 5 -- 60 (0x3c) when the transport carries trade goods (slot 0x2e8,
// IHaveTradeItem) -- and the state byte (chardata +0x11) to 4. MEASURED: a
// second 0x7005 while it runs gets no answer and does not restart it; 0xB005
// {1, 5, mode} answers within tens of milliseconds and 0x300A follows 4.1-5.0
// s later (the shared 1 Hz tick's phase). CGObjPC::PeriodicUpdate (s:0x52aa90) takes one from it each
// second while the state is 4; below 1 the client is sent 0x300A and the
// character leaves the world (FUN_004df050(4)). 0x7006 in state 4 zeroes it
// and answers {1}; in any other state {2, 0}.
//
// The client (c:0x780fe0 on 0xB005's {1}): a 1000 ms timer prints
// UIIT_MSG_LOGOUT_REMAIN_TIME ("... %d seconds ...") with the seconds at once
// and again with each second left while more than 0 remain (c:0x78a0ce); it
// sends 0x7006 itself when the player clicks the ground to move while the
// countdown runs (c:0x78f9be in the click handler 0x78f8d0; MEASURED: 0x7006,
// then the move, 0xB006 {1} and "Logout countdown has been canceled."). On
// 0x300A Exit closes the client and Restart (MEASURED) returns to the login
// screen on a new connection. A return scroll's cast is refused 0x0802
// (MEASURED, "Cannot exit the game while teleporting.").
//
// OpenSRO: the countdown is settings.LogoutSeconds / LogoutTradeSeconds (the
// READ 5 and 60 by default), its own one-second ticker per session. OURS,
// disclosed: the battle state refuses without the job-state-4 exception
// (OpenSRO's job state has no 4 in that sense; fortress wars are not
// modelled); the teleport state is OpenSRO's scroll cast (scrollHolds); after
// 0x300A the server closes the connection itself if the client has not
// within logoutCloseGrace (the original's agent ends the session; a client
// that ignored 0x300A would otherwise stay). While the countdown runs an
// item use is refused 0x186b UIIT_MSG_STRGERR_CANT_OPERATE_REQUESTED_JOB_
// DURING_LOGOUT, UseByKind's opening test of the same state byte.

import (
	"context"
	"encoding/binary"
	"log/slog"
	"sync"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

const (
	OpLogoutCancel         uint16 = 0x7006
	OpLogoutCancelResponse uint16 = 0xB006
	OpLogoutDone           uint16 = 0x300A

	LogoutModeExit    byte = 1
	LogoutModeRestart byte = 2

	LogoutErrBattle   uint16 = 0x0801 // UIIT_MSG_LOGOUT_ERR_CANT_LOGOUT_IN_BATTLE_STATE
	LogoutErrTeleport uint16 = 0x0802 // UIIT_MSG_LOGOUT_ERR_CANT_LOGOUT_WHILE_TELEPORT_WORKING

	// ErrDuringLogout is UseByKind's refusal while the countdown runs.
	ErrDuringLogout uint16 = 0x186b
)

// logoutCloseGrace is how long the server waits after 0x300A for the client
// to close before it closes the connection itself (OURS).
var logoutCloseGrace = 3 * time.Second

// logoutTick is the countdown's step (tests shorten it).
var logoutTick = time.Second

// logoutJob is one session's countdown.
type logoutJob struct {
	sess        *gateway.Session
	characterID int64
	mode        byte
	left        int
	stop        chan struct{}
	tick, grace time.Duration
}

var logouts = struct {
	mu sync.Mutex
	m  map[uint64]*logoutJob // by session id
}{m: map[uint64]*logoutJob{}}

// EncodeLogoutStarted is 0xB005's {1, seconds, mode}.
func EncodeLogoutStarted(seconds int, mode byte) []byte {
	return []byte{1, byte(seconds), mode}
}

// encodeLogoutRefused is {2, u16 code}, Msg_SendTwoFieldReply's shape.
func encodeLogoutRefused(code uint16) []byte {
	b := []byte{2, 0, 0}
	binary.LittleEndian.PutUint16(b[1:], code)
	return b
}

// loggingOutSession is loggingOut by session.
func loggingOutSession(sess *gateway.Session) bool {
	if sess == nil {
		return false
	}
	logouts.mu.Lock()
	defer logouts.mu.Unlock()
	_, ok := logouts.m[sess.ID()]
	return ok
}

// stopLogout ends sess's countdown, if one runs; it reports whether one did.
func stopLogout(sess *gateway.Session) bool {
	logouts.mu.Lock()
	j, ok := logouts.m[sess.ID()]
	if ok {
		delete(logouts.m, sess.ID())
	}
	logouts.mu.Unlock()
	if ok {
		close(j.stop)
	}
	return ok
}

// LogoutHandler serves 0x7005 and 0x7006.
func LogoutHandler(hub *world.Hub) gateway.Handler {
	return func(ctx context.Context, sess *gateway.Session, p *proto.Packet) error {
		switch p.Opcode {
		case proto.OpLogoutRequest:
			handleLogoutRequest(sess, hub.For(sess), p.Data)
		case OpLogoutCancel:
			if stopLogout(sess) {
				sendTo(sess, OpLogoutCancelResponse, []byte{1})
				return nil
			}
			sendTo(sess, OpLogoutCancelResponse, encodeLogoutRefused(0))
		}
		return nil
	}
}

func handleLogoutRequest(sess *gateway.Session, hub *world.Hub, data []byte) {
	if len(data) < 1 || hub == nil {
		return
	}
	me, ok := hub.EntityBySession(sess.ID())
	if !ok {
		return
	}
	mode := data[0]
	if inBattle(me.CharacterID, time.Now()) {
		sendTo(sess, proto.OpLogoutResponse, encodeLogoutRefused(LogoutErrBattle))
		return
	}
	if scrollHolds(sess) {
		sendTo(sess, proto.OpLogoutResponse, encodeLogoutRefused(LogoutErrTeleport))
		return
	}
	// Round 940: a scoped rule refuses the countdown (scopedrules940.go):
	// {2, RuleErrScoped}, which the client words nothing for, and a line.
	// Only the countdown: the game's window still closes, and the character
	// leaves with the connection. A request while a count runs is left
	// unanswered below, as before.
	if !loggingOutSession(sess) && refuseScopedLogout(context.Background(), sess, me, mode) {
		sendTo(sess, proto.OpLogoutResponse, encodeLogoutRefused(RuleErrScoped))
		return
	}
	s := settings.Get()
	seconds := s.LogoutSeconds
	if haveTradeItem(context.Background(), me.CharacterID) {
		seconds = s.LogoutTradeSeconds
	}
	// FUN_0050ef70: the mover halts and an exchange is cancelled.
	j := &logoutJob{sess: sess, characterID: me.CharacterID, mode: mode, left: seconds, stop: make(chan struct{}),
		tick: logoutTick, grace: logoutCloseGrace}
	logouts.mu.Lock()
	if _, counting := logouts.m[sess.ID()]; counting {
		// MEASURED: a second request while the count runs has no answer and
		// leaves the count as it was.
		logouts.mu.Unlock()
		return
	}
	logouts.m[sess.ID()] = j
	logouts.mu.Unlock()
	haltForState(hub, me.CharacterID)
	exchangeEnd(me.CharacterID, ExchangeErrCancel)
	// The same cleanup as a warp's (s:0x50efe1 -> 0x4def00): a stall closes
	// 0x3c15 or is left, and the open market ends.
	stallEnd(me.CharacterID, StallErrHostLeft)
	endOpenMarketSearch(sess)
	sendTo(sess, proto.OpLogoutResponse, EncodeLogoutStarted(seconds, mode))
	slog.Info("logout: countdown", "character_id", me.CharacterID, "mode", mode, "seconds", seconds)
	go j.run()
}

// run is PeriodicUpdate's count: one off each tick, 0x300A below 1.
func (j *logoutJob) run() {
	t := time.NewTicker(j.tick)
	defer t.Stop()
	for {
		select {
		case <-j.stop:
			return
		case <-t.C:
			j.left--
			if j.left >= 1 {
				continue
			}
			logouts.mu.Lock()
			current := logouts.m[j.sess.ID()] == j
			if current {
				delete(logouts.m, j.sess.ID())
			}
			logouts.mu.Unlock()
			if !current {
				return
			}
			sendTo(j.sess, OpLogoutDone, nil)
			slog.Info("logout: done", "character_id", j.characterID, "mode", j.mode)
			sess := j.sess
			time.AfterFunc(j.grace, func() { _ = sess.Close() })
			return
		}
	}
}

// LogoutDisconnectHandler ends a countdown whose session went away.
func LogoutDisconnectHandler() func(sess *gateway.Session) {
	return func(sess *gateway.Session) { stopLogout(sess) }
}

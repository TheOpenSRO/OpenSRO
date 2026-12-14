// Package pvp holds open-world PvP's pure rules (round 897; the spec is
// docs/protocol/pvp.md): the Free PvP cape, the murder (PK) states and
// counters, and what a PK death and a PK kill cost. READ in SR_GameServer.exe
// unless a line says otherwise; the session package wires them to the wire.
package pvp

// The capes (pc+0x21ec): 0 none, then the five teams of the Free PvP Status
// window's rows. Yellow is hostile to every team, itself included.
const (
	CapeNone   byte = 0
	CapeRed    byte = 1
	CapeGray   byte = 2
	CapeBlue   byte = 3
	CapeWhite  byte = 4
	CapeYellow byte = 5
	CapeMax         = CapeYellow
)

// The cape request's refusals, 0xB516 {2, u16 code} (s:0x51ba30, s:0x51b7b0).
const (
	ErrCapeOn         uint16 = 0x8006 // UIIT_MGS_ERR_FRPVP_ON
	ErrCapeJob        uint16 = 0x8007 // UIIT_MGS_ERR_FRPVP_JOB_STATE
	ErrCapeOff        uint16 = 0x8008 // UIIT_MGS_ERR_FRPVP_OFF
	ErrCapeChangeTeam uint16 = 0x800a // UIIT_MGS_ERR_FRPVP_CHANGE_TEAM
)

// CapeChangeSeconds is the change's wait (AJStateChanger job 0xe, 10.0 at
// s:0xb45b44).
const CapeChangeSeconds = 10

// CapeRefusal is s:0x51ba30(cur, req): a refusal's code is chosen by the
// cape the player has and the one he asked for, not by the reason.
func CapeRefusal(cur, req byte) uint16 {
	if cur == CapeNone {
		if req != CapeNone {
			return ErrCapeOn
		}
	} else if req == CapeNone {
		return ErrCapeOff
	}
	return ErrCapeChangeTeam
}

// CapeEnemies is s:0x4eb320's cape test: both caped, and different teams or
// either yellow. The party exemption (param 0) is the caller's.
func CapeEnemies(a, b byte) bool {
	return a != CapeNone && b != CapeNone && (a != b || a == CapeYellow || b == CapeYellow)
}

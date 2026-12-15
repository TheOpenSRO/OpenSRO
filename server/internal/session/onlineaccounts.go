package session

import (
	"net"
	"strings"
	"sync"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/device"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
)

// OnlineAccounts is the server's table of logged-in accounts (round 788):
// one live session per account, with the address it came from. It is what
// GlobalManager's logged-in user table is to retail (READ, GlobalManager
// 0x401b70 -> 0x402220: a JID found there refuses the new login with error 1,
// 0xA102 [2,3]; the per-IP count behind MaxUserForNonePCBangIP is error 2,
// [2,8]). A session is entered when its login succeeds and leaves when it
// ends (LoginService.SessionEnded, from the gateway's OnDisconnect).
type OnlineAccounts struct {
	mu        sync.Mutex
	byAccount map[int64]onlineEntry
	bySession map[uint64]int64
}

type onlineEntry struct {
	sess *gateway.Session
	ip   string
	// device is the login's device id (round 905); zero for none.
	device device.ID
	// since is when the login was admitted (round 906).
	since time.Time
}

// admitResult is what a login's admission found.
type admitResult int

const (
	admitted admitResult = iota
	admitDuplicate
	admitIPLimit
	admitDeviceLimit
)

// admission is where a login comes from and the limits it meets: the
// address and the per-IP limit (0 none; an unknown address "" is never
// limited), the device and the per-device limit (round 905, OURS: 0 none;
// a login without a device is never limited).
type admission struct {
	ip           string
	maxPerIP     int
	device       device.ID
	maxPerDevice int
}

// NewOnlineAccounts returns an empty table.
func NewOnlineAccounts() *OnlineAccounts {
	return &OnlineAccounts{byAccount: map[int64]onlineEntry{}, bySession: map[uint64]int64{}}
}

// check reports whether accountID may come in as ad says now: not already
// online, fewer than ad.maxPerIP sessions from its address, fewer than
// ad.maxPerDevice from its device. The order is GlobalManager's (0x401b70:
// the duplicate first, then the IP count); the device count comes last
// (OURS).
func (o *OnlineAccounts) check(accountID int64, ad admission) admitResult {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.checkLocked(accountID, ad)
}

func (o *OnlineAccounts) checkLocked(accountID int64, ad admission) admitResult {
	if _, on := o.byAccount[accountID]; on {
		return admitDuplicate
	}
	if ad.maxPerIP > 0 && ad.ip != "" {
		n := 0
		for _, e := range o.byAccount {
			if e.ip == ad.ip {
				n++
			}
		}
		if n >= ad.maxPerIP {
			return admitIPLimit
		}
	}
	if ad.maxPerDevice > 0 && !ad.device.IsZero() {
		n := 0
		for _, e := range o.byAccount {
			if e.device == ad.device {
				n++
			}
		}
		if n >= ad.maxPerDevice {
			return admitDeviceLimit
		}
	}
	return admitted
}

// admit checks as check does and, when the account may come in, enters it
// with sess in the same step, so two logins of one account racing cannot
// both pass. A nil sess is checked and not entered (a decision-only test).
func (o *OnlineAccounts) admit(accountID int64, sess *gateway.Session, ad admission) admitResult {
	o.mu.Lock()
	defer o.mu.Unlock()
	if r := o.checkLocked(accountID, ad); r != admitted || sess == nil {
		return r
	}
	o.byAccount[accountID] = onlineEntry{sess: sess, ip: ad.ip, device: ad.device, since: time.Now()}
	o.bySession[sess.ID()] = accountID
	return admitted
}

// Claim enters accountID as online on sess unless it already is, for a
// front door that admits a login outside LoginService.Login (the retail
// listener's agent connection). It reports whether it did.
func (o *OnlineAccounts) Claim(accountID int64, sess *gateway.Session, remote net.Addr) bool {
	return o.admit(accountID, sess, admission{ip: ipOf(remote)}) == admitted
}

// Device is the device id accountID's login came with (round 905), if it is
// online and came with one.
func (o *OnlineAccounts) Device(accountID int64) (device.ID, bool) {
	if o == nil {
		return device.ID{}, false
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	e, ok := o.byAccount[accountID]
	return e.device, ok && !e.device.IsZero()
}

// OnDevice lists the accounts logged in with dev now, in no order.
func (o *OnlineAccounts) OnDevice(dev device.ID) []int64 {
	if o == nil || dev.IsZero() {
		return nil
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	var out []int64
	for id, e := range o.byAccount {
		if e.device == dev {
			out = append(out, id)
		}
	}
	return out
}

// Release takes sess's account off the table, if sess is the one holding
// it. Safe for a session that never logged in.
func (o *OnlineAccounts) Release(sess *gateway.Session) {
	if o == nil || sess == nil {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	id, ok := o.bySession[sess.ID()]
	if !ok {
		return
	}
	delete(o.bySession, sess.ID())
	if e, held := o.byAccount[id]; held && e.sess.ID() == sess.ID() {
		delete(o.byAccount, id)
	}
}

// Session returns accountID's live session, if it is online.
func (o *OnlineAccounts) Session(accountID int64) (*gateway.Session, bool) {
	if o == nil {
		return nil, false
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	e, ok := o.byAccount[accountID]
	return e.sess, ok
}

// Count is how many accounts are online.
func (o *OnlineAccounts) Count() int {
	if o == nil {
		return 0
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	return len(o.byAccount)
}

// ipOf is addr's host part, "" when there is none.
func ipOf(addr net.Addr) string {
	if addr == nil {
		return ""
	}
	if tcp, ok := addr.(*net.TCPAddr); ok {
		return tcp.IP.String()
	}
	host, _, err := net.SplitHostPort(addr.String())
	if err != nil {
		return addr.String()
	}
	return host
}

// Rebind holds accountID's login on sess (round 869 lane W2: a character
// moving between processes -- a remote session on the open world's host
// while it plays elsewhere, its new stream's session when it comes back).
// The address its per-IP count is kept under stays the login's, and so does
// its device (round 905).
func (o *OnlineAccounts) Rebind(accountID int64, sess *gateway.Session) {
	if o == nil || sess == nil {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	ip := ""
	var dev device.ID
	since := time.Now()
	if e, ok := o.byAccount[accountID]; ok {
		delete(o.bySession, e.sess.ID())
		ip = e.ip
		dev = e.device
		since = e.since
	}
	if ip == "" && !sess.Remote() {
		ip = ipOf(sess.RemoteAddr())
	}
	if dev.IsZero() {
		dev, _ = SessionDevice(sess)
	}
	o.byAccount[accountID] = onlineEntry{sess: sess, ip: ip, device: dev, since: since}
	o.bySession[sess.ID()] = accountID
}

// OnlineInfo is what the table knows of a logged-in account (round 906: the
// control API's player list).
type OnlineInfo struct {
	IP     string
	Device device.ID
	Since  time.Time
}

// Info is accountID's entry, if it is online.
func (o *OnlineAccounts) Info(accountID int64) (OnlineInfo, bool) {
	if o == nil {
		return OnlineInfo{}, false
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	e, ok := o.byAccount[accountID]
	return OnlineInfo{IP: e.ip, Device: e.device, Since: e.since}, ok
}

// DevicesWithPrefix lists the distinct device ids logged in now whose hex
// starts with prefix (lower case), in no order.
func (o *OnlineAccounts) DevicesWithPrefix(prefix string) []device.ID {
	if o == nil {
		return nil
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	seen := map[device.ID]bool{}
	var out []device.ID
	for _, e := range o.byAccount {
		if !e.device.IsZero() && !seen[e.device] && strings.HasPrefix(e.device.Hex(), prefix) {
			seen[e.device] = true
			out = append(out, e.device)
		}
	}
	return out
}

// ReleaseRemote frees accountID when a remote session holds it (its
// character logged out on another process).
func (o *OnlineAccounts) ReleaseRemote(accountID int64) {
	if o == nil {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if e, ok := o.byAccount[accountID]; ok && e.sess.Remote() {
		delete(o.bySession, e.sess.ID())
		delete(o.byAccount, accountID)
	}
}

// ReleaseHost frees every account a remote session of host holds (the host
// died: its characters' logins end unless a recovery claims them again).
func (o *OnlineAccounts) ReleaseHost(remoteOf func(*gateway.Session) (string, bool), host string) int {
	if o == nil {
		return 0
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	n := 0
	for acc, e := range o.byAccount {
		if h, ok := remoteOf(e.sess); ok && h == host {
			delete(o.bySession, e.sess.ID())
			delete(o.byAccount, acc)
			n++
		}
	}
	return n
}

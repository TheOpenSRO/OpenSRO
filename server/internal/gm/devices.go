package gm

// The device commands (round 905, OURS: the original has no device
// identity): /device shows an online character's device, /devban bans it,
// /devunban lifts a ban, /devbans lists them. See docs/DEBUG_TOOLS.md and
// docs/protocol/device_id.md.

import (
	"context"
	"fmt"
	"strings"

	"github.com/TheOpenSRO/OpenSRO/server/internal/device"
	"github.com/TheOpenSRO/OpenSRO/server/internal/events"
)

// DeviceControl is the console's view of the devices logged in (the session
// layer's).
type DeviceControl interface {
	// CharacterDevice finds the in-world character named name (exactly, then
	// without case): its name as the world holds it, its account, and its
	// login's device id (zero: its client sent none).
	CharacterDevice(name string) (charName string, accountID int64, dev device.ID, ok bool)
	// DeviceAccounts lists the accounts logged in with dev now.
	DeviceAccounts(dev device.ID) []int64
}

const (
	// defaultDeviceBanReason is a /devban's reason when the GM gives none;
	// the session layer's DefaultDeviceBanReason is the same words.
	defaultDeviceBanReason = "This PC is blocked by a game master."
	// minDeviceTag is the shortest tag /devunban takes: 8 hex characters.
	minDeviceTag = 8
	// maxDevBans is how many bans /devbans lists, newest first.
	maxDevBans = 10
)

// onlineDevice finds name's character and device for a device command.
func (d *Deps) onlineDevice(name string) (string, int64, device.ID, string) {
	if d.Devices == nil {
		return "", 0, device.ID{}, "no device control"
	}
	charName, acc, dev, ok := d.Devices.CharacterDevice(name)
	if !ok {
		return "", 0, device.ID{}, "no character named " + name + " is in the world"
	}
	if dev.IsZero() {
		return "", 0, device.ID{}, charName + "'s client sent no device id (an older client): nothing to go by; /block its account instead"
	}
	return charName, acc, dev, ""
}

func banUntil(b device.Ban) string {
	if b.Infinite() {
		return "forever"
	}
	return "until " + whenText(b.EndAt)
}

// deviceInfo shows an online character's device: its tag, the accounts
// logged in with it, and whether it is banned.
func (d *Deps) deviceInfo(ctx context.Context, args []string) Result {
	if len(args) != 1 {
		return refuse("usage: /device <character>")
	}
	charName, _, dev, errText := d.onlineDevice(args[0])
	if errText != "" {
		return refuse(errText)
	}
	text := fmt.Sprintf("%s: device %s, %d account(s) logged in with it", charName, dev.Tag(), len(d.Devices.DeviceAccounts(dev)))
	if d.DeviceBans != nil {
		if b, banned, err := d.DeviceBans.ActiveBan(ctx, dev, d.now()); err == nil && banned {
			text += fmt.Sprintf(", BANNED %s (#%d)", banUntil(b), b.Serial)
		}
	}
	return Result{Text: text}
}

// devBan bans an online character's device for a while or for good, and ends
// every connection logged in with it. Refused for a GM's account (as /block
// is), for a client that sent no device id, and for a device already banned.
func (d *Deps) devBan(ctx context.Context, actor Actor, line string, args []string) Result {
	const usage = "usage: /devban <character> <30m|12h|7d|forever> [reason...]"
	if len(args) < 2 {
		return refuse(usage)
	}
	dur, infinite, ok := parseBlockDuration(args[1])
	if !ok {
		return refuse(usage + fmt.Sprintf(" (a number of m, h or d up to %dd, or forever)", maxBlockDays))
	}
	if d.DeviceBans == nil {
		return refuse("no device ban list")
	}
	charName, accID, dev, errText := d.onlineDevice(args[0])
	if errText != "" {
		return refuse(errText)
	}
	res, _ := d.DeviceBan(ctx, consoleExecutor(actor, "devban"), dev, charName, accID, lengthOf(dur, infinite), restAfter(line, 3))
	return res
}

// DeviceBan is /devban's rule, the console's and the control API's (round
// 906): ban dev from now for l, then end every connection logged in with it.
// charName and accID are the character the ban is taken from and its
// account, when there is one ("" and 0 otherwise). Refused for a device a GM
// account is logged in from and for one already banned.
func (d *Deps) DeviceBan(ctx context.Context, ex Executor, dev device.ID, charName string, accID int64, l Length, reason string) (Result, device.Ban) {
	if d.DeviceBans == nil {
		return refuse("no device ban list"), device.Ban{}
	}
	if dev.IsZero() {
		return refuse("no device id"), device.Ban{}
	}
	if err := LengthOK(l); err != nil {
		return refuse(err.Error()), device.Ban{}
	}
	from := charName
	if from == "" {
		from = "device " + dev.Tag()
	}
	var online []int64
	if d.Devices != nil {
		online = d.Devices.DeviceAccounts(dev)
	}
	if d.IsGMAccount != nil && d.AccountLookup != nil {
		// The character's account and every other logged in from the PC: a
		// GM's own PC is never banned (it would shut the GM out too).
		ids := online
		if accID != 0 {
			ids = append([]int64{accID}, online...)
		}
		for _, id := range ids {
			if acc, err := d.AccountLookup.AccountByID(ctx, id); err == nil && d.IsGMAccount(acc.Username) {
				if id == accID {
					return refuse(charName + " is on a GM account: a GM cannot ban a GM's device"), device.Ban{}
				}
				return refuse("a GM account (" + acc.Username + ") is logged in from " + from + "'s PC: a GM cannot ban a GM's device"), device.Ban{}
			}
		}
	}
	now := d.now()
	if b, banned, err := d.DeviceBans.ActiveBan(ctx, dev, now); err != nil {
		return refuse("could not read the device ban list: " + err.Error()), device.Ban{}
	} else if banned {
		return refuse(fmt.Sprintf("device %s is already banned %s (#%d); /devunban it first", dev.Tag(), banUntil(b), b.Serial)), device.Ban{}
	}
	reason = cutGuide(strings.TrimSpace(reason))
	if reason == "" {
		reason = defaultDeviceBanReason
	}
	b := device.Ban{ID: dev, Reason: reason, Executor: ex.Name, Character: charName, BeginAt: now, EndAt: endOf(now, l)}
	b, err := d.DeviceBans.AddBan(ctx, b)
	if err != nil {
		return refuse("could not store the ban: " + err.Error()), device.Ban{}
	}
	// Round 908: the feed's event, the device as its tag only.
	ev := events.Event{Kind: events.KindBanned, Code: "device", Device: dev.Tag(), Character: charName, AccountID: accID,
		Reason: reason, By: ex.by(), Serial: b.Serial}
	ev.SetEnd(b.EndAt)
	events.Publish(ev)
	ended := 0
	if d.Sessions != nil && d.Devices != nil {
		for _, id := range d.Devices.DeviceAccounts(dev) {
			if d.Sessions.KickAccount(id, events.Cause{Code: events.KickDeviceBan, By: ex.by(), Reason: reason}) {
				ended++
			}
		}
	}
	shown := charName
	if shown == "" {
		shown = "-"
	}
	return Result{Text: fmt.Sprintf("banned device %s (character %s) %s (#%d, %d connection(s) ended): %s",
		dev.Tag(), shown, banUntil(b), b.Serial, ended, reason)}, b
}

// devUnban lifts the bans of the devices a tag (8 or more hex characters of
// the id) or the character a ban was taken from names. A tag that matches
// more than one banned device is refused.
func (d *Deps) devUnban(ctx context.Context, actor Actor, args []string) Result {
	if len(args) != 1 {
		return refuse("usage: /devunban <device tag|character>")
	}
	return d.DeviceUnban(ctx, consoleExecutor(actor, "devunban"), args[0])
}

// DeviceUnban is /devunban's rule, the console's and the control API's
// (round 906): match is a tag of 8 or more hex characters or the character
// a ban was taken from. ex is who, for the event feed (round 908).
func (d *Deps) DeviceUnban(ctx context.Context, ex Executor, name string) Result {
	if d.DeviceBans == nil {
		return refuse("no device ban list")
	}
	now := d.now()
	bans, err := d.DeviceBans.ActiveBans(ctx, now)
	if err != nil {
		return refuse("could not read the device ban list: " + err.Error())
	}
	want := strings.ToLower(name)
	byTag := len(want) >= minDeviceTag && strings.Trim(want, "0123456789abcdef") == ""
	seen := map[device.ID]bool{}
	var ids []device.ID
	for _, b := range bans {
		match := strings.EqualFold(b.Character, name) || (byTag && strings.HasPrefix(b.ID.Hex(), want))
		if match && !seen[b.ID] {
			seen[b.ID] = true
			ids = append(ids, b.ID)
		}
	}
	switch {
	case len(ids) == 0:
		return refuse("no banned device matches " + name + " (a tag of 8 or more hex characters, or the character a ban was taken from; /devbans lists them)")
	case len(ids) > 1 && byTag:
		return refuse(fmt.Sprintf("%d banned devices start with %s: give more of the tag", len(ids), want))
	}
	var tags []string
	n := 0
	for _, id := range ids {
		k, err := d.DeviceBans.EndBans(ctx, id, now)
		if err != nil {
			return refuse("could not lift the ban: " + err.Error())
		}
		n += k
		tags = append(tags, id.Tag())
		if k > 0 {
			events.Publish(events.Event{Kind: events.KindUnbanned, Code: "device", Device: id.Tag(), By: ex.by()})
		}
	}
	return Result{Text: fmt.Sprintf("unbanned device %s (%d ban(s) ended)", strings.Join(tags, ", "), n)}
}

// devBans lists the device bans that hold, newest first.
func (d *Deps) devBans(ctx context.Context) Result {
	if d.DeviceBans == nil {
		return refuse("no device ban list")
	}
	bans, err := d.DeviceBans.ActiveBans(ctx, d.now())
	if err != nil {
		return refuse("could not read the device ban list: " + err.Error())
	}
	if len(bans) == 0 {
		return Result{Text: "no device is banned"}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%d banned device(s)", len(bans))
	if len(bans) > maxDevBans {
		fmt.Fprintf(&b, ", the newest %d", maxDevBans)
		bans = bans[:maxDevBans]
	}
	for _, x := range bans {
		from := x.Character
		if from == "" {
			from = "-"
		}
		fmt.Fprintf(&b, "; #%d %s (%s) %s, since %s, by %s: %s", x.Serial, x.ID.Tag(), from, banUntil(x), whenText(x.BeginAt), x.Executor, x.Reason)
	}
	return Result{Text: b.String()}
}

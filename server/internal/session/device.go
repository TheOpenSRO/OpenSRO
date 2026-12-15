package session

import (
	"context"
	"errors"
	"log/slog"

	"github.com/TheOpenSRO/OpenSRO/server/internal/device"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
)

// OpDeviceHello is the client's device id (round 905, OURS;
// docs/protocol/device_id.md): client -> server, sent on the connection that
// logs in, just before the 0x6102 (or the old 0x0001). Payload: u8 version
// (1), then the 32-byte id (device.EncodeHello). The server sends nothing
// back: a server that predates it ignores it as any handler chain ignores an
// opcode nobody handles, and the login that follows is answered as before.
const OpDeviceHello uint16 = 0x000B

// deviceIDKey is the gateway.Session value the hello's id is kept under.
const deviceIDKey = "session.device_id"

// SessionDevice is the device id sess's client sent, if it sent one.
func SessionDevice(sess *gateway.Session) (device.ID, bool) {
	if sess == nil {
		return device.ID{}, false
	}
	v, ok := sess.Get(deviceIDKey)
	if !ok {
		return device.ID{}, false
	}
	id, ok := v.(device.ID)
	return id, ok && !id.IsZero()
}

// DeviceHelloHandler keeps a hello's id on its session for the login that
// follows (LoginService.Login reads it). The id is fixed once the session is
// logged in: a hello after that is ignored. One that cannot be read (another
// version, a wrong length, the zero id) leaves the session as it was, and
// its login is that of a client without one (the "unknown device").
func DeviceHelloHandler(logger *slog.Logger) gateway.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return func(ctx context.Context, sess *gateway.Session, p *proto.Packet) error {
		if p.Opcode != OpDeviceHello {
			return nil
		}
		if _, authed := AuthenticatedAccountID(sess); authed {
			return nil
		}
		id, err := device.DecodeHello(p.Data)
		if err != nil {
			lvl := slog.LevelWarn
			if errors.Is(err, device.ErrVersion) {
				lvl = slog.LevelDebug // a newer client: not a fault
			}
			logger.Log(ctx, lvl, "device hello ignored", "addr", sess.RemoteAddr(), "err", err)
			return nil
		}
		sess.Set(deviceIDKey, id)
		return nil
	}
}

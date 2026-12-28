package gateway

import (
	"bytes"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/metrics"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
)

// Round 1271: a write counts as one packet's only when it holds exactly one.
func TestOnePacket(t *testing.T) {
	frame := func(op uint16, n int) []byte {
		var b bytes.Buffer
		if err := proto.Write(&b, &proto.Packet{Opcode: op, Data: make([]byte, n)}, nil, nil); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}
	for _, n := range []int{0, 1, 300, 30000} {
		if op, solo := onePacket(frame(0xB021, n)); !solo || op != 0xB021 {
			t.Errorf("one packet of %d bytes: %#x, %v", n, op, solo)
		}
	}
	if _, solo := onePacket(append(frame(0xB021, 5), frame(0xB021, 5)...)); solo {
		t.Error("two packets were taken for one")
	}
	if _, solo := onePacket(nil); solo {
		t.Error("nothing was taken for a packet")
	}
	before := metrics.Value("gateway_solo_writes_total", "opcode", metrics.OpcodeLabel(0xB021))
	metrics.SoloWrite(0xB021)
	if got := metrics.Value("gateway_solo_writes_total", "opcode", metrics.OpcodeLabel(0xB021)); got != before+1 {
		t.Errorf("counted %v, want %v", got, before+1)
	}
}

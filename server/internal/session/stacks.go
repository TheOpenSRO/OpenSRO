package session

import (
	"context"
	"encoding/binary"

	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
)

type StackCatalogue interface {
	ListAll(context.Context) ([]*refdata.Item, error)
}
type stackSnapshot struct {
	policy  settings.StackSizes
	packets []*proto.Packet
}

// OURS. Share one immutable snapshot across players. Send resolved values
// so the client doesn't need a second classifier or a matching archive cap.
// Each part fits even the 4 KiB transport. Missing IDs do not stack.
func stackPackets(items []*refdata.Item) []*proto.Packet {
	const perPart = 640
	var entries []byte
	for _, it := range items {
		if it == nil || it.ID <= 0 || it.ID > 0xffffffff || it.MaxStack <= 1 {
			continue
		}
		entries = binary.LittleEndian.AppendUint32(entries, uint32(it.ID))
		entries = binary.LittleEndian.AppendUint16(entries, uint16(min(it.MaxStack, 65535)))
	}
	const stride = perPart * 6
	n := max(1, (len(entries)+stride-1)/stride)
	out := make([]*proto.Packet, n)
	for i := range out {
		data := binary.LittleEndian.AppendUint16(nil, uint16(i))
		data = binary.LittleEndian.AppendUint16(data, uint16(n))
		data = append(data, entries[i*stride:min(len(entries), (i+1)*stride)]...)
		out[i] = &proto.Packet{Opcode: 0x38f1, Data: data}
	}
	return out
}

package session

import (
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/grounditem"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Round 1008: a zone that holds more ground items than one frame carries
// (the whole world under -full-map, with a crowd hunting) answers
// OpGroundItemList with the nearest that fit, not with a payload the frame
// writer refuses -- which closed the asking session.
func TestGroundItemListFitsOneFrameNearestFirst(t *testing.T) {
	now := time.Now()
	viewer := world.Entity{CharacterID: 7}
	viewer.Pos.X, viewer.Pos.Z = 1000, 1000
	var items []grounditem.Item
	for i := 0; i < 6000; i++ {
		// Item i lies i units east of the viewer; the ids run the other way,
		// so the nearest are not simply the first of the id order.
		items = append(items, grounditem.Item{ID: int64(6000 - i), Zone: "z", ItemID: 1, Quantity: 1, Gold: i%2 == 0,
			X: float32(1000 + i), Z: 1000, DroppedAt: now, ExpiresAt: now.Add(time.Minute)})
	}
	for i, j := 0, len(items)-1; i < j; i, j = i+1, j-1 { // the hub hands them out in id order
		items[i], items[j] = items[j], items[i]
	}
	res := groundItemListFor(items, viewer, now)
	data := res.Encode()
	if len(data) > proto.MaxPayload {
		t.Fatalf("the answer is %d bytes, a frame holds %d", len(data), proto.MaxPayload)
	}
	if len(res.Items) == 0 || len(res.Items) >= len(items) {
		t.Fatalf("%d of %d items kept", len(res.Items), len(items))
	}
	// Exactly the nearest ones: the item k units away has id 6000-k, so the
	// kept ids are the highest, and they are still in id order.
	lowest := int64(6000 - len(res.Items) + 1)
	for i, s := range res.Items {
		if s.ID != lowest+int64(i) {
			t.Fatalf("kept item %d has id %d, want %d (the %d nearest, in id order)", i, s.ID, lowest+int64(i), len(res.Items))
		}
	}
	if back, err := DecodeGroundItemListResult(data); err != nil || len(back.Items) != len(res.Items) {
		t.Fatalf("the answer does not decode: %v", err)
	}
	// A list that fits is whole and untouched.
	few := groundItemListFor(items[:50], viewer, now)
	if len(few.Items) != 50 || few.Items[0].ID != items[0].ID || few.Items[49].ID != items[49].ID {
		t.Fatalf("a short list was changed: %d items", len(few.Items))
	}
}

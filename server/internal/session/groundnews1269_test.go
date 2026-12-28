package session

import (
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/metrics"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Round 1269: every message about an item on the ground is counted once, by
// why it was sent, and the writes that carried them are counted too.
func TestGroundNewsIsCountedByWhy(t *testing.T) {
	every := groundSampleEvery
	groundSampleEvery = 1
	defer func() { groundSampleEvery = every }()
	sampled := [2]float64{metrics.Value("ground_view_sample_total", "back", "yes"),
		metrics.Value("ground_view_sample_total", "back", "no")}
	r, ground, v := newGroundRig(t, true)
	c := r.join(t, 1, 0, 0)
	v.reconcile()
	sess := r.session(1)
	whys := []string{"dropped", "view_in", "view_out", "picked", "expired", "unseen", "released"}
	before := map[string]float64{}
	step := func(what string, want map[string]float64) {
		t.Helper()
		c.quiet(t, 150*time.Millisecond)
		for _, w := range whys {
			now := metrics.Value("ground_news_total", "why", w)
			if got := now - before[w]; got != want[w] {
				t.Errorf("%s: %s counted %v times, want %v", what, w, got, want[w])
			}
			before[w] = now
		}
	}
	for _, w := range whys {
		before[w] = metrics.Value("ground_news_total", "why", w)
	}
	wrote := metrics.Value("gateway_writes_total")

	near, west := dropForTest(ground, 0, 0, 0), dropForTest(ground, cellX(-1), 0, 0)
	broadcastGroundSpawn(r.hub, near.Zone, snapshotOf(near, time.Now()))
	broadcastGroundSpawn(r.hub, west.Zone, snapshotOf(west, time.Now()))
	step("two drops", map[string]float64{"dropped": 2})

	ground.Remove(near.ID)
	broadcastGroundRemoval(r.hub, near, 2)
	step("picked", map[string]float64{"picked": 1})

	hidden := dropForTest(ground, 0, 0, 0)
	ground.Remove(hidden.ID)
	broadcastGroundRemoval(r.hub, hidden, 2)
	step("picked before it was shown", map[string]float64{"unseen": 1})

	east := dropForTest(ground, cellX(2), 50, 0)
	r.hub.Relocate(sess, world.Position{X: cellX(1) - 150, Z: 0}, world.MoveRelocate, 0)
	v.reconcile()
	step("one cell east", map[string]float64{"view_in": 1, "view_out": 1})

	stays := dropForTest(ground, cellX(-1), 0, 0) // out of sight, never shown
	r.hub.Relocate(sess, world.Position{X: 0, Z: 0}, world.MoveRelocate, 0)
	v.reconcile()
	step("back again", map[string]float64{"view_in": 2, "view_out": 1})
	r.hub.Relocate(sess, world.Position{X: cellX(1) - 150, Z: 0}, world.MoveRelocate, 0)
	v.reconcile()
	step("and east again", map[string]float64{"view_in": 1, "view_out": 2})
	if yes, no := metrics.Value("ground_view_sample_total", "back", "yes")-sampled[0],
		metrics.Value("ground_view_sample_total", "back", "no")-sampled[1]; yes != 2 || no != 2 {
		t.Errorf("sampled %v items back and %v new, want 2 and 2", yes, no)
	}
	ground.Remove(stays.ID)

	cell := combat.CellOf(east.Zone, float64(east.X), float64(east.Z))
	sendGroundNews(r.hub, v, cell, sess, &proto.Packet{Opcode: OpGroundItemOwnerReleased, Data: make([]byte, 8)}, east.ID)
	sendGroundNews(r.hub, v, cell, sess, &proto.Packet{Opcode: OpGroundItemRemoved,
		Data: (&GroundItemRemoved{ID: east.ID, Reason: GroundItemRemovedExpired}).Encode()}, east.ID)
	step("released, then expired", map[string]float64{"released": 1, "expired": 1})

	if metrics.Value("gateway_writes_total") <= wrote {
		t.Error("no write was counted")
	}
}

// The sample's record forgets what is older than ten seconds before it
// forgets anything newer, and only one session in 16 keeps one.
func TestGroundSampleKeepsTheNewest(t *testing.T) {
	var w groundWire
	start := time.Now()
	w.countLeft(1, 1, start)
	if w.left != nil {
		t.Fatal("a session that is not sampled keeps a record")
	}
	for i := range int64(groundLeftMax) {
		at := start
		if i >= 1000 {
			at = start.Add(9 * time.Second)
		}
		w.countLeft(16, i, at)
	}
	w.countLeft(16, 5000, start.Add(11*time.Second))
	if len(w.left) != groundLeftMax-1000+1 {
		t.Errorf("%d items kept, want the %d newest", len(w.left), groundLeftMax-1000+1)
	}
}

package retailsrv

import (
	"sync/atomic"
	"testing"
)

// Round 936: the list names the live server name at each 0xA101 when
// ShardNameNow is set; an empty answer keeps the configured name.
func TestGatewayListsTheLiveName936(t *testing.T) {
	var name atomic.Value
	name.Store("Test Shard")
	harnessShardNameNow = func() string { return name.Load().(string) }
	t.Cleanup(func() { harnessShardNameNow = nil })
	h := newHarness(t)
	if _, l := h.gatewayReady(); l.Shards[0].Name != "Test Shard" || l.Farms[0].Name != "Test Shard" {
		t.Fatalf("list %+v", l)
	}
	name.Store("Renamed Shard")
	if _, l := h.gatewayReady(); l.Shards[0].Name != "Renamed Shard" || l.Farms[0].Name != "Renamed Shard" {
		t.Fatalf("after the change %+v", l)
	}
	name.Store("")
	if _, l := h.gatewayReady(); l.Shards[0].Name != "OpenSRO" {
		t.Fatalf("empty %+v", l)
	}
}

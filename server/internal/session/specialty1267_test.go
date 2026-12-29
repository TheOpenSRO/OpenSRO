package session

import (
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/timedjob"
)

func TestSpecialTradeTimedJob1267(t *testing.T) {
	ctx, now := context.Background(), time.Unix(1_700_000_000, 0)
	if tradeErrTimedJob != 0x18d1 {
		t.Fatalf("tradeErrTimedJob %#x, want 0x18d1", tradeErrTimedJob)
	}
	store := timedjob.NewMemStore()
	if specialTradeTimedJobActive(ctx, nil, 7, now) {
		t.Error("nil store: an active job")
	}
	if specialTradeTimedJobActive(ctx, store, 7, now) {
		t.Error("no job: active")
	}
	for _, j := range []timedjob.Job{
		{CharID: 7, Type: 7, Ref: 1, Start: now, End: now.Add(10 * time.Minute)},
		{CharID: 7, Type: 7, Ref: 0, Start: now, End: now.Add(time.Hour)},
	} {
		if err := store.Put(ctx, j); err != nil {
			t.Fatal(err)
		}
	}
	if !specialTradeTimedJobActive(ctx, store, 7, now) {
		t.Error("job 1 running: not active")
	}
	if specialTradeTimedJobActive(ctx, store, 7, now.Add(11*time.Minute)) {
		t.Error("job 1 expired: active")
	}
	if specialTradeTimedJobActive(ctx, store, 8, now) {
		t.Error("another character's job: active")
	}
	// The purchase mark (job 0), then its exchange for the ten-minute job
	// (job 1) when the store is opened again.
	markSpecialTradeBought(ctx, store, 9, now)
	if ok0, _ := hasSpecialTradeJob(ctx, store, 9, 0, now); !ok0 {
		t.Fatal("the purchase mark was not written")
	}
	startSpecialTradeJob(ctx, nil, store, 9, now)
	if ok0, _ := hasSpecialTradeJob(ctx, store, 9, 0, now); ok0 {
		t.Error("the purchase mark survived the opening")
	}
	jobs, _ := store.List(ctx, 9)
	if len(jobs) != 1 || jobs[0].Ref != 1 || !jobs[0].End.Equal(now.Add(10*time.Minute)) {
		t.Errorf("after the opening: %+v", jobs)
	}
}

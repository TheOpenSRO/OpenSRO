package session

import (
	"bytes"
	"context"
	"encoding/binary"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
)

// Aria's guild holds fortress 1, whose blacksmith makes item 70 and whose
// trainer the scroll 71.
func TestFortressForge1063(t *testing.T) {
	f := startFortress1055(t)
	ctx := context.Background()
	smith, trainer := npcAt(9, 100, 0, npcspawn.FromNest), npcAt(10, 100, 0, npcspawn.FromNest)
	smith.Code, smith.Flags, smith.Interact = "NPC_T_SMITH", npcspawn.FlagInteractions, []byte{siege.SmithInteraction}
	trainer.Code, trainer.Flags, trainer.Interact = "NPC_T_TRAINER", npcspawn.FlagInteractions, []byte{siege.TrainerInteraction}
	installNPCsForTest(t, smith, trainer)
	items := refdata.NewMemStore()
	if err := items.ImportItems(ctx, []refdata.Item{
		{ID: 70, MaxStack: 5, TypeID1: 3, TypeID2: 3, TypeID3: 1, TypeID4: 10},
		{ID: 71, MaxStack: 5, TypeID1: 3, TypeID2: 3, TypeID3: 3, TypeID4: 2},
	}); err != nil {
		t.Fatal(err)
	}
	bag := inventory.NewMemStore(items)
	rt := fortressRT.Load()
	rt.bag, rt.items = bag, items
	fortressStanding.Store(&fortressField{hub: f.hub, monsters: combat.NewHub(), battles: map[int64]*siege.Battle{},
		forge: []gameworld.FortressMade{{Fortress: 1, Item: 70, Gold: 100, GP: 2, Minutes: 1}, {Fortress: 1, Item: 71, Gold: 10, GP: 1, Minutes: 2}, {Fortress: 3, Item: 72, Gold: 1}}})
	at := time.Unix(1_000_000, 0)
	oldNow, oldTimes := fortressNow, fortressTimes.Load()
	fortressNow = func() time.Time { return at }
	fortressTimes.Store(nil)
	t.Cleanup(func() { fortressStanding.Store(nil); fortressNow = oldNow; fortressTimes.Store(oldTimes) })

	arg := func(item uint32, count uint16) []byte {
		return binary.LittleEndian.AppendUint16(binary.LittleEndian.AppendUint32(nil, item), count)
	}
	want := func(what string, npc uint32, cmd byte, body, answer []byte) {
		t.Helper()
		if got := f.ask(t, f.connA, f.rA, npc, cmd, 1, body...); !bytes.Equal(got, answer) {
			t.Errorf("%s: % x, want % x", what, got, answer)
		}
	}
	refused := func(what string, npc uint32, cmd byte, body []byte, code uint16) {
		t.Helper()
		want(what, npc, cmd, body, siege.EncodeRefusal(cmd, code))
	}
	const order, collect, cancel, info = siege.CmdForgeOrder, siege.CmdForgeCollect, siege.CmdForgeCancel, siege.CmdForgeInfo
	gold := func() int64 { c, _ := f.chars.GetByID(ctx, f.aria); return c.Gold }
	g := guildOfCharacter(ctx, f.aria)
	if err := f.chars.AddGold(ctx, f.aria, 700-gold()); err != nil {
		t.Fatal(err)
	}

	if got := f.ask(t, f.connB, f.rB, smith.UID, order, 1, arg(70, 1)...); !bytes.Equal(got, siege.EncodeRefusal(order, siege.ErrNotOwner)) {
		t.Errorf("a stranger: % x", got)
	}
	want("nothing yet", smith.UID, info, nil, siege.EncodeForgeInfo(siege.Order{Fortress: 1}, at))
	refused("the trainer's scroll", smith.UID, order, arg(71, 1), siege.ErrNotFound)
	refused("another fortress's", smith.UID, order, arg(72, 1), siege.ErrNotFound)
	refused("the trainer's command", smith.UID, order+siege.CmdTrainer, arg(71, 1), siege.ErrNotFound)
	refused("too many", smith.UID, order, arg(70, 21), siege.ErrForgeCount)
	refused("none", smith.UID, order, arg(70, 0), siege.ErrFailed)
	refused("too little gold", smith.UID, order, arg(70, 8), siege.ErrNotEnoughMoney)
	refused("too little GP", smith.UID, order, arg(70, 7), siege.ErrNotEnoughGP)
	if err := guildOps.Load().guilds.AddPoints(ctx, g.ID, f.aria, 20); err != nil {
		t.Fatal(err)
	}
	refused("nothing to collect", smith.UID, collect, arg(70, 1), siege.ErrForgeEmpty)
	made := siege.Order{Fortress: 1, Item: 70, Count: 6, Ready: at.Add(6 * time.Minute)}
	want("the order", smith.UID, order, arg(70, 6), siege.EncodeForgeOrdered(made, at))
	if g := guildOfCharacter(ctx, f.aria); gold() != 100 || g.GatheredSP != 8 {
		t.Errorf("after the order: gold %d, GP %d", gold(), g.GatheredSP)
	}
	refused("busy", smith.UID, order, arg(70, 1), siege.ErrForgeBusy)
	scroll := siege.Order{Fortress: 1, Trainer: true, Item: 71, Count: 1, Ready: at.Add(2 * time.Minute)}
	want("the trainer's own order", trainer.UID, order+siege.CmdTrainer, arg(71, 1), siege.EncodeForgeOrdered(scroll, at))

	at = at.Add(6*time.Minute - time.Second)
	refused("early", smith.UID, collect, arg(70, 1), siege.ErrForgeNotReady)
	at = at.Add(time.Second)
	want("ready", smith.UID, info, nil, siege.EncodeForgeInfo(made, at))
	refused("another item", smith.UID, collect, arg(71, 1), siege.ErrNotFound)
	refused("more than a stack", smith.UID, collect, arg(70, 6), siege.ErrForgeTooMany)
	want("a stack", smith.UID, collect, arg(70, 5), siege.EncodeForgeCollected(made, 5))
	if n := bagCount1063(t, bag, f.aria, 70); n != 5 {
		t.Errorf("in the bag: %d", n)
	}
	for i := range int64(inventory.SlotsPerCharacter) {
		if bag.AddItem(ctx, f.aria, 1000+i, 1) != nil {
			break
		}
	}
	refused("a full bag", smith.UID, collect, arg(70, 1), siege.ErrForgeNoRoom)
	if o, _ := f.store.Order(ctx, 1, false); o.Count != 1 {
		t.Errorf("left after the full bag: %+v", o)
	}
	want("cancelled", smith.UID, cancel, arg(70, 0)[:4], siege.EncodeForgeCancelled(made))
	refused("cancelled twice", smith.UID, cancel, arg(70, 0)[:4], siege.ErrForgeEmpty)
	if gold() != 90 {
		t.Errorf("a cancelled order is not paid back: gold %d", gold())
	}
}

func bagCount1063(t *testing.T, bag inventory.Store, id, item int64) (n int) {
	t.Helper()
	slots, err := bag.List(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range slots {
		if s.ItemID == item {
			n += s.Quantity
		}
	}
	return n
}

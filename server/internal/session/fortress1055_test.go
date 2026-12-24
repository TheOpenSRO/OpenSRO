package session

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"net"
	"strings"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/guild"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
	"github.com/TheOpenSRO/OpenSRO/server/internal/teleport"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Round 1055: the fortress manager's commands and the gate tax (fortress.go).

const fortressGold = 1000

type fortress1055 struct {
	*deadWorldFixture
	store *siege.MemStore
	npc   uint32
}

// startFortress1055 has Aria the master of the guild holding fortress 1, and
// Bram without a guild.
func startFortress1055(t *testing.T) *fortress1055 {
	t.Helper()
	ctx := context.Background()
	guilds := guild.NewMemStore()
	keeper := npcAt(9, 100, 0, npcspawn.FromNest)
	keeper.Code = "NPC_T_MANAGER"
	keeper.Flags, keeper.Interact = npcspawn.FlagInteractions, []byte{siege.ManagerInteraction}
	installNPCsForTest(t, keeper)
	store := siege.NewMemStore()
	f := startDeadWorldFixtureWith(t, func(chars character.Store, hub *world.Hub) gateway.Handler {
		h := gateway.Chain(testGuildHandler(t, chars, guilds, hub), FortressHandler(store, chars, hub))
		fortressRT.Store(nil) // the fixture's logins expect no list
		return h
	})
	fortressRT.Store(&fortressRuntime{store: store, chars: f.chars, hub: f.hub})
	SetClusterOpenHub(f.hub)
	t.Cleanup(func() { SetClusterOpenHub(nil); fortressRT.Store(nil) })
	ea, _ := f.hub.FindByName("Aria")
	if ea.Zone != "jangan" {
		t.Skipf("the test NPC stands in the jangan frame; the world put Aria in %q", ea.Zone)
	}
	eb, _ := f.hub.FindByName("Bram")
	f.hub.Relocate(ea.Session, world.Position{X: 50, Z: 0}, world.MoveRelocate, 0)
	f.hub.Relocate(eb.Session, world.Position{X: 55, Z: 0}, world.MoveRelocate, 0)
	g, err := guilds.Create(ctx, "Holders", f.aria, "Aria")
	if err != nil {
		t.Fatal(err)
	}
	*store = *siege.NewMemStore(siege.Fortress{ID: 1, GuildID: g.ID, Tax: fortressGold, Notice: "hi"})
	return &fortress1055{deadWorldFixture: f, store: store, npc: keeper.UID}
}

func (f *fortress1055) ask(t *testing.T, conn net.Conn, r *bufio.Reader, npc uint32, cmd byte, fortress uint32, body ...byte) []byte {
	t.Helper()
	b := append(binary.LittleEndian.AppendUint32(nil, npc), cmd)
	b = binary.LittleEndian.AppendUint32(b, fortress)
	f.send(t, conn, siege.OpCommand, append(b, body...))
	return nextOp(t, conn, r, siege.ResponseOpcode).Data
}

func gold8(n int64) []byte { return binary.LittleEndian.AppendUint64(nil, uint64(n)) }

func TestFortress1055Manager(t *testing.T) {
	f := startFortress1055(t)
	ctx := context.Background()
	want := func(what string, got, w []byte) {
		t.Helper()
		if !bytes.Equal(got, w) {
			t.Errorf("%s: % x, want % x", what, got, w)
		}
	}
	a := func(cmd byte, fortress uint32, body ...byte) []byte {
		t.Helper()
		return f.ask(t, f.connA, f.rA, f.npc, cmd, fortress, body...)
	}
	b := func(cmd byte, fortress uint32, body ...byte) []byte {
		t.Helper()
		return f.ask(t, f.connB, f.rB, f.npc, cmd, fortress, body...)
	}
	no := siege.EncodeRefusal

	fr, _ := f.store.Get(ctx, 1)
	rows := []siege.Row{{Fortress: 1, Guild: "Holders", GuildID: fr.GuildID, Master: "Aria", Notice: "hi"}, {Fortress: 3}, {Fortress: 6}}
	ea, _ := f.hub.FindByName("Aria")
	eb, _ := f.hub.FindByName("Bram")
	sendFortressList(ctx, ea.Session, f.aria)
	sendFortressList(ctx, eb.Session, f.bram)
	want("the owner's list", nextOp(t, f.connA, f.rA, siege.OpInfo).Data, siege.EncodeList(rows, siege.PeriodTax, 1))
	want("a stranger's list", nextOp(t, f.connB, f.rB, siege.OpInfo).Data, siege.EncodeList(rows, siege.PeriodTax, 0))

	want("info", a(siege.CmdTaxInfo, 1), siege.EncodeTaxInfo(siege.Fortress{ID: 1, Tax: fortressGold}))
	want("info of none", a(siege.CmdTaxInfo, 2), no(siege.CmdTaxInfo, siege.ErrNotFound))
	want("no such NPC", f.ask(t, f.connA, f.rA, f.npc+77, siege.CmdTaxInfo, 1), no(siege.CmdTaxInfo, siege.ErrNotFound))
	want("unknown command", a(0x55, 1), no(0x55, siege.ErrUnknownCommand))

	want("ratio 21", a(siege.CmdSetTaxRatio, 1, 21, 0), no(siege.CmdSetTaxRatio, siege.ErrTaxRejected))
	want("same ratio", a(siege.CmdSetTaxRatio, 1, 0, 0), no(siege.CmdSetTaxRatio, siege.ErrTaxUnchanged))
	want("not the owner", b(siege.CmdSetTaxRatio, 1, 5, 0), no(siege.CmdSetTaxRatio, siege.ErrNotOwner))
	want("ratio 5", a(siege.CmdSetTaxRatio, 1, 5, 0), []byte{siege.CmdSetTaxRatio, 1, 5, 0})
	want("everybody told", nextOp(t, f.connB, f.rB, siege.OpInfo).Data, siege.EncodeTaxRatio(1, 5))

	before, _ := f.chars.GetByID(ctx, f.aria)
	had := before.Gold
	want("collect too much", a(siege.CmdTaxCollect, 1, gold8(fortressGold+1)...), no(siege.CmdTaxCollect, siege.ErrFailed))
	want("not the owner", b(siege.CmdTaxCollect, 1, gold8(1)...), no(siege.CmdTaxCollect, siege.ErrNotOwner))
	want("collect", a(siege.CmdTaxCollect, 1, gold8(400)...), append([]byte{siege.CmdTaxCollect, 1}, gold8(400)...))
	after, _ := f.chars.GetByID(ctx, f.aria)
	if fr, _ := f.store.Get(ctx, 1); fr.Tax != fortressGold-400 || after.Gold != had+400 {
		t.Errorf("after collecting 400: tax %d, gold %d -> %d", fr.Tax, had, after.Gold)
	}

	want("notice", a(siege.CmdNoticeRead, 1), siege.EncodeNotice(siege.Fortress{ID: 1, Notice: "hi"}))
	want("notice, not the owner", b(siege.CmdNoticeRead, 1), no(siege.CmdNoticeRead, siege.ErrNotOwner))
	long := append([]byte{siege.NoticeMax + 1, 0}, bytes.Repeat([]byte("a"), siege.NoticeMax+1)...)
	want("long notice", a(siege.CmdNoticeWrite, 1, long...), no(siege.CmdNoticeWrite, siege.ErrNoticeTooLong))
	f.send(t, f.connA, siege.OpCommand, append(append(binary.LittleEndian.AppendUint32(nil, f.npc), siege.CmdNoticeWrite),
		1, 0, 0, 0, 3, 0, 'n', 'e', 'w'))
	fr, _ = f.store.Get(ctx, 1)
	want("notice told", nextOp(t, f.connB, f.rB, siege.OpInfo).Data, siege.EncodeNoticeChange(1, fr.GuildID, "new"))
	if fr, _ = f.store.Get(ctx, 1); fr.Notice != "new" {
		t.Errorf("notice %q", fr.Notice)
	}

	// The tax a payer meets: Bram pays, the owner does not, and both keep a
	// discount, which costs the fortress nothing.
	if x, y := fortressLevy(ctx, 1, f.bram, 5000), fortressLevy(ctx, 1, f.aria, 5000); x != 250 || y != 0 {
		t.Errorf("levy at 5%%: stranger %d, owner %d; want 250, 0", x, y)
	}
	if err := f.store.SetTaxRatio(ctx, 1, -10); err != nil {
		t.Fatal(err)
	}
	if x, y := fortressLevy(ctx, 1, f.bram, 5000), fortressLevy(ctx, 1, f.aria, 5000); x != -500 || y != -500 {
		t.Errorf("levy at -10%%: %d, %d; want -500 both", x, y)
	}
	payFortress(ctx, 1, -500)
	if fr, _ = f.store.Get(ctx, 1); fr.Tax != fortressGold-400 {
		t.Errorf("a discount changed the tax to %d", fr.Tax)
	}
}

// A gate of a fortress's town charges the fee and the tax, and the fortress
// gets the tax.
func TestFortress1055GateTax(t *testing.T) {
	for _, c := range []struct {
		ratio     int16
		fee, left int64
	}{{10, 5500, 500}, {-20, 4000, 0}} {
		tab, err := teleport.Read(strings.NewReader(teleportPointsCSV), strings.NewReader(teleportLinksCSV),
			strings.NewReader(strings.Replace(teleportBuildingsCSV, "1374,xxx", "1374,FORTRESS_JANGAN", 1)))
		if err != nil {
			t.Fatal(err)
		}
		fortressRT.Store(nil) // the login expects no list
		rig := newTeleportRig(t, teleportRigOpts{network: tab, level: 30, gold: 9000})
		store := siege.NewMemStore(siege.Fortress{ID: 1, GuildID: 99, TaxRatio: c.ratio})
		fortressRT.Store(&fortressRuntime{store: store, chars: rig.chars, hub: rig.hub})
		t.Cleanup(func() { fortressRT.Store(nil) })
		res := rig.use(1, 2)
		if !res.OK || res.Fee != c.fee {
			t.Fatalf("ratio %d: %+v, want a fee of %d", c.ratio, res, c.fee)
		}
		f, _ := store.Get(context.Background(), 1)
		ch, _ := rig.chars.GetByID(context.Background(), rig.players["Aria"].charID)
		if f.Tax != c.left || ch.Gold != 9000-c.fee {
			t.Errorf("ratio %d: tax %d, gold %d; want %d, %d", c.ratio, f.Tax, ch.Gold, c.left, 9000-c.fee)
		}
	}
}

// A store of a fortress charges its tax on a purchase and keeps it back from a
// sale.
func TestFortress1055StoreTax(t *testing.T) {
	f := startFortress1055(t)
	ctx := context.Background()
	if err := f.store.SetTaxRatio(ctx, 1, 10); err != nil {
		t.Fatal(err)
	}
	eb, _ := f.hub.FindByName("Bram")
	tax, pay := taxedTrade(ctx, eb.Session, f.npc)
	if tax != nil {
		t.Fatal("an NPC of no fortress taxes")
	}
	pay()
	smith := npcAt(10, 100, 0, npcspawn.FromNest)
	smith.Code, smith.Fortress = "NPC_T_SMITH", "FORTRESS_JANGAN"
	installNPCsForTest(t, smith)
	tax, pay = taxedTrade(ctx, eb.Session, smith.UID)
	if tax == nil || tax(300) != 30 {
		t.Fatal("the smith's tax on 300 is not 30")
	}
	pay()
	if fr, _ := f.store.Get(ctx, 1); fr.Tax != fortressGold+30 {
		t.Errorf("tax %d, want %d", fr.Tax, fortressGold+30)
	}
	if id := fortressOfNPCRef(f.hub, eb.Zone, int64(smith.RefID)); id != 1 {
		t.Errorf("the smith's row is of fortress %d", id)
	}
}

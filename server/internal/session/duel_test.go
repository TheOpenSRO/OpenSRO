package session

import (
	"bufio"
	"context"
	"net"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/account"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/duel"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

func TestDuelChallengeRequestRoundTrip(t *testing.T) {
	want := &DuelChallengeRequest{CharacterName: "Aria", TargetName: "Bram"}
	got, err := DecodeDuelChallengeRequest(want.Encode())
	if err != nil {
		t.Fatalf("DecodeDuelChallengeRequest: %v", err)
	}
	if *got != *want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestDuelRespondRequestRoundTrip(t *testing.T) {
	want := &DuelRespondRequest{CharacterName: "Bram", ChallengerName: "Aria", Accept: true}
	got, err := DecodeDuelRespondRequest(want.Encode())
	if err != nil {
		t.Fatalf("DecodeDuelRespondRequest: %v", err)
	}
	if *got != *want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestDuelAttackResultRoundTrip(t *testing.T) {
	want := &DuelAttackResult{Damage: 30, OpponentHP: 70, OpponentDied: false}
	got, err := DecodeDuelAttackResult(want.Encode())
	if err != nil {
		t.Fatalf("DecodeDuelAttackResult: %v", err)
	}
	if *got != *want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestDuelEndedRoundTrip(t *testing.T) {
	want := &DuelEnded{WinnerName: "Aria"}
	got, err := DecodeDuelEnded(want.Encode())
	if err != nil {
		t.Fatalf("DecodeDuelEnded: %v", err)
	}
	if *got != *want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

// TestDuelDeclineFlow has Alice challenge Bob and Bob decline, confirming
// Alice gets an OpDuelDeclined and neither ends up in an active duel.
func TestDuelDeclineFlow(t *testing.T) {
	ctx := context.Background()
	accounts := account.NewMemStore()
	accounts.Add("alice", "hunter2")
	accounts.Add("bob", "hunter3")
	chars := character.NewMemStore()
	chars.Create(ctx, 1, "Aria")
	chars.Create(ctx, 2, "Bram")

	items := stubCombatItems{100: {ID: 100, PhysAttackMax: 30}}
	inv, err := inventory.OpenSQLStore(inventoryTestDSN(), items)
	if err != nil {
		t.Fatalf("inventory.OpenSQLStore: %v (is postgres running?)", err)
	}
	defer inv.Close()
	inv.TruncateForTest(ctx)

	eq, err := equipment.OpenSQLStore(inventoryTestDSN(), inv)
	if err != nil {
		t.Fatalf("equipment.OpenSQLStore: %v", err)
	}
	defer eq.Close()
	eq.TruncateForTest(ctx)

	hub := world.NewHub()
	duels := duel.NewHub()
	handle := gateway.Chain(LoginHandler(accounts), WorldHandler(chars, eq, hub), DuelHandler(DuelDeps{Chars: chars, Eq: eq, Items: items, Hub: hub}, duels))

	addr, cleanup := startTestServer(t, handle)
	defer cleanup()

	connA := dialTestServer(t, addr)
	defer connA.Close()
	rA := bufio.NewReader(connA)
	connB := dialTestServer(t, addr)
	defer connB.Close()
	rB := bufio.NewReader(connB)

	doSend := func(c net.Conn, r *bufio.Reader, opcode uint16, data []byte) *proto.Packet {
		if err := proto.Write(c, &proto.Packet{Opcode: opcode, Data: data}, nil, nil); err != nil {
			t.Fatalf("Write: %v", err)
		}
		c.SetReadDeadline(time.Now().Add(2 * time.Second))
		resp, err := proto.Read(r, nil, nil)
		if err != nil {
			t.Fatalf("Read: %v", err)
		}
		return resp
	}

	resp := doSend(connA, rA, OpLogin, (&LoginRequest{Username: "alice", Password: "hunter2"}).Encode())
	if lr, err := DecodeLoginResult(resp.Data); err != nil || !lr.OK {
		t.Fatalf("alice login failed: err=%v result=%+v", err, lr)
	}
	resp = doSend(connB, rB, OpLogin, (&LoginRequest{Username: "bob", Password: "hunter3"}).Encode())
	if lr, err := DecodeLoginResult(resp.Data); err != nil || !lr.OK {
		t.Fatalf("bob login failed: err=%v result=%+v", err, lr)
	}
	resp = doSend(connA, rA, OpEnterWorld, (&EnterWorldRequest{CharacterName: "Aria"}).Encode())
	if ewr, err := DecodeEnterWorldResult(resp.Data); err != nil || !ewr.OK {
		t.Fatalf("aria enter world failed: err=%v result=%+v", err, ewr)
	}
	resp = doSend(connB, rB, OpEnterWorld, (&EnterWorldRequest{CharacterName: "Bram"}).Encode())
	if ewr, err := DecodeEnterWorldResult(resp.Data); err != nil || !ewr.OK {
		t.Fatalf("bram enter world failed: err=%v result=%+v", err, ewr)
	}
	// Aria was already in the zone; drain her EntityEntered broadcast for Bram.
	// Round 737: Aria hears Bram arrive as a 0x3015, and Bram is spawned
	// Aria as a group after his result.
	drainPlayerSpawn(t, connA, rA)
	drainPlayerSpawn(t, connB, rB)

	resp = doSend(connA, rA, OpDuelChallenge, (&DuelChallengeRequest{CharacterName: "Aria", TargetName: "Bram"}).Encode())
	if cr, err := DecodeDuelChallengeResult(resp.Data); err != nil || !cr.OK {
		t.Fatalf("challenge failed: err=%v result=%+v", err, cr)
	}

	connB.SetReadDeadline(time.Now().Add(2 * time.Second))
	invitePkt, err := proto.Read(rB, nil, nil)
	if err != nil {
		t.Fatalf("reading OpDuelInvite: %v", err)
	}
	if invitePkt.Opcode != OpDuelInvite {
		t.Fatalf("got opcode 0x%04x, want OpDuelInvite", invitePkt.Opcode)
	}
	invite, err := DecodeDuelInvite(invitePkt.Data)
	if err != nil || invite.ChallengerName != "Aria" {
		t.Fatalf("unexpected invite: %+v (err=%v)", invite, err)
	}

	resp = doSend(connB, rB, OpDuelRespond, (&DuelRespondRequest{CharacterName: "Bram", ChallengerName: "Aria", Accept: false}).Encode())
	if rr, err := DecodeDuelRespondResult(resp.Data); err != nil || !rr.OK {
		t.Fatalf("respond failed: err=%v result=%+v", err, rr)
	}

	connA.SetReadDeadline(time.Now().Add(2 * time.Second))
	declinedPkt, err := proto.Read(rA, nil, nil)
	if err != nil {
		t.Fatalf("reading OpDuelDeclined: %v", err)
	}
	if declinedPkt.Opcode != OpDuelDeclined {
		t.Fatalf("got opcode 0x%04x, want OpDuelDeclined", declinedPkt.Opcode)
	}

	// Neither should be able to attack -- no active duel.
	resp = doSend(connA, rA, OpDuelAttack, (&DuelAttackRequest{CharacterName: "Aria"}).Encode())
	if ar, err := DecodeDuelAttackResult(resp.Data); err != nil || ar.Error != "not in a duel" {
		t.Fatalf("attack after decline: err=%v result=%+v", err, ar)
	}
}

// TestDuelFullFightFlow has Alice challenge Bob, Bob accept, then Alice
// attacks Bob down to 0 HP over several hits, confirming Bob receives
// OpDuelOpponentDamaged for non-lethal hits and both sides receive
// OpDuelEnded with the correct winner on the killing blow.
func TestDuelFullFightFlow(t *testing.T) {
	ctx := context.Background()
	accounts := account.NewMemStore()
	accounts.Add("alice", "hunter2")
	accounts.Add("bob", "hunter3")
	chars := character.NewMemStore()
	aria, err := chars.Create(ctx, 1, "Aria")
	if err != nil {
		t.Fatalf("creating Aria: %v", err)
	}
	if _, err := chars.Create(ctx, 2, "Bram"); err != nil {
		t.Fatalf("creating Bram: %v", err)
	}

	items := stubCombatItems{100: {ID: 100, PhysAttackMax: 30}}
	inv, err := inventory.OpenSQLStore(inventoryTestDSN(), items)
	if err != nil {
		t.Fatalf("inventory.OpenSQLStore: %v (is postgres running?)", err)
	}
	defer inv.Close()
	inv.TruncateForTest(ctx)
	inv.AddItem(ctx, aria.ID, 100, 1)

	eq, err := equipment.OpenSQLStore(inventoryTestDSN(), inv)
	if err != nil {
		t.Fatalf("equipment.OpenSQLStore: %v", err)
	}
	defer eq.Close()
	eq.TruncateForTest(ctx)
	eq.Equip(ctx, aria.ID, equipment.SlotWeapon, 0)

	hub := world.NewHub()
	duels := duel.NewHub()
	handle := gateway.Chain(LoginHandler(accounts), WorldHandler(chars, eq, hub), DuelHandler(DuelDeps{Chars: chars, Eq: eq, Items: items, Hub: hub}, duels))

	addr, cleanup := startTestServer(t, handle)
	defer cleanup()

	connA := dialTestServer(t, addr)
	defer connA.Close()
	rA := bufio.NewReader(connA)
	connB := dialTestServer(t, addr)
	defer connB.Close()
	rB := bufio.NewReader(connB)

	doSend := func(c net.Conn, r *bufio.Reader, opcode uint16, data []byte) *proto.Packet {
		if err := proto.Write(c, &proto.Packet{Opcode: opcode, Data: data}, nil, nil); err != nil {
			t.Fatalf("Write: %v", err)
		}
		c.SetReadDeadline(time.Now().Add(2 * time.Second))
		resp, err := proto.Read(r, nil, nil)
		if err != nil {
			t.Fatalf("Read: %v", err)
		}
		return resp
	}

	resp := doSend(connA, rA, OpLogin, (&LoginRequest{Username: "alice", Password: "hunter2"}).Encode())
	if lr, err := DecodeLoginResult(resp.Data); err != nil || !lr.OK {
		t.Fatalf("alice login failed: err=%v result=%+v", err, lr)
	}
	resp = doSend(connB, rB, OpLogin, (&LoginRequest{Username: "bob", Password: "hunter3"}).Encode())
	if lr, err := DecodeLoginResult(resp.Data); err != nil || !lr.OK {
		t.Fatalf("bob login failed: err=%v result=%+v", err, lr)
	}
	resp = doSend(connA, rA, OpEnterWorld, (&EnterWorldRequest{CharacterName: "Aria"}).Encode())
	if ewr, err := DecodeEnterWorldResult(resp.Data); err != nil || !ewr.OK {
		t.Fatalf("aria enter world failed: err=%v result=%+v", err, ewr)
	}
	resp = doSend(connB, rB, OpEnterWorld, (&EnterWorldRequest{CharacterName: "Bram"}).Encode())
	if ewr, err := DecodeEnterWorldResult(resp.Data); err != nil || !ewr.OK {
		t.Fatalf("bram enter world failed: err=%v result=%+v", err, ewr)
	}
	// Round 737: Aria hears Bram arrive as a 0x3015, and Bram is spawned
	// Aria as a group after his result.
	drainPlayerSpawn(t, connA, rA)
	drainPlayerSpawn(t, connB, rB)

	resp = doSend(connA, rA, OpDuelChallenge, (&DuelChallengeRequest{CharacterName: "Aria", TargetName: "Bram"}).Encode())
	if cr, err := DecodeDuelChallengeResult(resp.Data); err != nil || !cr.OK {
		t.Fatalf("challenge failed: err=%v result=%+v", err, cr)
	}
	connB.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := proto.Read(rB, nil, nil); err != nil {
		t.Fatalf("reading OpDuelInvite: %v", err)
	}

	resp = doSend(connB, rB, OpDuelRespond, (&DuelRespondRequest{CharacterName: "Bram", ChallengerName: "Aria", Accept: true}).Encode())
	if rr, err := DecodeDuelRespondResult(resp.Data); err != nil || !rr.OK {
		t.Fatalf("respond failed: err=%v result=%+v", err, rr)
	}
	// Both sides get OpDuelStarted.
	connB.SetReadDeadline(time.Now().Add(2 * time.Second))
	if startedPkt, err := proto.Read(rB, nil, nil); err != nil || startedPkt.Opcode != OpDuelStarted {
		t.Fatalf("reading Bram's OpDuelStarted: opcode=%v err=%v", startedPkt, err)
	}
	connA.SetReadDeadline(time.Now().Add(2 * time.Second))
	if startedPkt, err := proto.Read(rA, nil, nil); err != nil || startedPkt.Opcode != OpDuelStarted {
		t.Fatalf("reading Aria's OpDuelStarted: opcode=%v err=%v", startedPkt, err)
	}

	// One unscaled hit (this item table has no skill rows) through the shared
	// player-vs-player strike, against the character's real starting health:
	// 19 a swing at level 1, 30 less the naked defence, times the Str for the level.
	const perHit = 19
	var wantHPs []int32
	for hp := int32(character.StartingMaxHP); hp > 0; {
		hp -= perHit
		if hp < 0 {
			hp = 0
		}
		wantHPs = append(wantHPs, hp)
	}
	for i, wantHP := range wantHPs {
		resp = doSend(connA, rA, OpDuelAttack, (&DuelAttackRequest{CharacterName: "Aria"}).Encode())
		ar, err := DecodeDuelAttackResult(resp.Data)
		if err != nil || ar.Error != "" || ar.Damage != perHit || ar.OpponentHP != wantHP {
			t.Fatalf("hit %d: err=%v result=%+v, want damage=%d hp=%d", i+1, err, ar, perHit, wantHP)
		}

		if i < len(wantHPs)-1 {
			if ar.OpponentDied {
				t.Fatalf("hit %d: unexpected death", i+1)
			}
			connB.SetReadDeadline(time.Now().Add(2 * time.Second))
			damagedPkt, err := proto.Read(rB, nil, nil)
			if err != nil {
				t.Fatalf("hit %d: reading OpDuelOpponentDamaged: %v", i+1, err)
			}
			if damagedPkt.Opcode != OpDuelOpponentDamaged {
				t.Fatalf("hit %d: got opcode 0x%04x, want OpDuelOpponentDamaged", i+1, damagedPkt.Opcode)
			}
			continue
		}

		if !ar.OpponentDied {
			t.Fatalf("hit %d: expected death at 0 HP", i+1)
		}
		connA.SetReadDeadline(time.Now().Add(2 * time.Second))
		endedA, err := proto.Read(rA, nil, nil)
		if err != nil || endedA.Opcode != OpDuelEnded {
			t.Fatalf("reading Aria's OpDuelEnded: opcode=%v err=%v", endedA, err)
		}
		de, err := DecodeDuelEnded(endedA.Data)
		if err != nil || de.WinnerName != "Aria" {
			t.Fatalf("unexpected DuelEnded on Aria's side: %+v (err=%v)", de, err)
		}

		connB.SetReadDeadline(time.Now().Add(2 * time.Second))
		endedB, err := proto.Read(rB, nil, nil)
		if err != nil || endedB.Opcode != OpDuelEnded {
			t.Fatalf("reading Bram's OpDuelEnded: opcode=%v err=%v", endedB, err)
		}
	}

	// Neither should still be dueling.
	if _, ok := duels.OpponentOf(1); ok {
		t.Fatal("expected Aria's duel to have ended")
	}
	if _, ok := duels.OpponentOf(2); ok {
		t.Fatal("expected Bram's duel to have ended")
	}
}

// TestDuelArmorMitigation confirms PvP damage is reduced by the defender's
// real equipped armor, the same as PvE (see TestCombatArmorMitigation).
func TestDuelArmorMitigation(t *testing.T) {
	ctx := context.Background()
	accounts := account.NewMemStore()
	accounts.Add("alice", "hunter2")
	accounts.Add("bob", "hunter3")
	chars := character.NewMemStore()
	aria, err := chars.Create(ctx, 1, "Aria")
	if err != nil {
		t.Fatalf("creating Aria: %v", err)
	}
	bram, err := chars.Create(ctx, 2, "Bram")
	if err != nil {
		t.Fatalf("creating Bram: %v", err)
	}

	items := stubCombatItems{
		100: {ID: 100, PhysAttackMax: 30},
		200: {ID: 200, PhysDefenseMax: 12},
	}
	inv, err := inventory.OpenSQLStore(inventoryTestDSN(), items)
	if err != nil {
		t.Fatalf("inventory.OpenSQLStore: %v (is postgres running?)", err)
	}
	defer inv.Close()
	inv.TruncateForTest(ctx)
	inv.AddItem(ctx, aria.ID, 100, 1)
	inv.AddItem(ctx, bram.ID, 200, 1) // Bram's mail, not Aria's

	eq, err := equipment.OpenSQLStore(inventoryTestDSN(), inv)
	if err != nil {
		t.Fatalf("equipment.OpenSQLStore: %v", err)
	}
	defer eq.Close()
	eq.TruncateForTest(ctx)
	eq.Equip(ctx, aria.ID, equipment.SlotWeapon, 0)
	eq.Equip(ctx, bram.ID, equipment.SlotMail, 0)

	hub := world.NewHub()
	duels := duel.NewHub()
	handle := gateway.Chain(LoginHandler(accounts), WorldHandler(chars, eq, hub), DuelHandler(DuelDeps{Chars: chars, Eq: eq, Items: items, Hub: hub}, duels))

	addr, cleanup := startTestServer(t, handle)
	defer cleanup()

	connA := dialTestServer(t, addr)
	defer connA.Close()
	rA := bufio.NewReader(connA)
	connB := dialTestServer(t, addr)
	defer connB.Close()
	rB := bufio.NewReader(connB)

	doSend := func(c net.Conn, r *bufio.Reader, opcode uint16, data []byte) *proto.Packet {
		if err := proto.Write(c, &proto.Packet{Opcode: opcode, Data: data}, nil, nil); err != nil {
			t.Fatalf("Write: %v", err)
		}
		c.SetReadDeadline(time.Now().Add(2 * time.Second))
		resp, err := proto.Read(r, nil, nil)
		if err != nil {
			t.Fatalf("Read: %v", err)
		}
		return resp
	}

	resp := doSend(connA, rA, OpLogin, (&LoginRequest{Username: "alice", Password: "hunter2"}).Encode())
	if lr, err := DecodeLoginResult(resp.Data); err != nil || !lr.OK {
		t.Fatalf("alice login failed: err=%v result=%+v", err, lr)
	}
	resp = doSend(connB, rB, OpLogin, (&LoginRequest{Username: "bob", Password: "hunter3"}).Encode())
	if lr, err := DecodeLoginResult(resp.Data); err != nil || !lr.OK {
		t.Fatalf("bob login failed: err=%v result=%+v", err, lr)
	}
	resp = doSend(connA, rA, OpEnterWorld, (&EnterWorldRequest{CharacterName: "Aria"}).Encode())
	if ewr, err := DecodeEnterWorldResult(resp.Data); err != nil || !ewr.OK {
		t.Fatalf("aria enter world failed: err=%v result=%+v", err, ewr)
	}
	resp = doSend(connB, rB, OpEnterWorld, (&EnterWorldRequest{CharacterName: "Bram"}).Encode())
	if ewr, err := DecodeEnterWorldResult(resp.Data); err != nil || !ewr.OK {
		t.Fatalf("bram enter world failed: err=%v result=%+v", err, ewr)
	}
	// Round 737: Aria hears Bram arrive as a 0x3015, and Bram is spawned
	// Aria as a group after his result.
	drainPlayerSpawn(t, connA, rA)
	drainPlayerSpawn(t, connB, rB)

	resp = doSend(connA, rA, OpDuelChallenge, (&DuelChallengeRequest{CharacterName: "Aria", TargetName: "Bram"}).Encode())
	if cr, err := DecodeDuelChallengeResult(resp.Data); err != nil || !cr.OK {
		t.Fatalf("challenge failed: err=%v result=%+v", err, cr)
	}
	connB.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := proto.Read(rB, nil, nil); err != nil {
		t.Fatalf("reading OpDuelInvite: %v", err)
	}

	resp = doSend(connB, rB, OpDuelRespond, (&DuelRespondRequest{CharacterName: "Bram", ChallengerName: "Aria", Accept: true}).Encode())
	if rr, err := DecodeDuelRespondResult(resp.Data); err != nil || !rr.OK {
		t.Fatalf("respond failed: err=%v result=%+v", err, rr)
	}
	connB.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := proto.Read(rB, nil, nil); err != nil {
		t.Fatalf("reading Bram's OpDuelStarted: %v", err)
	}
	connA.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := proto.Read(rA, nil, nil); err != nil {
		t.Fatalf("reading Aria's OpDuelStarted: %v", err)
	}

	// Bram's real equipped mail takes the shared PvP swing from 19 to 11.
	resp = doSend(connA, rA, OpDuelAttack, (&DuelAttackRequest{CharacterName: "Aria"}).Encode())
	ar, err := DecodeDuelAttackResult(resp.Data)
	if err != nil || ar.Error != "" || ar.Damage != 11 || ar.OpponentHP != int32(character.StartingMaxHP)-11 {
		t.Fatalf("armored hit: err=%v result=%+v, want damage=11 hp=%d", err, ar, character.StartingMaxHP-11)
	}
}

// The duel result carries the same two outcomes a PvE blow does, and an older
// 9-byte result still decodes without inventing them.
func TestDuelAttackResultCarriesCriticalAndBlock(t *testing.T) {
	want := &DuelAttackResult{Damage: 60, OpponentHP: 40, Critical: true, Blocked: false}
	got, err := DecodeDuelAttackResult(want.Encode())
	if err != nil {
		t.Fatalf("DecodeDuelAttackResult: %v", err)
	}
	if *got != *want {
		t.Fatalf("got %+v, want %+v", got, want)
	}

	// A 9-byte payload is what an older server sends. It must decode, and it
	// must report neither outcome rather than reading past its own end.
	full := (&DuelAttackResult{Damage: 30, OpponentHP: 70}).Encode()
	old := full[:len(full)-2]
	got, err = DecodeDuelAttackResult(old)
	if err != nil {
		t.Fatalf("an older 9-byte result must still decode: %v", err)
	}
	if got.Damage != 30 || got.OpponentHP != 70 || got.Critical || got.Blocked {
		t.Fatalf("older result decoded as %+v, want damage 30 hp 70 and no outcomes", got)
	}
}

// PvP goes through the same pipeline as PvE. This pins the thing that had
// drifted: the duel path was a bare `base - armor` for six releases while the
// monster path collected the mitigation shape, criticals, blocking and the
// level term, and the grounding audit went on claiming they were the same.
//
// Checked at the pipeline rather than over TCP, because what drifted was which
// FUNCTION the duel called, not the protocol around it.
func TestDuelUsesTheSharedPipeline(t *testing.T) {
	// A duel blow: 100 weapon damage, 30 armour, the attacker's weapon always
	// crits, the defender has no shield, and the attacker out-levels by 10.
	got := combat.ResolveBlow(100, 0, 30, 100, 0, 20, 10, nil, nil)
	if !got.Critical {
		t.Error("a weapon that always crits must crit in a duel too")
	}
	if got.Damage != 182 {
		t.Errorf("duel blow = %d, want 182 ((100-30)*2, then +30%% for ten levels)", got.Damage)
	}
	// And a shield stops it dead, exactly as it does against a monster.
	blocked := combat.ResolveBlow(100, 0, 30, 100, 100, 20, 10, nil, nil)
	if !blocked.Blocked || blocked.Damage != 0 {
		t.Errorf("a blocked duel blow = %+v, want no damage", blocked)
	}
}

// Round 505 made a plain PvE swing the weapon's base attack skill; the duel
// now reads the same plainSwingOf row, so the SKILL_CH_SWORD_BASE_01 terms
// (two hits at 60 %, physical) reach it too.
func TestDuelBlowUsesBaseAttackTerms(t *testing.T) {
	ctx := context.Background()
	chars := character.NewMemStore()
	aria, err := chars.Create(ctx, 1, "Aria")
	if err != nil {
		t.Fatal(err)
	}
	bram, err := chars.Create(ctx, 2, "Bram")
	if err != nil {
		t.Fatal(err)
	}
	ref := itemsAndSkills{
		items:  map[int64]*refdata.Item{100: {ID: 100, TypeID4: combat.WeaponCHSword, PhysAttackMin: 30, PhysAttackMax: 30}},
		skills: map[int64]*refdata.Skill{2: {ID: 2, AttackPercent: 60, HitCount: 2, AttackType: 5}},
	}
	eq := fixedEquipment{worn: []equipment.Equipped{{Slot: equipment.SlotWeapon, ItemID: 100, Durability: 50}}}
	attacker := world.Entity{CharacterID: aria.ID}
	target := world.Entity{CharacterID: bram.ID}
	d := combatDeps{chars: chars, eq: eq, items: ref}
	damage, crit, blocked, err := duelStrike(ctx, d, attacker, target)
	if err != nil {
		t.Fatalf("duelStrike: %v", err)
	}
	if damage <= 0 || crit || blocked {
		t.Fatalf("duelStrike = %d (crit %v, blocked %v), want a non-critical unblocked blow", damage, crit, blocked)
	}
	// With no skill catalogue the single unscaled hit remains.
	fallback := stubCombatItems{100: {ID: 100, TypeID4: combat.WeaponCHSword, PhysAttackMin: 30, PhysAttackMax: 30}}
	d.items = fallback
	plain, _, _, err := duelStrike(ctx, d, attacker, target)
	if err != nil || plain <= 0 {
		t.Fatalf("without a skill row duelStrike = %d (err %v), want a blow", plain, err)
	}
	if damage <= plain {
		t.Fatalf("the sword base terms dealt %d, want more than the unscaled fallback's %d", damage, plain)
	}
}

// A staff's base row is magical (mask 10, 180 %). The duel must use the
// target's magical defence, not its physical one.
func TestDuelMagicBlowUsesMagicDefence(t *testing.T) {
	ctx := context.Background()
	chars := character.NewMemStore()
	aria, err := chars.Create(ctx, 1, "Aria")
	if err != nil {
		t.Fatal(err)
	}
	bram, err := chars.Create(ctx, 2, "Bram")
	if err != nil {
		t.Fatal(err)
	}
	ref := itemsAndSkills{
		items: map[int64]*refdata.Item{
			200: {ID: 200, TypeID4: combat.WeaponEUTStaff, MagAttackMin: 100, MagAttackMax: 100},
			300: {ID: 300, PhysDefenseMin: 1000, PhysDefenseMax: 1000},
		},
		skills: map[int64]*refdata.Skill{9944: {ID: 9944, AttackPercent: 180, HitCount: 1, AttackType: 10}},
	}
	gear := weaponGear{worn: map[int64][]equipment.Equipped{
		aria.ID: {{Slot: equipment.SlotWeapon, ItemID: 200, Durability: 50}},
		bram.ID: {{Slot: equipment.SlotMail, ItemID: 300, Durability: 50}},
	}}
	attacker := world.Entity{CharacterID: aria.ID}
	target := world.Entity{CharacterID: bram.ID}
	d := combatDeps{chars: chars, eq: gear, items: ref}
	damage, crit, blocked, err := duelStrike(ctx, d, attacker, target)
	if err != nil || blocked || crit {
		t.Fatalf("duelStrike: damage %d crit %v blocked %v err %v", damage, crit, blocked, err)
	}
	if damage <= 50 {
		t.Fatalf("magical duel blow = %d, want the 180%% staff against magical defence, not the 1000-point physical defence", damage)
	}
}

// A DUEL BLOW ON AN OPPONENT ALIVE AT 0 ENDS THE DUEL (round 551). Bram's pool
// is at 0 without a death -- an HP-cost cast's caster (session/skill.go; the
// engine's gate passes on HP == cost, combat.CanPaySkillHealth) -- and Aria's
// first blow is the duel's kill: OpponentDied, OpDuelEnded on both sides, his
// HP reset, the duel over. On round 550's tree the blow read (0, false) from
// the store and the duel "went on at OpponentHP 0" -- for ever, since every
// further blow read the same; the kill lock decides now (handleDuelAttack).
func TestDuelBlowOnAnOpponentAliveAtZeroEndsTheDuel(t *testing.T) {
	ctx := context.Background()
	accounts := account.NewMemStore()
	accounts.Add("alice", "hunter2")
	accounts.Add("bob", "hunter3")
	chars := character.NewMemStore()
	aria, err := chars.Create(ctx, 1, "Aria")
	if err != nil {
		t.Fatalf("creating Aria: %v", err)
	}
	bram, err := chars.Create(ctx, 2, "Bram")
	if err != nil {
		t.Fatalf("creating Bram: %v", err)
	}
	items := stubCombatItems{100: {ID: 100, PhysAttackMax: 30}}
	inv := inventory.NewMemStore(items)
	eq := equipment.NewMemStore(inv)
	if err := inv.AddItem(ctx, aria.ID, 100, 1); err != nil {
		t.Fatalf("seeding Aria's sword: %v", err)
	}
	if err := eq.Equip(ctx, aria.ID, equipment.SlotWeapon, 0); err != nil {
		t.Fatalf("equipping Aria's sword: %v", err)
	}
	hub := world.NewHub()
	duels := duel.NewHub()
	handle := gateway.Chain(LoginHandler(accounts), WorldHandler(chars, eq, hub), DuelHandler(DuelDeps{Chars: chars, Eq: eq, Items: items, Hub: hub}, duels))
	addr, cleanup := startTestServer(t, handle)
	defer cleanup()
	connA := dialTestServer(t, addr)
	defer connA.Close()
	rA := bufio.NewReader(connA)
	connB := dialTestServer(t, addr)
	defer connB.Close()
	rB := bufio.NewReader(connB)
	doSend := func(c net.Conn, r *bufio.Reader, opcode uint16, data []byte) *proto.Packet {
		t.Helper()
		if err := proto.Write(c, &proto.Packet{Opcode: opcode, Data: data}, nil, nil); err != nil {
			t.Fatalf("Write: %v", err)
		}
		c.SetReadDeadline(time.Now().Add(2 * time.Second))
		resp, err := proto.Read(r, nil, nil)
		if err != nil {
			t.Fatalf("Read: %v", err)
		}
		return resp
	}
	read := func(c net.Conn, r *bufio.Reader, what string) *proto.Packet {
		t.Helper()
		c.SetReadDeadline(time.Now().Add(2 * time.Second))
		p, err := proto.Read(r, nil, nil)
		if err != nil {
			t.Fatalf("reading %s: %v", what, err)
		}
		return p
	}
	if lr, err := DecodeLoginResult(doSend(connA, rA, OpLogin, (&LoginRequest{Username: "alice", Password: "hunter2"}).Encode()).Data); err != nil || !lr.OK {
		t.Fatalf("alice login failed: err=%v result=%+v", err, lr)
	}
	if lr, err := DecodeLoginResult(doSend(connB, rB, OpLogin, (&LoginRequest{Username: "bob", Password: "hunter3"}).Encode()).Data); err != nil || !lr.OK {
		t.Fatalf("bob login failed: err=%v result=%+v", err, lr)
	}
	if ewr, err := DecodeEnterWorldResult(doSend(connA, rA, OpEnterWorld, (&EnterWorldRequest{CharacterName: "Aria"}).Encode()).Data); err != nil || !ewr.OK {
		t.Fatalf("aria enter world failed: err=%v result=%+v", err, ewr)
	}
	if ewr, err := DecodeEnterWorldResult(doSend(connB, rB, OpEnterWorld, (&EnterWorldRequest{CharacterName: "Bram"}).Encode()).Data); err != nil || !ewr.OK {
		t.Fatalf("bram enter world failed: err=%v result=%+v", err, ewr)
	}
	// Round 737: Aria hears Bram as a 0x3015; Bram is spawned Aria as a group.
	drainPlayerSpawn(t, connA, rA)
	drainPlayerSpawn(t, connB, rB)
	if cr, err := DecodeDuelChallengeResult(doSend(connA, rA, OpDuelChallenge, (&DuelChallengeRequest{CharacterName: "Aria", TargetName: "Bram"}).Encode()).Data); err != nil || !cr.OK {
		t.Fatalf("challenge failed: err=%v result=%+v", err, cr)
	}
	read(connB, rB, "OpDuelInvite")
	if rr, err := DecodeDuelRespondResult(doSend(connB, rB, OpDuelRespond, (&DuelRespondRequest{CharacterName: "Bram", ChallengerName: "Aria", Accept: true}).Encode()).Data); err != nil || !rr.OK {
		t.Fatalf("respond failed: err=%v result=%+v", err, rr)
	}
	if p := read(connB, rB, "Bram's OpDuelStarted"); p.Opcode != OpDuelStarted {
		t.Fatalf("Bram read %#04x, want OpDuelStarted", p.Opcode)
	}
	if p := read(connA, rA, "Aria's OpDuelStarted"); p.Opcode != OpDuelStarted {
		t.Fatalf("Aria read %#04x, want OpDuelStarted", p.Opcode)
	}

	// Bram at 0, alive: the pool emptied through the store with no kill.
	if _, _, err := chars.ApplyDamage(ctx, bram.ID, bram.HP); err != nil {
		t.Fatal(err)
	}
	if b, _ := chars.GetByID(ctx, bram.ID); b.HP != 0 {
		t.Fatalf("setup: Bram's HP %d, want 0", b.HP)
	}
	if e, ok := hub.EntityByCharacterID(bram.ID); !ok || e.Life != world.LifeAlive {
		t.Fatalf("setup: Bram's life state %d (in world %v), want 1: alive at 0", e.Life, ok)
	}

	ar, err := DecodeDuelAttackResult(doSend(connA, rA, OpDuelAttack, (&DuelAttackRequest{CharacterName: "Aria"}).Encode()).Data)
	if err != nil || ar.Error != "" {
		t.Fatalf("the blow on an opponent alive at 0: %+v (err %v)", ar, err)
	}
	if !ar.OpponentDied || ar.Damage != 19 || ar.OpponentHP != 0 {
		t.Fatalf("the blow on an opponent alive at 0: %+v; want the duel's kill (OpponentDied, 19 damage, HP 0) -- round 550 read (0, false) and the duel went on", ar)
	}
	if p := read(connA, rA, "Aria's OpDuelEnded"); p.Opcode != OpDuelEnded {
		t.Errorf("after the kill Aria read %#04x, want OpDuelEnded", p.Opcode)
	} else if de, err := DecodeDuelEnded(p.Data); err != nil || de.WinnerName != "Aria" {
		t.Errorf("Aria's OpDuelEnded %+v (err %v), want the winner Aria", de, err)
	}
	if p := read(connB, rB, "Bram's OpDuelEnded"); p.Opcode != OpDuelEnded {
		t.Errorf("after the kill Bram read %#04x, want OpDuelEnded (not OpDuelOpponentDamaged)", p.Opcode)
	}
	if b, _ := chars.GetByID(ctx, bram.ID); b.HP != b.MaxHP() {
		t.Errorf("the loser's HP after the duel = %d, want the reset to %d", b.HP, b.MaxHP())
	}
	if _, ok := duels.OpponentOf(aria.ID); ok {
		t.Error("Aria's duel did not end")
	}
	if _, ok := duels.OpponentOf(bram.ID); ok {
		t.Error("Bram's duel did not end")
	}
}

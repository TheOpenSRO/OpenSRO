package session

import (
	"context"
	"log/slog"
	"math"
	"sort"
	"sync"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npctalk"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
	"github.com/TheOpenSRO/OpenSRO/server/internal/testnpc"
	"github.com/TheOpenSRO/OpenSRO/server/internal/trade"
	"github.com/TheOpenSRO/OpenSRO/server/internal/trigger"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// The retail NPC interaction (round 727): select 0x7045 -> 0xB045 with the
// NPC's interaction ids, open 0x7046 -> 0xB046, end 0x704B -> 0xB04B. The
// path is docs/protocol/character_state.md's "An NPC interaction, end to end
// (round 454)", and every byte is npctalk's.
//
// The engine keeps the state on the character: the select sets the requester
// flag +0x728 and the per-select set +0x1c78 (PublishAvailableInteractions
// 0x4a95a0), the open sets INTERACTMODE at chardata+6 (GObjPC_HandleShopMsg_046's
// jump table), and the end clears it (GObjPC::EndInteraction 0x5107c0).
// OpenSRO keeps the same per session here.
//
// OURS:
//   - The store's and warehouse's own messages are not yet keyed to this state
//     (their buy, sell and move requests are OpenSRO's placeholders, lane 728's
//     side); an open interaction is what the client's windows follow, and
//     tradebusy.go's per-operation trade test stays.
//   - The trade side of the engine's mutual exclusion is the trade hub's Busy:
//     a trading character is refused the select (0x50fd41 code 3) and the
//     open (0x1C0B), as INTERACTMODE 1/2 refuses them in the engine.
//   - The range is 3-D from the player to the NPC's spot in the player's
//     frame, against 300 (IsWithinInteractionRange 0x4a8e10's NPC radius,
//     World3D's round-701 note); the NPC's height is its nest or npcpos row's.
//
// Not modelled, labelled (round 727's review, finding 7):
//   - The select lets INTERACTMODE 1 through when +0x1cc0 (param_1[0x730]) is
//     set (0x50faf0's first test); OpenSRO has no mode 1 and refuses a trading
//     character.
//   - The open refuses 0x1C0B also when the player's slot 0x5a0 answers
//     non-zero (0x5102bc..0x5102e2); what that slot tests is not read.
//   - The open's range check passes the type filter 0x146 (0x510336), whose
//     mismatch is code 3; OpenSRO resolves only NPCs, so it cannot mismatch.
//   - Id 1 at NPC_SD_MERCHANT_CHANGER (0xaf6c04) and
//     NPC_SD_THIEF_AGENT_CHANGER (0xaeedd8) is refused 0x1C26 by the player's
//     job state (0x510431..0x510480); OpenSRO keeps no job record, so the
//     store opens there.

// npcInteractRange is IsWithinInteractionRange's radius for an NPC (READ,
// round 701: 300, 3-D).
const npcInteractRange = 300.0

// The open's refusal for id 1 at an NPC with no store: FUN_00619c10 == 0
// (0x5103ba..0x5103c3), code 3.
const codeNoStore = npctalk.CodeNoTarget

type npcInteraction struct {
	entity   uint32
	selected bool   // +0x728
	mode     byte   // INTERACTMODE: 0, 5 or 6
	ids      []byte // the last select's set, +0x1c78
}

var npcInteractions = struct {
	mu sync.Mutex
	m  map[uint64]*npcInteraction
}{m: map[uint64]*npcInteraction{}}

func npcInteractionOf(id uint64) *npcInteraction {
	npcInteractions.mu.Lock()
	defer npcInteractions.mu.Unlock()
	st, ok := npcInteractions.m[id]
	if !ok {
		st = &npcInteraction{}
		npcInteractions.m[id] = st
	}
	return st
}

// ForgetNPCInteraction drops a session's interaction on its disconnect
// (cmd/server's session cleanup) and on a zone change (warpAcross), without
// a reply.
func ForgetNPCInteraction(id uint64) {
	npcInteractions.mu.Lock()
	delete(npcInteractions.m, id)
	npcInteractions.mu.Unlock()
}

// haltForStorageOperation is CGObjPC::StorageOperation's opening StopMove:
// every shop and warehouse item operation ends the mover's current leg.
func haltForStorageOperation(hub *world.Hub, sess *gateway.Session) {
	if hub == nil || sess == nil {
		return
	}
	h := hub.For(sess)
	if e, ok := h.EntityBySession(sess.ID()); ok {
		haltForState(h, e.CharacterID)
	}
}

// NPCInteractionMode is the session's INTERACTMODE (tests, and the store and
// warehouse handlers when they move to it).
func NPCInteractionMode(id uint64) (entity uint32, mode byte) {
	npcInteractions.mu.Lock()
	defer npcInteractions.mu.Unlock()
	if st, ok := npcInteractions.m[id]; ok {
		return st.entity, st.mode
	}
	return 0, 0
}

// storageInteractionRefusal is FindInteractionNPC's test for a shop or
// warehouse request: an open interaction with npc (0 means the session's own),
// within npcTarget's range, offering service. 0 means accepted. A nil hub
// leaves the check to a test fixture; production always passes the world hub.
func storageInteractionRefusal(hub *world.Hub, sess *gateway.Session, npc uint32, service byte) uint16 {
	if hub == nil {
		return 0
	}
	entity, mode := NPCInteractionMode(sess.ID())
	if entity == 0 || mode != 6 || (npc != 0 && entity != npc) {
		return 0x1c0d
	}
	e, ok := hub.For(sess).EntityBySession(sess.ID())
	if !ok {
		return 0x1c0d
	}
	pl, code := npcTarget(e, entity)
	if code != 0 {
		return code
	}
	if !npcHas(pl.npc.Interact, service) {
		return 3
	}
	return 0
}

// interactionInReach is storageInteractionRefusal as a bool, for the
// OpenSRO-only shop and storage messages whose packets carry no NPC id.
func interactionInReach(hub *world.Hub, sess *gateway.Session, service byte) bool {
	return storageInteractionRefusal(hub, sess, 0, service) == 0
}

// NPCTalkHandler answers 0x7045, 0x7046 and 0x704B, and OpenSRO's own
// OpNpcAction (round 872, fgwreset.go).
func NPCTalkHandler(hub *world.Hub, trades *trade.Hub, scrolls ...*ScrollCaster) gateway.Handler {
	var caster *ScrollCaster
	for _, s := range scrolls {
		if s != nil {
			caster = s
			break
		}
	}
	return func(ctx context.Context, sess *gateway.Session, p *proto.Packet) error {
		// Round 869: the session's own world (gameworlds.go).
		hub := hub.For(sess)
		switch p.Opcode {
		case npctalk.OpSelect:
			handleNPCSelect(sess, p.Data, hub, trades)
		case npctalk.OpOpen:
			handleNPCOpen(sess, p.Data, hub, trades, caster)
		case npctalk.OpEnd:
			handleNPCEnd(sess, p.Data, hub)
		case testnpc.OpNpcAction:
			handleNPCAction(ctx, sess, p.Data, hub)
		}
		return nil
	}
}

func sendNPCTalk(sess *gateway.Session, op uint16, data []byte) {
	sess.Send(&proto.Packet{Opcode: op, Data: data})
}

// npcTarget resolves entity in the player's zone and measures the reach:
// npctalk.CodeNoTarget when there is none, CodeTooFar beyond the radius.
func npcTarget(e world.Entity, entity uint32) (npcPlacement, uint16) {
	pl, ok := npcInWorld(world.HubOf(nil, e.CharacterID), entity, e.Zone)
	if !ok {
		return pl, npctalk.CodeNoTarget
	}
	dx, dy, dz := pl.x-e.Pos.X, float64(pl.npc.Y)-e.Pos.Y, pl.z-e.Pos.Z
	if d := math.Sqrt(dx*dx + dy*dy + dz*dz); d > npcInteractRange {
		// Round 870: the refusal says why (the client shows nothing for it).
		slog.Info("npc out of interaction range", "character_id", e.CharacterID, "npc", pl.npc.UID, "zone", e.Zone,
			"distance", math.Round(d*10)/10, "dx", math.Round(dx), "dy", math.Round(dy), "dz", math.Round(dz))
		return pl, npctalk.CodeTooFar
	}
	return pl, 0
}

// selectIDsFor is the set a select by characterID of level sends for npc: its
// own set (+0x130 copied to +0x1c78) and, at the herbalists from level 20, id
// 10 (the quest's event-0xb handler, npcspawn.WithdrawSkill). Without the quest
// runtime id 2 stays as the NPC's static stand-in (npcspawn/questtalk.go); with
// it (round 785) id 2 is the player's own -- offered when the NPC has
// quest business with the character (0x4c9310's per-player filter, now with
// real quests), taken away when it has none and the static stand-in listed it.
func selectIDsFor(ctx context.Context, npc *npcspawn.NPC, level int, characterID int64) []byte {
	ids := append([]byte(nil), npc.Interact...)
	if questRT.Load() != nil && characterID != 0 {
		talk := questTalkAvailable(ctx, characterID, level, npc.Code)
		kept := ids[:0]
		has := false
		for _, b := range ids {
			if b == npctalk.IDTalk {
				if !talk {
					continue
				}
				has = true
			}
			kept = append(kept, b)
		}
		ids = kept
		if talk && !has {
			ids = append(ids, npctalk.IDTalk)
			sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		}
	}
	ids = fortressMenu(ctx, npc.Code, ids, characterID)
	if npcspawn.WithdrawSkill(npc.Code, level) {
		has := false
		for _, b := range ids {
			has = has || b == npctalk.IDWithdrawSkill
		}
		if !has {
			ids = append(ids, npctalk.IDWithdrawSkill)
			sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		}
	}
	return ids
}

// handleNPCSelect is the select (FUN_0050fe50 -> FUN_0050faf0): refused (code
// 3) while the character is busy or the entity does not resolve, refused with
// the range code beyond reach, else {1, entity} and the select's set
// (PublishAvailableInteractions), and the requester flag set.
func handleNPCSelect(sess *gateway.Session, data []byte, hub *world.Hub, trades *trade.Hub) {
	// Round 869: the session's own world (gameworlds.go).
	hub = hub.For(sess)
	entity, err := npctalk.DecodeEntity(data)
	if err != nil {
		return
	}
	e, ok := hub.EntityBySession(sess.ID())
	if !ok {
		return
	}
	st := npcInteractionOf(sess.ID())
	npcInteractions.mu.Lock()
	busy := st.mode != 0
	npcInteractions.mu.Unlock()
	if busy || (trades != nil && trades.Busy(e.CharacterID)) {
		sendNPCTalk(sess, npctalk.OpSelectResult, npctalk.EncodeFail(npctalk.CodeNoTarget))
		return
	}
	// Round 869 lane W3 (fgw.go): a Dimension-hole gate answers its own
	// select.
	if gateSelect(sess, e, entity) {
		return
	}
	pl, code := npcTarget(e, entity)
	if code != 0 {
		sendNPCTalk(sess, npctalk.OpSelectResult, npctalk.EncodeFail(code))
		return
	}
	// Round 1040: a flagpole or a flag of the arena is worked at, not talked to;
	// round 1041: Capture the Flag's, and its key, too.
	if eventTouch(context.Background(), hub, e, entity) {
		sendNPCTalk(sess, npctalk.OpSelectResult, npctalk.EncodeSelectNPC(npctalk.SelectNPC{Entity: entity}))
		return
	}
	ids := selectIDsFor(context.Background(), pl.npc, e.Level, e.CharacterID)
	// Round 802: a trader's safe-trade day starts at a specialty NPC's select.
	safeTradeOnSelect(context.Background(), e.CharacterID, ids)
	npcInteractions.mu.Lock()
	st.entity = entity
	st.selected = true
	st.ids = ids
	npcInteractions.mu.Unlock()
	// An NPC of OpenSRO's own (round 783): its store lines and tabs first,
	// so the talk window the reply opens has them (OpNpcShopDef, OURS).
	sendNPCShopDef(sess, entity, pl.npc.Code)
	taxed, rate := fortressRate(context.Background(), siege.IDByCode(pl.npc.Fortress), e.CharacterID)
	sendNPCTalk(sess, npctalk.OpSelectResult, npctalk.EncodeSelectNPC(npctalk.SelectNPC{Entity: entity, IDs: ids, Taxed: taxed, TaxRate: rate, StructureWord: pulleyWord(pl.npc.Code), NPCByte: ctfMenu(pl.npc.Code, e.CharacterID), ArenaWord: arenaMenuWord(e.CharacterID)}))
	// Round 1039: an instance's triggers hear the click (SELECT_NPC).
	if in := instanceOf(hub); in != nil && !in.Open() {
		in.Fire(trigger.Event{Kind: trigger.EventSelectNPC, User: e.CharacterID, UserLevel: e.Level, NPC: pl.npc.Code})
	}
}

// handleNPCOpen is GObjPC_HandleShopMsg_046 (0x510250): busy 0x1C0B first,
// then the target and the offered-id test (5) on the select's set, then the
// id's own gate, then {1, id} and the mode.
func handleNPCOpen(sess *gateway.Session, data []byte, hub *world.Hub, trades *trade.Hub, scrolls *ScrollCaster) {
	// Round 869: the session's own world (gameworlds.go).
	hub = hub.For(sess)
	// CGObjPC::OnNPCTalkReq ends the hide buff (sSkillActor::End(0)) before it
	// stops the walk and refuses anything.
	if hub != nil {
		if e, ok := hub.EntityBySession(sess.ID()); ok {
			breakHide(hub, e.CharacterID, 0xFF)
		}
	}
	// CGObjPC::OnNPCTalkReq (0x510250) stops the walk before it reads the NPC
	// or refuses anything.
	haltForStorageOperation(hub, sess)
	entity, id, err := npctalk.DecodeOpen(data)
	if err != nil {
		return
	}
	e, ok := hub.EntityBySession(sess.ID())
	if !ok {
		return
	}
	st := npcInteractionOf(sess.ID())
	npcInteractions.mu.Lock()
	busy := st.mode != 0
	offeredSet := st.ids
	if st.entity != entity {
		offeredSet = nil
	}
	npcInteractions.mu.Unlock()
	if busy || (trades != nil && trades.Busy(e.CharacterID)) ||
		attackHoldsMove(sess, e.CharacterID) || (scrolls != nil && scrolls.Casting(e.CharacterID)) {
		sendNPCTalk(sess, npctalk.OpOpenResult, npctalk.EncodeFail(npctalk.CodeBusy))
		return
	}
	pl, code := npcTarget(e, entity)
	if code != 0 {
		sendNPCTalk(sess, npctalk.OpOpenResult, npctalk.EncodeFail(code))
		return
	}
	// HasAvailableInteraction (0x50cd80) reads the per-select set +0x1c78.
	// An open with no select of this NPC before it tests the set a select
	// would give now (OURS: the engine's +0x1c78 is whatever the last select
	// left).
	if offeredSet == nil {
		offeredSet = selectIDsFor(context.Background(), pl.npc, e.Level, e.CharacterID)
	}
	offered := false
	for _, b := range offeredSet {
		if b == id {
			offered = true
			break
		}
	}
	if !offered {
		sendNPCTalk(sess, npctalk.OpOpenResult, npctalk.EncodeFail(npctalk.CodeNotOffered))
		return
	}
	if id == 1 && !pl.npc.Shop {
		sendNPCTalk(sess, npctalk.OpOpenResult, npctalk.EncodeFail(codeNoStore))
		return
	}
	if id == npcOpenMarket {
		// Round 1046 (openmarket.go): FUN_0051b580's code is the refusal
		// (0x510486..0x51049d).
		if code := marketBegin(context.Background(), sess, hub, e); code != marketOK {
			sendNPCTalk(sess, npctalk.OpOpenResult, npctalk.EncodeFail(code))
			return
		}
	}
	sendNPCTalk(sess, npctalk.OpOpenResult, npctalk.EncodeOpenSpecialOK(id, specialGoodsSelling()))
	// Id 0xc (round 801): an NPC with a quotation map sends its list
	// (FUN_004c8a60) after the reply, then INTERACTMODE 6.
	specialMode := byte(0)
	if id == npctalk.IDSpecial {
		specialMode = specialtyOpen(context.Background(), sess, e, pl.npc.RefID)
	}
	npcInteractions.mu.Lock()
	st.entity = entity
	switch id {
	case npctalk.IDTalk:
		// INTERACTMODE 5 (0x510584). With no talk menu the NPC gets
		// RaiseEvent(1, 0, player) (0x51059b..0x5105aa), the quest event,
		// and nothing is sent; with one, the player's +0x28c,
		// CGObjPC::ShowFirstTalkMenu (0x4f05d0), sends ShowMenu's 0x30D4
		// (0x4ec930) with the player's enabled talk items, which the client
		// answers with 0x70D4 (GObjPC_HandleTalkMenuSelectMsg_0d4 0x516670:
		// a u8 choice, then EndInteraction). OpenSRO registers no talk item
		// (no quest progress), so it takes the first branch: nothing more.
		// 0x30D4's payload is not read (OPEN).
		st.mode = 5
	case npctalk.IDWithdrawSkill:
		// INTERACTMODE 5 (0x5105f1); the open raises event 0x12 on the NPC
		// (0x5105f1..0x510607), whose subscriber CQSP_ALL_POTION_1 (0x88b7be)
		// runs the withdrawal after testing level 20 again: its talk's
		// choice 6 sends 0x3204 when the player holds a Resuscitation
		// potion (s:0x88b8a5..0x88b8dd), below. Round 895, OURS: the quest
		// talk in between (SN_TALK_QSP_ALL_POTION_1_07 / _00, whose texts
		// are not in the exported tables) is skipped -- the open goes
		// straight to the choice -- and without the potion nothing more is
		// sent (the original's SN_TALK_COMMON_OK talk is that quest
		// machinery too).
		st.mode = 5
	case npcOpenMarket:
		// No mode here (0x510428): the market keeps its own (marketBegin).
	case npctalk.IDSpecial:
		// 0x5105ca: when the NPC's +0x1cf0 (its quotation map, built by
		// FUN_004c8220 from _ItemQuotation) is empty it returns with no mode
		// (0x5105d1 je 0x510428); otherwise 0x4c8a60, then mode 6 (round
		// 801, specialtyOpen).
		if specialMode != 0 {
			st.mode = specialMode
		}
	default:
		st.mode = 6
	}
	npcInteractions.mu.Unlock()
	// The talk opens the NPC's quest page (round 785, quest.go): the menu
	// ShowFirstTalkMenu sends as 0x30D4 when the player has talk items here.
	if id == npctalk.IDTalk {
		questTalkOpen(context.Background(), sess, e, entity, pl.npc.Code)
	}
	// Round 895 (skillwithdraw.go): the herbalist's withdrawal window.
	if id == npctalk.IDWithdrawSkill && withdrawWindowFor(context.Background(), e.CharacterID) {
		_ = sess.Send(&proto.Packet{Opcode: OpSkillWithdrawWindow})
	}
}

// handleNPCEnd is GObjPC_HandleEndInteractionMsg_04b -> EndInteraction
// (0x5107c0): an open interaction (5 or 6) or a bare select is ended and
// answered {1}; anything else is refused 0x1C0D. The select's flag is
// cleared only with mode 5 (0x51090d..0x510913) or by a bare select's end
// (mode 0 with the flag, 0x5107f0..0x5107f9): after a mode-6 end a second
// 0x704B still gets {1}.
func handleNPCEnd(sess *gateway.Session, data []byte, hub *world.Hub) {
	// Round 869: the session's own world (gameworlds.go).
	hub = hub.For(sess)
	if _, err := npctalk.DecodeEntity(data); err != nil {
		return
	}
	endInteraction(sess, hub)
}

// endInteraction is GObjPC::EndInteraction (0x5107c0), shared by the end
// request 0x704B and the quest talk's TerminateMenu (CGObjPC vslot 0x154, a
// thunk to it; round 819). It reports whether an interaction was open.
func endInteraction(sess *gateway.Session, hub *world.Hub) bool {
	// Round 869: the session's own world (gameworlds.go).
	hub = hub.For(sess)
	npcInteractions.mu.Lock()
	st, ok := npcInteractions.m[sess.ID()]
	open := ok && (st.mode == 5 || st.mode == 6 || st.selected)
	var endedMode byte
	var endedNPC uint32
	if ok {
		endedMode, endedNPC = st.mode, st.entity
	}
	if open {
		if st.mode == 5 || st.mode == 0 {
			st.selected = false
		}
		st.mode = 0
	}
	npcInteractions.mu.Unlock()
	// The quest talk ends with the NPC talk (round 785 review), all but a
	// reward window the client keeps open past it (forgetQuestTalk).
	forgetQuestTalk(sess.ID(), true)
	if !open {
		sendNPCTalk(sess, npctalk.OpEndResult, npctalk.EncodeFail(npctalk.CodeNoInteraction))
		return false
	}
	sendNPCTalk(sess, npctalk.OpEndResult, npctalk.EncodeEndOK())
	// Round 802 (safetrade.go): a trader closing a specialty trader's
	// dialog may earn a safe trade.
	safeTradeOnEnd(context.Background(), sess, hub, endedNPC, endedMode)
	// Round 804 (caravan.go): and, his transport holding goods, registers
	// his caravan.
	caravanOnEnd(context.Background(), sess, hub, endedNPC, endedMode)
	return true
}

// endNPCTalkOnDeath ends a dying character's open NPC interaction (round
// 1137). READ: CGObjPC::vslot_306 and 307 call EndInteraction for
// INTERACTMODE 5 and 6 (s:0x529d03, s:0x52cf64, by the tables 0x529dbc and
// 0x52cfe8); a bare select, mode 0, stays.
func endNPCTalkOnDeath(hub *world.Hub, characterID int64) {
	if hub == nil {
		return
	}
	e, ok := hub.EntityByCharacterID(characterID)
	if !ok || e.Session == nil {
		return
	}
	if _, mode := NPCInteractionMode(e.Session.ID()); mode == 5 || mode == 6 {
		endInteraction(e.Session, hub)
	}
}

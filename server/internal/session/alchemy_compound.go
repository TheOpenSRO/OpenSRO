package session

// The alchemy window's three other tabs (round 1154): a material split into
// elements, a stone made from a tablet and elements, a piece of equipment
// broken into elements and stones.
//
// READ (gs). 0x7155 is `u8 action` (2 starts, anything else cancels), `u8 op`
// (1 splits, 2 makes a stone), `u8 n`, n inventory slots (13..111); 0x7157,
// the equipment, is `u8 n` and the slots, runs at once and cannot be
// cancelled. The replies are 0xB155, `u8 1, u8 2, u8 slot, u32 count`, or
// `u8 1, u8 1` for a cancel, or `u8 2, u16 code`; and 0xB157, `u8 1` or
// `u8 2, u16 code`.
//
//   - Splitting (0x508510..0x509290) takes materials (3/3/11/4). The first
//     goes at the request, each further one on the character's next slow tick
//     with a reply of its own, and the first refusal ends them. A whole stack
//     is split: k = 1..4 gives Desc_k's item, Param_k of it for each piece.
//     It costs (price / 1000 + 1) of the first Rondo for each piece.
//   - Making a stone (0x509320..0x50a0c0) takes a tablet (3/3/11/3) and its
//     elements (3/3/11/5): for each of the four (Param_k, Desc_k) one stack of
//     that code that covers the amount. It gives one of Desc_5's item, whose
//     assimilation is one of the nonzero bytes of that item's Param2. No
//     Rondo, and it does not fail.
//   - Breaking equipment (0x50a5b0..0x50c140) costs price / 20000 + 1 of the
//     second Rondo. It gives two pairs of elements of the piece's degree, up
//     to two attribute and two magic stones, and for sealed equipment one
//     advanced elixir by merit (breakYield).
//
// OURS: both requests travel on OpAlchemy (the equipment as its own op 11),
// and both replies on OpAlchemyCompoundResult with 0xB155's body. A further
// split waits AlchemyDelay. Without the operator's drop tables a broken piece
// gives no stones, and without their merit file no elixir.

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/TheOpenSRO/OpenSRO/server/internal/alchemy"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
)

// OpAlchemyCompoundResult answers the three operations below (server ->
// client, 0xB155's body).
const OpAlchemyCompoundResult uint16 = 0x014B

const (
	AlchemyOpSplit     = 1
	AlchemyOpMakeStone = 2
	// AlchemyOpBreak is OURS (0x7157 has no op byte): 8..10 are the elixir's
	// and the socket pane's.
	AlchemyOpBreak = 11
)

// The refusals (READ, the 0x58xx family).
const (
	compoundErrFailed      = 2
	compoundErrWrongStuff  = 0x5806
	compoundErrNoRondo     = 0x5807
	compoundErrNoRoom      = 0x5808
	compoundErrMismatch    = 0x5809
	compoundErrNothing     = 0x5810
	compoundErrBadSlot     = 0x5811
	compoundErrTwice       = 0x5812
	compoundErrNoRepair    = 0x5813
	compoundErrHonour      = 0x5815
	compoundErrAvatar      = 0x5816 // OURS: the binary's own path ends in 2
	compoundErrDevilSpirit = 0x5817
)

const (
	rondoMaterials = "ITEM_ETC_ARCHEMY_RONDO_01"
	rondoEquipment = "ITEM_ETC_ARCHEMY_RONDO_02"
)

// compoundCode is a refusal on its way out of a transaction.
type compoundCode uint16

func (c compoundCode) Error() string { return fmt.Sprintf("alchemy: code %#x", uint16(c)) }

func isCompoundOp(op int) bool {
	return op == AlchemyOpSplit || op == AlchemyOpMakeStone || op == AlchemyOpBreak
}

// EncodeCompound is 0xB155's body.
func (r *AlchemyResult) EncodeCompound() []byte {
	if !r.OK || r.Cancelled {
		return r.encode(false)
	}
	return []byte{alchemyOK, alchemyKindDone, byte(r.Slot), byte(r.Count), byte(r.Count >> 8), byte(r.Count >> 16), byte(r.Count >> 24)}
}

// startCompound checks a start's slots and runs the operation.
func (a *alchemist) startCompound(ctx context.Context, sess *gateway.Session, charID int64, req *AlchemyRequest) error {
	refuse := func(code int, why string) error {
		a.debug("alchemy refused", "character_id", charID, "op", req.Op, "code", code, "why", why)
		return alchemySend(sess, req.Op, &AlchemyResult{Code: uint16(code)})
	}
	if len(req.Slots) == 0 {
		return refuse(compoundErrNothing, "nothing given")
	}
	bag, err := a.Inv.List(ctx, charID)
	if err != nil {
		return refuse(compoundErrFailed, "reading the bag: "+err.Error())
	}
	held := make(map[int]inventory.Slot, len(bag))
	for _, s := range bag {
		held[s.Index] = s
	}
	job := &alchemyJob{op: req.Op}
	seen := map[int]bool{}
	for i, wire := range req.Slots {
		if wire < AlchemyFirstBagSlot || wire > AlchemyLastBagSlot {
			return refuse(compoundErrBadSlot, "slot out of range")
		}
		idx := wire - AlchemyFirstBagSlot
		s, ok := held[idx]
		if !ok {
			return refuse(AlchemyErrEmptySlot, "slot empty")
		}
		if seen[idx] {
			return refuse(compoundErrTwice, "slot given twice")
		}
		seen[idx] = true
		it, err := a.Items.GetItem(ctx, s.ItemID)
		if err != nil {
			return refuse(compoundErrFailed, "unknown item")
		}
		if code := a.compoundFits(req.Op, i, it, s); code != 0 {
			return refuse(code, "the loader refused it")
		}
		job.queue = append(job.queue, &alchemyLoaded{bag: idx, item: it, slot: s})
	}
	if req.Op == AlchemyOpSplit {
		a.mu.Lock()
		a.gen++
		job.gen = a.gen
		a.jobs[charID] = job
		a.mu.Unlock()
		a.splitNext(sess, charID, job)
		return nil
	}
	res := &AlchemyResult{OK: true, Slot: job.queue[0].bag + AlchemyFirstBagSlot, Count: 1}
	err = a.compound(ctx, charID, job.queue, func(ctx context.Context, bag []inventory.Slot) error {
		if req.Op == AlchemyOpMakeStone {
			return a.makeStone(ctx, charID, job.queue[0], job.queue[1:])
		}
		return a.breakEquipment(ctx, charID, bag, job.queue[0])
	})
	return a.compoundReply(sess, charID, req.Op, res, err)
}

// compoundFits is each operation's loader: 0, or the refusal.
func (a *alchemist) compoundFits(op, i int, it *refdata.Item, s inventory.Slot) int {
	switch op {
	case AlchemyOpSplit:
		if itemKind(it, 3, 3, 11, 4) {
			return 0
		}
	case AlchemyOpMakeStone:
		if i == 0 && itemKind(it, 3, 3, 11, 3) || i > 0 && itemKind(it, 3, 3, 11, 5) {
			return 0
		}
	case AlchemyOpBreak:
		switch {
		case i > 0 || !isEquipment(it):
			return compoundErrWrongStuff
		case s.Creator == inventory.AutoGear:
			// Round 1181 (OURS): free gear is not a source of materials.
			return compoundErrWrongStuff
		case itemKind(it, 3, 1, 13, -1):
			return compoundErrAvatar
		case timeLimited(it):
			return compoundErrDevilSpirit
		}
		for _, o := range alchemyOptions(s.MagParams, a.Options) {
			switch o.Tag {
			case alchemy.TagNoRep:
				return compoundErrNoRepair
			case alchemy.TagRepair:
				return compoundErrHonour
			}
		}
		return 0
	}
	return compoundErrWrongStuff
}

// compoundReply sends an operation's outcome: done, a refusal's code, or a
// cancel when an item moved or a write failed (nothing was spent).
func (a *alchemist) compoundReply(sess *gateway.Session, charID int64, op int, res *AlchemyResult, err error) error {
	var code compoundCode
	switch {
	case err == nil:
	case errors.As(err, &code):
		res = &AlchemyResult{Code: uint16(code)}
	case errors.Is(err, inventory.ErrNoRoom):
		res = &AlchemyResult{Code: compoundErrNoRoom}
	case errors.Is(err, errAlchemyMoved):
		res = &AlchemyResult{OK: true, Cancelled: true}
	default:
		res = &AlchemyResult{Code: compoundErrFailed}
	}
	a.debug("alchemy compound", "character_id", charID, "op", op, "slot", res.Slot, "count", res.Count, "code", res.Code, "err", err)
	return alchemySend(sess, op, res)
}

// compound runs one step as one transaction, with the loaded slots checked
// inside it.
func (a *alchemist) compound(ctx context.Context, charID int64, used []*alchemyLoaded, step func(context.Context, []inventory.Slot) error) error {
	return txn.For(a.Inv).Run(ctx, func(ctx context.Context) error {
		bag, err := a.Inv.List(ctx, charID)
		if err != nil {
			return err
		}
		if !loadedUnchanged(bag, used) {
			return errAlchemyMoved
		}
		return step(ctx, bag)
	})
}

// splitNext splits the job's first stack and leaves the rest to the next tick.
func (a *alchemist) splitNext(sess *gateway.Session, charID int64, job *alchemyJob) {
	a.mu.Lock()
	if a.jobs[charID] != job {
		a.mu.Unlock()
		return // cancelled
	}
	if len(job.queue) == 1 {
		delete(a.jobs, charID)
	}
	a.mu.Unlock()
	drop := func() {
		a.mu.Lock()
		if a.jobs[charID] == job {
			delete(a.jobs, charID)
		}
		a.mu.Unlock()
	}
	if ent, ok := a.Hub.EntityBySession(sess.ID()); !ok || ent.CharacterID != charID {
		drop()
		return
	}
	l := job.queue[0]
	err := a.compound(context.Background(), charID, job.queue[:1], func(ctx context.Context, bag []inventory.Slot) error {
		return a.split(ctx, charID, bag, l)
	})
	if err != nil {
		drop()
	}
	_ = a.compoundReply(sess, charID, job.op, &AlchemyResult{OK: true, Slot: l.bag + AlchemyFirstBagSlot, Count: uint32(l.slot.Quantity)}, err)
	if err != nil || len(job.queue) == 1 {
		return
	}
	job.queue = job.queue[1:]
	alchemyAfter(AlchemyDelay, func() { a.splitNext(sess, charID, job) })
}

// recipePart is one (Param_k, Desc_k) of a material or tablet.
type recipePart struct {
	code  string
	count int
}

func recipeParts(it *refdata.Item) []recipePart {
	var out []recipePart
	for k, code := range [4]string{it.Desc1, it.Desc2, it.Desc3, it.Desc4} {
		n := [4]uint32{it.Param1, it.ReinforceRate1, it.ReinforceRate2, it.ReinforceRate3}[k]
		if code = strings.TrimSpace(code); code != "" && !strings.EqualFold(code, "xxx") && int32(n) > 0 {
			out = append(out, recipePart{code, int(n)})
		}
	}
	return out
}

// alchemyItem finds a reference item by its code, an error when there is none.
func (a *alchemist) alchemyItem(ctx context.Context, code string) (*refdata.Item, error) {
	byCode, ok := a.Items.(itemByCode)
	if !ok {
		return nil, errors.New("alchemy: the item table cannot be searched by code")
	}
	if code == "" { // an import without the column; some rows have no code
		return nil, refdata.ErrItemNotFound
	}
	it, err := byCode.GetItemByCode(ctx, code)
	if err == nil && it == nil {
		err = refdata.ErrItemNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("alchemy: %q: %w", code, err)
	}
	return it, nil
}

// rondo finds the bag's stacks of a Rondo, or refuses when they hold less
// than need. The caller spends them after its grants, as the server does.
func (a *alchemist) rondo(ctx context.Context, charID int64, bag []inventory.Slot, code string, need int64) (func(context.Context) error, error) {
	it, err := a.alchemyItem(ctx, code)
	if err != nil {
		return nil, err
	}
	var have int64
	for _, s := range bag {
		if s.ItemID == it.ID {
			have += int64(s.Quantity)
		}
	}
	if have < need {
		return nil, compoundCode(compoundErrNoRondo)
	}
	return func(ctx context.Context) error {
		left := need
		for _, s := range bag {
			if s.ItemID != it.ID || left == 0 {
				continue
			}
			n := min(left, int64(s.Quantity))
			if err := a.Inv.RemoveItem(ctx, charID, s.Index, int(n)); err != nil {
				return err
			}
			left -= n
		}
		return nil
	}, nil
}

func (a *alchemist) split(ctx context.Context, charID int64, bag []inventory.Slot, l *alchemyLoaded) error {
	parts := recipeParts(l.item)
	if len(parts) == 0 {
		return compoundCode(compoundErrFailed)
	}
	spend, err := a.rondo(ctx, charID, bag, rondoMaterials, (l.item.AlchemyPrice()/1000+1)*int64(l.slot.Quantity))
	if err != nil {
		return err
	}
	// The room (0x508950): four slots, one fewer for a product that joins a
	// stack, more for one that fills several.
	need := 4
	type grant struct {
		id    int64
		count int
	}
	var grants []grant
	for _, p := range parts {
		it, err := a.alchemyItem(ctx, p.code)
		if err != nil {
			return err
		}
		total, most := p.count*l.slot.Quantity, max(1, it.MaxStack)
		if total > most {
			need += total / most
		} else {
			for _, s := range bag {
				if s.ItemID == it.ID && s.Quantity+total <= most {
					need--
					break
				}
			}
		}
		grants = append(grants, grant{it.ID, total})
	}
	if need > len(stallEmptySlots(ctx, a.Inv, charID)) {
		return compoundCode(compoundErrNoRoom)
	}
	for _, g := range grants {
		if err := a.Inv.AddItem(ctx, charID, g.id, g.count); err != nil {
			return err
		}
	}
	if err := a.Inv.RemoveItem(ctx, charID, l.bag, l.slot.Quantity); err != nil {
		return err
	}
	return spend(ctx)
}

func (a *alchemist) makeStone(ctx context.Context, charID int64, tablet *alchemyLoaded, elements []*alchemyLoaded) error {
	parts := recipeParts(tablet.item)
	if len(parts) == 0 {
		return compoundCode(compoundErrFailed)
	}
	from := make([]int, len(parts))
	for k, p := range parts {
		from[k] = -1
		for _, e := range elements {
			if e.item.CodeName == p.code && e.slot.Quantity >= p.count {
				from[k] = e.bag
				break
			}
		}
		if from[k] < 0 {
			return compoundCode(compoundErrMismatch)
		}
	}
	stone, err := a.alchemyItem(ctx, strings.TrimSpace(tablet.item.Desc5))
	if err != nil {
		return err
	}
	if len(stallEmptySlots(ctx, a.Inv, charID)) == 0 {
		return compoundCode(compoundErrNoRoom)
	}
	if err := a.grantStone(ctx, charID, stone, stone.ReinforceRate1); err != nil {
		return err
	}
	for k, p := range parts {
		if err := a.Inv.RemoveItem(ctx, charID, from[k], p.count); err != nil {
			return err
		}
	}
	return a.Inv.RemoveItem(ctx, charID, tablet.bag, 1)
}

// grantStone gives one stone. A magic or attribute stone's assimilation is
// one of the nonzero bytes of words, evenly.
func (a *alchemist) grantStone(ctx context.Context, charID int64, it *refdata.Item, words ...uint32) error {
	inst, err := inventory.FreshInstance(ctx, nil, nil, it.ID)
	if err != nil {
		return err
	}
	if itemKind(it, 3, 3, 11, 1) || itemKind(it, 3, 3, 11, 2) {
		var levels []uint8
		for _, w := range words {
			for ; w != 0; w >>= 8 {
				if b := uint8(w); b != 0 {
					levels = append(levels, b)
				}
			}
		}
		if len(levels) > 0 {
			inst.OptLevel = levels[alchemyRand.Intn(len(levels))]
		}
	}
	return a.Inv.AddItemInstance(ctx, charID, it.ID, 1, inst)
}

// The divisors by degree, 1..12 (READ, the constants of 0x50a5b0).
var (
	breakElementDivisor = [12]float64{75, 140, 215, 290, 365, 458, 551, 660, 776, 903, 1035, 1180}
	breakStoneDivisor   = [12]float64{18750, 34950, 53700, 72340, 91150, 114280, 137690, 164830, 193830, 225240, 258180, 294706}
	breakElements       = [4]string{"EARTH", "WATER", "FIRE", "WIND"}
)

// breakYield is what a broken piece rolls. V is its price and D its degree's
// divisor:
//   - an ordered pair of different elements, trunc(((15 + rand % 6) / 100 +
//     0.025 plus) V / D) + 1 of each; then a second pair, drawn again, with
//     10 + rand % 6 and 0.02;
//   - trunc((5 + rand % 6) V / 100 / D) attribute stones, two at most, and
//     that times the piece's blue options for the magic stones. That the
//     factor is the number of options is INFERRED.
func breakYield(price int64, degree, plus, options int, r alchemy.Rand) (elements [4]int, attr, magic int) {
	v := float64(price)
	d := degree - 1
	for _, p := range [2]struct{ base, perPlus float64 }{{15, 0.025}, {10, 0.02}} {
		i := r.Intn(12)
		first, second := i/3, i%3
		if second >= first {
			second++
		}
		for _, k := range [2]int{first, second} {
			share := (p.base+float64(r.Intn(6)))/100 + p.perPlus*float64(plus)
			elements[k] += int(share*v/breakElementDivisor[d]) + 1
		}
	}
	attr = min(2, int(float64(5+r.Intn(6))*v/100/breakStoneDivisor[d]))
	magic = min(2, int(float64(5+r.Intn(6))*float64(options)*v/100/breakStoneDivisor[d]))
	return elements, attr, magic
}

func (a *alchemist) breakEquipment(ctx context.Context, charID int64, bag []inventory.Slot, l *alchemyLoaded) error {
	degree := (l.item.ItemClass-1)/3 + 1
	if l.item.ItemClass < 1 || degree > len(breakElementDivisor) {
		return compoundCode(compoundErrFailed)
	}
	spend, err := a.rondo(ctx, charID, bag, rondoEquipment, l.item.AlchemyPrice()/20000+1)
	if err != nil {
		return err
	}
	elements, attr, magic := breakYield(l.item.AlchemyPrice(), degree, int(l.slot.OptLevel), len(l.slot.MagParams), alchemyRand)
	for k, n := range elements {
		if n == 0 {
			continue
		}
		it, err := a.alchemyItem(ctx, fmt.Sprintf("ITEM_ETC_ARCHEMY_ELEMENT_%s_%02d", breakElements[k], degree))
		if err != nil {
			return err
		}
		if err := a.Inv.AddItem(ctx, charID, it.ID, n); err != nil {
			return err
		}
	}
	if t := levelDrops.Load(); t != nil {
		for i := 0; i < attr+magic; i++ {
			drawn := t.Stone(i >= attr, degree, alchemyRand)
			if drawn == nil {
				continue
			}
			it, err := a.Items.GetItem(ctx, drawn.ID)
			if err != nil {
				return err
			}
			if err := a.grantStone(ctx, charID, it, it.ReinforceRate1, it.ReinforceRate2); err != nil {
				return err
			}
		}
		if grade := t.ElixirGrade(l.item.Rarity, (l.item.ItemClass-1)%3+1, int(l.slot.OptLevel)); grade > 0 {
			it, err := a.advancedElixir(ctx, l.item, degree, grade)
			if err != nil {
				return err
			}
			if it != nil {
				if err := a.Inv.AddItem(ctx, charID, it.ID, 1); err != nil {
					return err
				}
			}
		}
	}
	if err := spend(ctx); err != nil {
		return err
	}
	return a.Inv.RemoveItem(ctx, charID, l.bag, l.slot.Quantity)
}

// advancedElixir is the recipe (3/3/10/4) of a grade for a piece: its degree,
// its kind, regular or sealed as the piece is. nil for none.
func (a *alchemist) advancedElixir(ctx context.Context, piece *refdata.Item, degree, grade int) (*refdata.Item, error) {
	all, ok := a.Items.(StackCatalogue)
	if !ok {
		return nil, nil
	}
	items, err := all.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	rarity, suffix := 1, "_A_"
	if piece.Rarity == 2 || piece.Rarity == 6 {
		rarity = 2
	}
	if grade == 2 {
		suffix = "_B_"
	}
	for _, it := range items {
		if itemKind(it, 3, 3, 10, 4) && it.ItemClass == degree && it.Rarity == rarity &&
			strings.HasSuffix(it.CodeName, suffix+strconv.Itoa(degree)) && elixirSuits(it, piece.TypeID3) {
			return it, nil
		}
	}
	return nil, nil
}

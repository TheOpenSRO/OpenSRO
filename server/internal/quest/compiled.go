package quest

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"io"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The compiled quests (round 785): 154 quests are C++ classes in
// SR_GameServer.exe, CQNO_<CODE>, whose DeclareQuestContent (vtable slot 55)
// fills the quest object with literals instead of calling the Lua host
// functions. This reads that setup from a decompilation of the operator's own
// binary (the project's Ghidra dump, `funcs_*.c`: "===FUNC=== <addr>
// CQNO_<CODE>::DeclareQuestContent ..." blocks) -- the same fields the Lua
// path fills, at the quest object's offsets.
//
// What each store means (docs/protocol/quests.md, "Compiled quests"):
//
//	param_1[0xc2] |= mask          the QSC_* condition flags (2 QUEST, 1 LEVEL)
//	param_1[0xc2] + 0x23           required level (= questdata col 3, MEASURED)
//	param_1[0xc2] + 4              the level condition's second value (Lua +0x820)
//	param_1[0xc4] + 8 + 4i         the quest NPCs (LuaQuestInsertNpc's list; READ by
//	                               npcspawn/questtalk.go's census, round 727)
//	FUN_00401fc0("NPC_...")        pushed in order: the NPCs visited, the last of them
//	                               where the player reports (see ApplyCompiled)
//	FUN_00401fc0("QNO_...")        a prerequisite; param_1[0x150] = n: n of them
//	param_1[0x126 + i]             quest NPC i's greeting (SN_NPC_*_QS)
//	param_1[0x130 + k]             the menu text at key k: the builder's 0x40-byte
//	                               block order, READ in InsertQuestMenuStringList
//	                               0x86c4b0 (menuKeys below)
//	FUN_009dd2bc(size) ... FUN_009173b0()  one mission object; its class is its size
//
// The mission classes, by allocation size (MEASURED across the Europe chain's
// classes against their objective texts):
//
//	0x152 kill:    +9 type 2, +0xd text, +0x15 n, +0x19+4i mob, +0x149 count
//	0x25a gather:  +9 type 1, +0x15 NPC, +0x19 n, +0x1d+4i mob, +0x14d+4i rate
//	               (a float constant), +0x23d count, +0x241 item
//	0xa7 dialog:   +9 type 6, +0x15 NPC, +0x1e talk
//	0x121 deliver: +9 type 3, +0x15 NPC, +0x1a count, +0x42 item, +0xc0 talk
//
// Any other mission class leaves the quest unplayable (its Unhandled names it).

// menuKeys is the builder's per-NPC block, by 4-byte slot (READ, 0x86c4b0
// and the disassembly of its tail, 0x86c820..0x86c978).
var menuKeys = []string{
	"BASIC_MENUSTRING_REQUEST_ACCEPT_QUEST",   // +0x00
	"BASIC_MENUSTRING_AT_ACCEPT",              // +0x04
	"BASIC_MENUSTRING_AT_DENY",                // +0x08
	"BASIC_MENUSTRING_NOT_ACHIEVED",           // +0x0c
	"BASIC_MENUSTRING_ACHIEVED",               // +0x10
	"BASIC_MENUSTRING_NOT_ACHIEVED2",          // +0x14
	"BASIC_MENUSTRING_INVENTORY_FULL",         // +0x18
	"BASIC_MENUSTRING_CONTENT_STRING",         // +0x1c
	"BASIC_MENUSTRING_GREETING",               // +0x20
	"BASIC_MENUSTRING_ACHIEVED_NOW",           // +0x24
	"BASIC_MENUSTRING_ABORT_BY_LEVELUP",       // +0x28
	"BASIC_MENUSTRING_COUNT_LIMIT",            // +0x2c
	"BASIC_MENUSTRING_TIME_LIMIT_AUTO_ABORT",  // +0x30
	"BASIC_MENUSTRING_MIDDLE_ACHIEVED",        // +0x34
	"BASIC_MENUSTRING_ACCEPT_AFTER_ONE_CLEAR", // +0x38
	"BASIC_MENUSTRING_NOT_PARTY",              // +0x3c
}

// CompiledSetup is what one DeclareQuestContent sets.
type CompiledSetup struct {
	Code      string
	Mask      int
	Level     int
	LevelArg2 int
	Limit     int
	Divide    int
	DiffStr   bool
	QuestNPCs []string
	Pushed    []string // NPC pushes, in order
	Addr      uint32   // the function's address and size, for deps
	Size      int
	Deps      []string
	DepCount  int
	// Title is the berserk rank paid (readTitle), 0 for none.
	Title int
	// The start test's other lists (readDeps), nil until read.
	UnderWay, NotDone, AnyOf []string
	Greetings                map[int]string
	Menu                     map[int]string
	Missions                 []compiledMission
	Unhandled                []string
}

type compiledMission struct {
	size   int
	fields map[int]string // offset -> raw value (a "string" literal, a number, or a uVar name)
	order  []int
	index  int
	floats map[string]float64
	// loop is the counter a loop builds several missions with.
	loop string
}

// clone is the mission as far as it is filled.
func (cm *compiledMission) clone() *compiledMission {
	c := *cm
	c.fields = maps.Clone(cm.fields)
	c.order = slices.Clone(cm.order)
	return &c
}

var (
	reFunc     = regexp.MustCompile(`^===FUNC=== ([0-9a-f]+) C(Q[A-Z0-9_]+)::DeclareQuestContent\b(?:.*\bsize=(\d+))?`)
	reNextFunc = regexp.MustCompile(`^===FUNC=== `)
	reMask     = regexp.MustCompile(`\*\(uint \*\)param_1\[0xc2\] = \*\(uint \*\)param_1\[0xc2\] \| (0x[0-9a-f]+|\d+);`)
	reCond     = regexp.MustCompile(`\(param_1\[0xc2\] \+ (0x[0-9a-f]+|\d+)\) = (0x[0-9a-f]+|\d+);`)
	reLimit    = regexp.MustCompile(`\(\(int\)param_1 \+ 0x2d\) = (0x[0-9a-f]+|\d+);`)
	// reDivide is the divide type at the quest's +0x2e (a byte, or a word
	// whose low byte it is); reDiffStr the condition block's +0x1d.
	reDivide  = regexp.MustCompile(`\(\(int\)param_1 \+ 0x2e\) = (0x[0-9a-f]+|\d+);`)
	reDiffStr = regexp.MustCompile(`\(param_1\[0xc2\] \+ 0x1d\) = (0x[0-9a-f]+|\d+);`)
	reQNPC    = regexp.MustCompile(`\(param_1\[0xc4\] \+ (0x[0-9a-f]+|\d+)\) = "([A-Z0-9_]+)";`)
	rePush    = regexp.MustCompile(`FUN_00401fc0\("([A-Z0-9_]+)",`)
	reSlot    = regexp.MustCompile(`param_1\[(0x[0-9a-f]+)\] = \(int\)"([A-Za-z0-9_]+)";`)
	reSlotNum = regexp.MustCompile(`param_1\[(0x[0-9a-f]+)\] = (0x[0-9a-f]+|\d+);`)
	reAlloc   = regexp.MustCompile(`FUN_009dd2bc\((0x[0-9a-f]+|\d+)`)
	reEnd     = regexp.MustCompile(`FUN_009173b0\(`)
	reField   = regexp.MustCompile(`\(\(int\)(puVar\d+) \+ (0x[0-9a-f]+|\d+)\) = ([^;]+);`)
	reIdx     = regexp.MustCompile(`\((puVar\d+) \+ 2\) = (\d+);`)
	reWord    = regexp.MustCompile(`\*\(undefined\d \*\)\(puVar\d+ \+ (0x[0-9a-f]+|\d+)\) = ([^;]+);`) // 4-byte steps
	reArr     = regexp.MustCompile(`(puVar\d+)\[(0x[0-9a-f]+|\d+)\] = ([^;]+);`)
	// reLoop is the index a loop's counter gives, reBranch a branch on it.
	reLoop   = regexp.MustCompile(`\(puVar\d+ \+ 2\) = \(char\)(\w+);`)
	reBranch = regexp.MustCompile(`^\s*(?:if \((\w+) == |case )(0x[0-9a-f]+|\d+)(?:\) \{|:)`)
	// The class or a mission kept in a local of its own (QNO_TQ_BAEKRYOUNG_17,
	// round 1038).
	reSelf     = regexp.MustCompile(`^\s*(local_\w+) = param_1;`)
	reOwn      = regexp.MustCompile(`^\s*(local_\w+) = \(undefined4 \*\)FUN_009dd2bc\(`)
	reFloatVar = regexp.MustCompile(`(uVar\d+) = _DAT_([0-9a-f]+);`)
)

func num(s string) int {
	s = strings.TrimSpace(s)
	v, err := strconv.ParseInt(s, 0, 64)
	if err != nil {
		return 0
	}
	return int(v)
}

// ParseDecomp reads every CQNO_*::DeclareQuestContent body in r. dataFloat
// answers a float constant's value by its virtual address (the exe's .rdata;
// nil leaves rates unknown, read as 100).
func ParseDecomp(r io.Reader, dataFloat func(va uint32) (float64, bool)) map[string]*CompiledSetup {
	out := map[string]*CompiledSetup{}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 1<<20), 1<<24)
	var cur *CompiledSetup
	var mis, base *compiledMission // base: a loop's mission before its branches
	var made []*compiledMission    // the branches' own
	floatVars := map[string]float64{}
	var self, own *regexp.Regexp // the locals reSelf and reOwn name
	for sc.Scan() {
		line := sc.Text()
		if m := reFunc.FindStringSubmatch(line); m != nil {
			addr, _ := strconv.ParseUint(m[1], 16, 32)
			cur = &CompiledSetup{Code: m[2], Addr: uint32(addr), Size: num(m[3]), Greetings: map[int]string{}, Menu: map[int]string{}}
			out[cur.Code] = cur
			mis, base, made = nil, nil, nil
			floatVars = map[string]float64{}
			self, own = nil, nil
			continue
		}
		if reNextFunc.MatchString(line) {
			cur, mis, base, made = nil, nil, nil, nil
			continue
		}
		if cur == nil {
			continue
		}
		if m := reSelf.FindStringSubmatch(line); m != nil {
			self = regexp.MustCompile(`\b` + m[1] + `\b`)
		} else if self != nil {
			line = self.ReplaceAllString(line, "param_1")
		}
		if m := reOwn.FindStringSubmatch(line); m != nil {
			own = regexp.MustCompile(`\b` + m[1] + `\b`)
		} else if own != nil {
			line = own.ReplaceAllString(line, "puVar0")
		}
		if m := reFloatVar.FindStringSubmatch(line); m != nil && dataFloat != nil {
			va, _ := strconv.ParseUint(m[2], 16, 32)
			if f, ok := dataFloat(uint32(va)); ok {
				floatVars[m[1]] = f
			}
		}
		if mis != nil {
			// Round 819: a quest-specific helper (0x24 bytes, e.g. the temple
			// quests' QNO_TQ_BAEKRYOUNG_10) can be allocated before the
			// mission: the mission is the LAST allocation before
			// FUN_009173b0 (MEASURED: 24 quests filed their mission as class
			// 0x24 before).
			if m := reAlloc.FindStringSubmatch(line); m != nil {
				mis, base, made = &compiledMission{size: num(m[1]), fields: map[int]string{}}, nil, nil
				continue
			}
			// The NPC list's pushes can stand behind such a helper too
			// (QNO_CH_HWAN_1_4_1; round 1037).
			if m := rePush.FindStringSubmatch(line); m != nil && strings.HasPrefix(m[1], "NPC_") {
				cur.Pushed = append(cur.Pushed, m[1])
				continue
			}
			if m := reLoop.FindStringSubmatch(line); m != nil {
				mis.loop = m[1]
				continue
			}
			// One loop makes several missions, a branch each (round 1037).
			if m := reBranch.FindStringSubmatch(line); m != nil && mis.loop != "" && (m[1] == "" || m[1] == mis.loop) {
				if base == nil {
					base = mis
				}
				mis = base.clone()
				mis.index = num(m[2])
				made = append(made, mis)
				continue
			}
			if reEnd.MatchString(line) {
				if made == nil {
					made = []*compiledMission{mis}
				}
				for _, b := range made {
					b.floats = floatVars
					b.share(made)
					cur.Missions = append(cur.Missions, *b)
				}
				mis, base, made = nil, nil, nil
				continue
			}
			if m := reIdx.FindStringSubmatch(line); m != nil {
				mis.index = num(m[2])
				continue
			}
			if m := reField.FindStringSubmatch(line); m != nil {
				off := num(m[2])
				if _, seen := mis.fields[off]; !seen {
					mis.order = append(mis.order, off)
				}
				mis.fields[off] = strings.TrimSpace(m[3])
				continue
			}
			if m := reWord.FindStringSubmatch(line); m != nil {
				mis.fields[num(m[1])*4] = strings.TrimSpace(m[2])
				continue
			}
			if m := reArr.FindStringSubmatch(line); m != nil {
				off := num(m[2]) * 4
				if _, seen := mis.fields[off]; !seen {
					mis.order = append(mis.order, off)
				}
				mis.fields[off] = strings.TrimSpace(m[3])
				continue
			}
			continue
		}
		switch {
		case reAlloc.MatchString(line):
			m := reAlloc.FindStringSubmatch(line)
			mis = &compiledMission{size: num(m[1]), fields: map[int]string{}}
		case reMask.MatchString(line):
			cur.Mask |= num(reMask.FindStringSubmatch(line)[1])
		case reCond.MatchString(line):
			m := reCond.FindStringSubmatch(line)
			switch num(m[1]) {
			case 0x23:
				cur.Level = num(m[2])
			case 4:
				cur.LevelArg2 = num(m[2])
			}
		case reLimit.MatchString(line):
			cur.Limit = num(reLimit.FindStringSubmatch(line)[1])
		case reDivide.MatchString(line):
			cur.Divide = num(reDivide.FindStringSubmatch(line)[1]) & 0xff
		case reDiffStr.MatchString(line):
			cur.DiffStr = num(reDiffStr.FindStringSubmatch(line)[1]) != 0
		case reQNPC.MatchString(line):
			cur.QuestNPCs = append(cur.QuestNPCs, reQNPC.FindStringSubmatch(line)[2])
		case rePush.MatchString(line):
			s := rePush.FindStringSubmatch(line)[1]
			if strings.HasPrefix(s, "NPC_") {
				cur.Pushed = append(cur.Pushed, s)
			} else if strings.HasPrefix(s, "Q") {
				cur.Deps = append(cur.Deps, s)
			}
		case reSlot.MatchString(line):
			m := reSlot.FindStringSubmatch(line)
			slot := num(m[1])
			switch {
			case slot >= 0x126 && slot < 0x130:
				cur.Greetings[slot-0x126] = m[2]
			case slot >= 0x130 && slot < 0x130+len(menuKeys):
				cur.Menu[slot-0x130] = m[2]
			}
		case reSlotNum.MatchString(line):
			m := reSlotNum.FindStringSubmatch(line)
			if num(m[1]) == 0x150 {
				cur.DepCount = num(m[2])
			}
		}
	}
	return out
}

func unquote(v string) (string, bool) {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "(int)")
	v = strings.TrimPrefix(v, "(char *)")
	if len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"' {
		return v[1 : len(v)-1], true
	}
	return "", false
}

// The mission's own word that it ends the quest and pays, by class: set, the
// NPC it is done at pays; clear, the player reports back to the last NPC of
// the list (READ round 1037: QNO_EU_CONS_2 sets it, QNO_CH_POTION_2, whose
// text says to report back, does not).
const (
	deliverPays = 0x110
	dialogPays  = 0x6a
)

// pays is whether cm ends the quest where it is done.
func (cm *compiledMission) pays() bool {
	switch cm.size {
	case 0x121:
		return num(cm.fields[deliverPays]) != 0
	case 0xa7:
		return num(cm.fields[dialogPays]) != 0
	}
	return false
}

// share gives cm the fields that stand behind the loop's branches, which the
// decompiler files under one of them; never the paying word.
func (cm *compiledMission) share(made []*compiledMission) {
	for _, o := range made {
		for off, v := range o.fields {
			if _, ok := cm.fields[off]; !ok && off != deliverPays && off != dialogPays {
				cm.fields[off] = v
			}
		}
	}
}

// mission turns a compiled mission object into a Mission; false when its
// class is not one of the four modelled.
func (cm compiledMission) mission() (Mission, bool) {
	m := Mission{Index: cm.index, Type: num(cm.fields[9]), MonsterClass: -1}
	m.Text, _ = unquote(cm.fields[0xd])
	str := func(off int) string { s, _ := unquote(cm.fields[off]); return s }
	switch cm.size {
	case 0x152: // kill
		n := num(cm.fields[0x15])
		for i := 0; i < max(n, 1); i++ {
			if s := str(0x19 + 4*i); s != "" {
				m.Targets = append(m.Targets, s)
			}
		}
		m.Count = num(cm.fields[0x149])
	case 0x25a: // gather from monster
		m.NPC = str(0x15)
		n := num(cm.fields[0x19])
		for i := 0; i < max(n, 1); i++ {
			if s := str(0x1d + 4*i); s != "" {
				m.Targets = append(m.Targets, s)
				rate := 100.0
				if v, ok := cm.floats[strings.TrimSpace(cm.fields[0x14d+4*i])]; ok {
					rate = v
				}
				m.Rates = append(m.Rates, rate)
			}
		}
		m.Count = num(cm.fields[0x23d])
		m.Item = str(0x241)
		// +0x249, 1 from the constructor: 0 makes it a gather the client is
		// not told of (round 1035).
		if v, set := cm.fields[0x249]; set && num(v) == 0 {
			m.Aux = true
		}
	case 0x26: // change an item (round 1035): +0x15 from, +0x19 count, +0x1d into
		m.Count = max(num(cm.fields[0x19]), 1)
		m.Item = str(0x1d)
	case 0x71: // items from an NPC: +0x1d count, +0x45 item
		m.NPC = str(0x15)
		m.Count = num(cm.fields[0x1d])
		m.Item = str(0x45)
		m.Aux = true
	case 0x7e: // catch a monster: +0x15 NPC, +0x1d count, +0x45 the item it takes
		m.NPC = str(0x15)
		m.Count = 1
	case 0x1e: // wait
		m.Count = 1
	case 0x1d: // another quest: +0x19 its code
		m.Quest = str(0x19)
	case 0xa7: // dialog
		m.NPC = str(0x15)
		if s := str(0x1e); s != "" {
			m.Talk = []string{s}
		}
	case 0x121: // deliver
		m.NPC = str(0x15)
		cnt := num(cm.fields[0x1a])
		if it := str(0x42); it != "" {
			m.Deliver = []ItemCount{{Code: it, Count: max(cnt, 1)}}
		}
		if s := str(0xc0); s != "" {
			m.Talk = []string{s}
		}
	default:
		return m, false
	}
	return m, true
}

// The start test's prerequisite lists by their offset in the quest object
// (s:0x9262a0, READ round 1035).
const (
	depsDone     = 0x408 // each completed
	depsServer   = 0x420 // completed for the server only (status 5; one quest, kept as completed)
	depsUnderWay = 0x430 // each under way
	depsNotDone  = 0x440 // none completed
	depsAny      = 0x450 // one completed
)

// readDeps sorts cs.Deps into the lists the function pushes them to: after a
// quest code's push the list's own address is taken (the decompiler drops
// it). Without the exe every one counts as completed, as before.
func (cs *CompiledSetup) readDeps(x *exeImage) {
	if x == nil || cs.Size <= 0 || len(cs.Deps) == 0 {
		return
	}
	code := x.at(cs.Addr, cs.Size)
	if code == nil {
		return
	}
	var done, under, not, anyOf []string
	found := 0
	for i := 0; i+5 <= len(code); i++ {
		if code[i] != 0x68 {
			continue
		}
		dep := x.str(binary.LittleEndian.Uint32(code[i+1:]))
		if !hasString(cs.Deps, dep) {
			continue
		}
		list := 0
		for j := i + 5; j+4 <= len(code) && j < i+80 && list == 0; j++ {
			switch v := int(binary.LittleEndian.Uint32(code[j:])); v {
			case depsDone, depsServer, depsUnderWay, depsNotDone, depsAny:
				list = v
			}
		}
		switch list {
		case depsDone, depsServer:
			done = append(done, dep)
		case depsUnderWay:
			under = append(under, dep)
		case depsNotDone:
			not = append(not, dep)
		case depsAny:
			anyOf = append(anyOf, dep)
		default:
			continue
		}
		found++
	}
	if found != len(cs.Deps) {
		return
	}
	cs.Deps, cs.UnderWay, cs.NotDone, cs.AnyOf = done, under, not, anyOf
	if len(under) > 0 {
		// +0x150 counts the lists' pushes together (EASTEU_3's 1 of 2).
		cs.DepCount = 0
	}
}

// paySlots is how far a quest class's pay function stands behind its
// DeclareQuestContent in the vtable (slots 103 and 55, READ round 1037).
const paySlots = 103 - 55

// readTitle finds the berserk rank the class's own pay function gives: the
// four last Hwan quests call the player's +0x314 (LuaSetHwanLevel's) with
// their number (READ, s:0x8f89a1 and s:0x905d51; EU_HWAN_2_6 shares the
// second, which the vtable tells).
func (cs *CompiledSetup) readTitle(x *exeImage) {
	if x == nil || cs.Addr == 0 {
		return
	}
	at := bytes.Index(x.b, binary.LittleEndian.AppendUint32(nil, cs.Addr))
	if at < 0 || at+4*paySlots+4 > len(x.b) {
		return
	}
	pay := binary.LittleEndian.Uint32(x.b[at+4*paySlots:])
	var code []byte
	for n := 0x600; n >= 0x40 && code == nil; n -= 0x40 {
		code = x.at(pay, n)
	}
	if end := bytes.Index(code, []byte{0xcc, 0xcc}); end >= 0 {
		code = code[:end] // the padding behind the function
	}
	// mov eax, [edx+0x314]; push level
	call := []byte{0x8b, 0x82, 0x14, 0x03, 0, 0, 0x6a}
	if i := bytes.Index(code, call); i >= 0 && i+len(call) < len(code) {
		cs.Title = int(code[i+len(call)])
	}
}

// visited is the NPC a talk or delivery naming npc is done at: npc, unless
// the list of the NPCs to visit has others only (QNO_WC_POTION_4 names its
// own giver; the list and the talk say the merchant in Donwhang).
func (cs *CompiledSetup) visited(npc string) string {
	if n := len(cs.Pushed); n > 0 && !hasString(cs.Pushed, npc) {
		return cs.Pushed[n-1]
	}
	return npc
}

// ApplyCompiled fills q from a compiled setup.
func ApplyCompiled(q *Quest, cs *CompiledSetup) {
	q.Source = SourceCompiled
	q.Race = -1
	if q.Menus == nil {
		q.Menus = map[string][]MenuText{}
	}
	q.ConditionMask = cs.Mask
	q.HwanLevel = cs.Title
	if q.Level == 0 {
		q.Level = cs.Level
	}
	q.LevelArg2 = cs.LevelArg2
	q.AchievementLimit = cs.Limit
	q.DivideType = cs.Divide
	q.DifferentString = cs.DiffStr
	q.QuestNPCs = append([]string(nil), cs.QuestNPCs...)
	// The first quest NPC offers; the last of the list pays, but for a
	// mission that pays where it is done (READ round 1037: the talks and
	// the report-back texts agree for every class).
	if len(cs.QuestNPCs) > 0 {
		q.StartNPCs = []string{cs.QuestNPCs[0]}
		q.CompleteNPCs = []string{cs.QuestNPCs[0]}
	}
	if n := len(cs.Pushed); n > 0 {
		q.CompleteNPCs = []string{cs.Pushed[n-1]}
		if len(cs.QuestNPCs) == 0 {
			q.StartNPCs = []string{cs.Pushed[n-1]}
		}
	}
	missions := cs.Missions
	for _, cm := range cs.Missions {
		if !cm.pays() {
			continue
		}
		if npc, ok := unquote(cm.fields[0x15]); ok {
			q.CompleteNPCs = []string{cs.visited(npc)}
		}
		if cm.loop != "" {
			// One of the loop's talks ends the quest; the others are only
			// conversation (QNO_RM_OLDWOMAN_4; not kept).
			missions = []compiledMission{cm}
		}
	}
	q.UnderWay = append([]string(nil), cs.UnderWay...)
	q.NotDone = append([]string(nil), cs.NotDone...)
	q.RequiresAny = append([]string(nil), cs.AnyOf...)
	if cs.DepCount > 0 && cs.DepCount < len(cs.Deps) {
		q.RequiresAny = append([]string(nil), cs.Deps...)
	} else {
		q.Requires = append([]string(nil), cs.Deps...)
	}
	start := ""
	if len(q.StartNPCs) > 0 {
		start = q.StartNPCs[0]
	}
	for i, npc := range cs.QuestNPCs {
		if g, ok := cs.Greetings[i]; ok {
			q.Menus[npc] = append(q.Menus[npc], MenuText{Key: "BASIC_MENUSTRING_GREETING", Text: g})
		}
	}
	for k := 0; k < len(menuKeys); k++ {
		text, ok := cs.Menu[k]
		if !ok || start == "" {
			continue
		}
		q.Menus[start] = append(q.Menus[start], MenuText{Key: menuKeys[k], Text: text})
	}
	q.Missions = nil
	for _, cm := range missions {
		m, ok := cm.mission()
		if m.Type == MissionDialog || m.Type == MissionDeliverItem {
			m.NPC = cs.visited(m.NPC)
		}
		if !ok {
			q.Unhandled = append(q.Unhandled, "compiled mission class 0x"+strconv.FormatInt(int64(cm.size), 16))
			m.Type = -1
		}
		q.Missions = append(q.Missions, m)
	}
	// The complete NPC's ACHIEVED line, when the block named it only at the
	// start NPC: the last mission's talk (the dialogue's own line, as the
	// Lua dialogue quests have it).
	if c := q.CompleteNPC(); c != "" && c != start && q.MenuText(c, "BASIC_MENUSTRING_ACHIEVED") == "" {
		for i := len(q.Missions) - 1; i >= 0; i-- {
			if len(q.Missions[i].Talk) > 0 {
				q.Menus[c] = append(q.Menus[c], MenuText{Key: "BASIC_MENUSTRING_ACHIEVED", Text: q.Missions[i].Talk[0]})
				break
			}
		}
		if t := q.MenuText(start, "BASIC_MENUSTRING_ACHIEVED"); t != "" && q.MenuText(c, "BASIC_MENUSTRING_ACHIEVED") == "" {
			q.Menus[c] = append(q.Menus[c], MenuText{Key: "BASIC_MENUSTRING_ACHIEVED", Text: t})
		}
	}
}

// ExeFloat returns a reader of 4-byte float constants in a PE image by
// virtual address (the gather rates' _DAT_ constants).
func ExeFloat(exe []byte) func(va uint32) (float64, bool) {
	if len(exe) < 0x40 {
		return nil
	}
	pe := int(binary.LittleEndian.Uint32(exe[0x3c:]))
	if pe+24 > len(exe) {
		return nil
	}
	nsec := int(binary.LittleEndian.Uint16(exe[pe+6:]))
	optSize := int(binary.LittleEndian.Uint16(exe[pe+20:]))
	base := binary.LittleEndian.Uint32(exe[pe+24+28:])
	type sec struct{ va, vsz, raw, rsz uint32 }
	var secs []sec
	o := pe + 24 + optSize
	for i := 0; i < nsec && o+40 <= len(exe); i++ {
		secs = append(secs, sec{binary.LittleEndian.Uint32(exe[o+12:]), binary.LittleEndian.Uint32(exe[o+8:]),
			binary.LittleEndian.Uint32(exe[o+20:]), binary.LittleEndian.Uint32(exe[o+16:])})
		o += 40
	}
	return func(va uint32) (float64, bool) {
		for _, s := range secs {
			if va >= base+s.va && va+4 <= base+s.va+s.rsz {
				off := int(s.raw + va - base - s.va)
				if off+4 <= len(exe) {
					return float64(math.Float32frombits(binary.LittleEndian.Uint32(exe[off:]))), true
				}
			}
		}
		return 0, false
	}
}

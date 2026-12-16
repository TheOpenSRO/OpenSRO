package systems

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// WHY THIS EXISTS, and why it took three attempts.
//
// Three times now a mechanic has been recovered from the binary, implemented
// faithfully, tested, and then never called: mana.RegenPerTick (players stopped
// healing), the real monster drop tables (every kill rolled a placeholder for
// five days), and skill.WithdrawCost. Each was found by accident.
//
// unwired_test.go catches the PACKAGE-level version. It cannot catch these,
// because the packages are imported -- only the function is orphaned.
//
// TWO GREP-BASED RULES WERE TRIED AND BOTH FAILED, which is why this parses:
//
//  1. "flag exported funcs whose doc comment claims recovery" found ZERO and
//     missed the known positive: skill.WithdrawCost's comment is four
//     paragraphs of derivation that never uses the word "recovered".
//  2. "flag exported funcs with no reference outside their own file" reported
//     252 of 548, because a function called by its neighbour twenty lines down
//     is still called. Fixing that gave 70 -- but it STILL missed
//     WithdrawCostForLevels, because `grep` counts the name in its own doc
//     comment as a use.
//
// An AST walk has neither problem: ast.Ident nodes are code, comments are not
// part of the expression tree at all.

// decodeSurfaceNote explains the one exclusion that is not a judgement call.
const decodeSurfaceNote = "Decode* in internal/session is the wire-decoding surface: " +
	"the Godot client consumes those messages over the socket, so nothing in Go calls them"

// knownOrphans are exported functions deliberately kept without a caller, each
// with the reason. An entry here is a claim that the code is knowledge rather
// than a gap -- the same contract as unwired_test.go's parked list.
var knownOrphans = map[string]string{
	// Round 949: the UI hook's report (0x0145) is the client's message
	// (client/scripts/net/ui_hook_net.gd writes it); the server only reads
	// it (DecodeReport). EncodeReport states the layout in Go for the tests.
	"EncodeReport": "round 949: uihook.EncodeReport is the client's 0x0145 stated in Go; the Godot client writes it, the server's tests use it.",
	// Round 906: the control API.
	"Unwrap":     "round 906: control.stateWriteError.Unwrap is the errors package's interface (errors.Is / errors.As call it), so no Go code names it.",
	"FieldNames": "round 906: settings.FieldNames is the registry's field names in their stable order, for a tool or test that lists them; the API answers with Fields().",
	// Round 905: the client derives the device id (client/scripts/net/
	// device_id.gd); the server only receives one. FromToken states the
	// derivation in Go for the shared test vector.
	"FromToken": "round 905: the client's device id derivation, stated in Go; device/device_test.go checks the vector the client test checks too.",
	// Round 904: the rules moved into the settings registry.
	"Advance": "round 904: gameworld.Clock.Advance is the tests' manual clock; leveldata.Table.Advance is the uncapped form the tests use -- " +
		"the server gains EXP through leveldata.AdvanceCapped (session.advanceExp, the -level-cap setting).",
	"CanCreate": "round 904: the engine's fixed creator level (party.MinCreatorLevel, CheckCanCreate); the server reads " +
		"settings.PartyCreateMinLevel, whose default it is, through session.canCreateParty; cmd/swarm's test still uses it.",
	// Round 897: the job-PvP refusal with murder off, the form the round
	// 802-844 tables test; the server calls AttackCodeWith.
	"AttackCode": "round 897: jobs.AttackCodeWith with Murder{} -- the job-PvP tables' form; session/jobpvp.go calls AttackCodeWith.",
	// Round 872: the Test Items NPC's action lines (OpNpcActionDef) and
	// request (OpNpcAction): the Godot client decodes the one and sends the
	// other, so in Go only the golden-bytes tests use these two.
	"DecodeActions": "round 872: OpNpcActionDef's decoder, the client's side; testnpc/action_test.go and session/fgwreset_test.go.",
	"EncodeAction":  "round 872: OpNpcAction's encoder, the client's side; testnpc/action_test.go and session/fgwreset_test.go.",
	// Round 869: the game worlds' seams for the lanes after W1 -- the
	// doors' placements once their source is found (SetZonePlaces; OPEN),
	// W2's registry rows (Word) -- and the tests' clock. (W3's gate calls
	// RegisterPortal / UnregisterPortal.)
	"SetZonePlaces": "internal/gameworld/manager.go",
	"Word":          "internal/registry/registry.go",
	"NewFakeClock":  "internal/gameworld/clock.go",
	// Round 869 lane W2: the in-memory registry's lease, which the cluster
	// tests shorten (a process runs on the default or PostgreSQL's).
	"SetLease": "internal/registry/cluster.go",
	// Round 860 lane E: 0x304E kind 4's decoder; the Godot client decodes the
	// message over the socket, so only the golden-bytes test calls it in Go.
	"ForcedGraduationLevel": "round 865: the 41 / 61 floors named by their role (0x7476's forced graduation); the handler tests them through MeetsMembershipLevel, academy_test.go holds the two together.",
	"OffsetOf":              "round 865: persistence's column catalogue (the recovered struct offsets), read by its own tests; persistence left the parked list for AcademySchema.",
	"ColumnAt":              "round 865: the reverse of OffsetOf, the same catalogue, read by its own tests.",
	"DecodeHwan":            "round 860: 0x304E kind 4 (violet hwan orbs) wire decoder, the client's side; hwan860_test.go checks EncodeHwan with it. Also this test's positive CONTROL since round 895 -- see TestOrphanDetectorIgnoresComments.",
	"DecodeSkillPoints":     "round 895: 0x304E kind 2 (the skill points after a withdrawal's refund) wire decoder, the client's side; skillwithdraw895_test.go checks the handler's bytes with it.",
	// Round 858: the metrics package's world collector implements
	// prometheus.Collector; the registry calls these at every scrape.
	"Collect":  "round 858: prometheus.Collector, called by the metrics registry at scrape time (internal/metrics/game.go).",
	"Describe": "round 858: prometheus.Collector, called by the metrics registry at registration (internal/metrics/game.go).",
	// Round 858: cmd/server opens its pools named (txn.OpenNamedPool); the
	// unnamed OpenPool is the tests' (pool "db").
	"OpenPool": "round 858: the store tests' pool; cmd/server uses OpenNamedPool for the metrics' pool label.",
	// Round 838: the stall decorations (session/stalldeco.go). The premium
	// packages' BFI1 entry reaches the stall through 0x7160's override
	// (round 839 reads it at the open); GrantStallDecoration is kept for a
	// grant without that question.
	"GrantStallDecoration": "round 838: the BFI1 composite entry's grant (pc+0x21d4), for the premium packages; the 0x7160 override serves the stall (round 839).",
	// Round 838: the UQL1 grant's completion count for quest 224 -- OpenSRO
	// does not run that quest.
	"UseQuestGrant": "round 838: UseQuestByCompositeItem (0x4f0f70) for quest 224, CQSP_ALL_POTION_3, which OpenSRO does not run.",
	// The timed-job package's recovered layout (round 274), wired from round
	// 838 for its Store only; the getter map and the countdown are knowledge.
	"Countdown":     "round 274: CTJ_PenaltyKeeper's countdown expiry (timedjob); the penalty jobs are not modelled.",
	"GetterSlotFor": "round 274: the _ADDTIMEDJOB argument -> getter slot map (timedjob), knowledge of the persisted record.",
	// Round 812: the navigation mesh's in-memory constructor.
	"NewWorld": "round 812: navmesh.NewWorld builds a World from regions already in memory for the tests (the server opens an export with navmesh.Open).",
	// Round 799: the job formulas the trade (round 801) and the job death
	// (round 802) call; recovered and tested here first (internal/jobs).
	"PutOldJob": "round 799: jobs.MemStore.PutOldJob seeds a previous-job row in tests; retail's writer of _OldTrijob is not known (docs/protocol/jobs.md).",
	// Round 795: the COS (internal/cos). The client's kind byte is the
	// client's own mapping (c:0x9a1900), kept beside the server's for the
	// tests and the docs; 0x30C9 type 2 is the bag-size change the
	// extension's pet buff sends, not built (its slot count is OPEN); the
	// three SummonKindIs* are round 289's reading of CheckCanSummonCOS's
	// switch, superseded by checkCanSummon's kinds and kept with their test.
	"ClientKind":        "round 795: cos.ClientKind, the client's COS kind byte (c:COSDataMgr::FUN_009a1900); the client computes it, the Go tests check the mapping.",
	"InventoryUpdate":   "round 795: cos.InventoryUpdate, 0x30C9 type 2 -- a COS bag's new size, sent by the pet-bag extension's buff, which is not built (its slot count is OPEN).",
	"SummonKindIsCart":  "round 289: CheckCanSummonCOS's cart cases, superseded by session.checkCanSummon (round 795); kept with its test as the record of the switch.",
	"SummonKindIsPet":   "round 289: CheckCanSummonCOS's pet cases, superseded by session.checkCanSummon (round 795).",
	"SummonKindIsGuild": "round 289: CheckCanSummonCOS's guild case; the guild soldier is not built.",
	// Round 789: the asset packs' Go side (docs/protocol/asset_packs.md).
	"Which":  "round 789: assetfs.View.Which, the \"which layer serves this path\" lookup the rules name; pk2list -which prints every layer through WhichAll, and the tests check Which.",
	"Folder": "round 789: pk2test.Folder, the synthetic-archive builder's folder node; only tests build archives.",
	// Round 789: the spawn record's avatar block on its own, the reader of
	// the avatar golden vectors (session/avatar_golden_test.go); the server
	// writes the block through pcspawn.Append and reads it through Decode.
	"ReadAvatarBlock": "round 789: pcspawn's avatar block alone, read by the golden test that pins it with the client (avatar_golden.json); Decode reads it inside a whole record.",
	// Round 788: the server answers OpLogin through its one LoginService
	// (session.LoginHandlerFor); LoginHandler(store) is the old signature,
	// kept for the many session tests that log in through it.
	"LoginHandler": "round 788: session.LoginHandlerFor on a LoginService of its own, for tests and tools; the server wires LoginHandlerFor(loginService).",
	// Round 788 lane R: the retail client connection past the handshake, the
	// Go stand-in for sro_client that drives retailsrv's gateway and agent.
	"DialClient":   "round 788: retailgw.ClientConn, the client side of the retail framing past the handshake; retailsrv_test.go and servercodec_test.go log in through it as sro_client does.",
	"ReadIdentity": "round 788: retailgw.ClientConn's wait for a server's 0x2001; retailsrv_test.go checks GatewayServer / AgentServer with it.",
	// Round 788: the Go twin of the Godot client's RetailGatewayClient.resubmit
	// and keep_alive, which the title calls; RunLogin (the transcripts'
	// reference and cmd/retailgw login) stops at a refusal and is too short-
	// lived to need a keep-alive.
	"Resubmit":  "round 788: 0x6102 again on the open gateway connection, the twin of RetailGatewayClient.resubmit (the title's retry); retailgw.",
	"KeepAlive": "round 788: the 0x2002 frame, the twin of RetailGatewayClient.keep_alive (READ 0x4cf990); RunLogin never idles 5 s.",
	"Messages": "round 768: the client's outcome decode (UI_REINFORCERR FUN_00592650). The server never sends that byte -- " +
		"its reply carries success and destroyed, and the client builds the byte from the old and new item " +
		"(docs/protocol/alchemy.md, \"Round 768\") -- so it is the client half's specification, kept beside the codes it names; tested.",
	// Round 749: the hub's clock, swapped only by the session tests and the
	// crowd bench (a simulated second); production keeps time.Now.
	"SetClock": "round 749: world.Hub's clock for the mover tests and crowd736_bench_test.go's simulated seconds; production uses time.Now.",
	// Round 732: the tooltip's (+x%) and the instance stats, READ from the
	// client (0x66c5b0, 0x8bd980); the Go mirror of
	// client/scripts/items/item_quality.gd, which the tooltip calls. Server
	// combat applying the plus is an OPEN follow-up (docs/rounds/r732.md).
	"FloatStat":         "round 732: the client's fractional instance stat (c:0x8bd980), the GD mirror's test anchor; quality_test.go.",
	"IntStat":           "round 732: the client's whole-number instance stat (c:0x8bdb75), the GD mirror's test anchor; quality_test.go.",
	"QualityDurability": "round 732: the durability line's (+x%) (c:0x66d316), the GD mirror's test anchor; quality_test.go.",
	"QualityRangeFloat": "round 732: a reinforce range line's (+x%) (c:0x66dc12), the GD mirror's test anchor; quality_test.go.",
	"QualityRangeInt":   "round 732: an attack range line's (+x%) (c:0x66c5b0), the GD mirror's test anchor; quality_test.go.",
	"QualitySingle":     "round 732: a one-value line's (+x%) (c:0x66cd4a), the GD mirror's test anchor; quality_test.go.",
	// Round 710: the party API published for the next party lanes (the round-709
	// plan in docs/protocol/party_protocol.md, "Implementation lanes"). Each is
	// golden-tested against client/scripts/net/fixtures/party or in party_test.go.
	"SetAfterCommitHookForTest": "round 743: txn's fault hook, an error answered after a successful commit; the pick-up and trade tests drive the commit-then-error path through it.",
	"PartyByID":                 "round 710: lane S3 finds the party behind a match entry; party_test.go.",
	"DecodeItemNotice":          "round 712: the 0x3068 reader as c:0x873990 reads it (the class from the item's TypeIDs), for the client lane's tests; golden-tested.",
	"SingleSpawn": "round 708: the retail 0x3015 payload (record + spawn-type byte). OpenSRO's NPCs are all in the " +
		"world before any player, so a player always meets them in a group spawn and the server never sends this " +
		"(docs/protocol/npc_spawn.md); kept with its golden test so both sides hold the layout.",
	"EncodeEntered": "round 737: OpEntityEntered is no longer sent -- the players in view arrive as retail's " +
		"0x3015 / group spawns (docs/protocol/pc_spawn.md) -- but the client still decodes the payload from an " +
		"older server, and the golden tests that pin it for client/scripts/net/world_test.gd encode it with this.",
	"HeadingOf": "round 708: the client's heading of a spawn's angle (FUN_009c3a70 + FUN_009c40b0), the READ " +
		"chain written down and tested end to end (TestWireAngleRoundTrip, TestCardinalAngles); the server sends " +
		"the angle, the client applies it.",
	"NestRadians": "round 708: Nest_Hatch's conversion of wInitialDir; the server sends the nest's u16 unchanged " +
		"(the chain's round trip is the identity, TestWireAngleRoundTrip), so only the test runs it.",
	"WireAngleOf": "round 708: FUN_00488050's radians-to-u16; as NestRadians -- the round trip is the identity, " +
		"held by TestWireAngleRoundTrip, so the server sends wInitialDir as it is.",
	"NPCsInWindow": "round 708: how many NPC placements a window holds, for tests of the single-frame filing.",
	"DeathPenaltyFactorFor": "the per-cause EXP death penalty. Triaged out of the baseline in " +
		"round 351: cause 5 (the lesser, 20x branch) requires BOTH parties to be guilded -- " +
		"GObjPC::IsKilledByPlayer tests victim+0x1cbc and killer[0x72f], which are PARTY and " +
		"GUILD -- so it is a guild-war or siege death. OpenSRO has neither, and its only PvP is " +
		"a consensual duel, which duel.go declines to charge for because which death kind a duel " +
		"is has not been read. Unreachable until OpenSRO grows open-world PK, not forgotten.",
	// internal/ai, unparked in round 537 when session/monsterai.go began driving
	// the state machine behind -monster-ai. These are the recovered rules that
	// tick does not run yet, each with the item that will call it.
	"AttackIntervalRange": "the [min, max] window of a monster's attack interval, ReuseDelay + rand % " +
		"(J + 1) (ArmNextAttack 0x5619e0, round 259). The runtime arms the interval itself with " +
		"NextAttackInterval (round 894, the threat table's idle window); the window is knowledge the " +
		"tests hold, not a gap.",
	"SetBurnTable": "installs the 0xc63c94 word table burn's tick divides (round 659). The table " +
		"is read out of the operator's own server binary and is not copied into the repository " +
		"(docs/LEGAL.md); no loader supplies it yet, so a burn lands, shows and expires but deals 0 " +
		"a tick -- OPEN in docs/TODO.md.",
	"StateByBit": "the client-bit -> state lookup of the round-278 vocabulary. The server works in " +
		"skill codes and slots (StateByCode, SlotForBit); the client resolves bits itself " +
		"(StatusNet). Knowledge, not a gap; the tests hold the table to it.",
	"DwellRange": "the closed [min, max] of each AIState_DwellMs arm; the tick draws with " +
		"ai.DwellMs, and the tests hold every draw to this range. No item needs the range itself at " +
		"run time: knowledge, not a gap.",
	"WanderDistanceRange": "the closed 46..124 of PickWanderLeg's leg length; the tick draws with " +
		"ai.PickWanderLeg, and the tests hold the legs (and the AI tick's leg starts) to it. No item " +
		"needs the range itself at run time: knowledge, not a gap.",
	"HomingScatterRange": "the closed R/3 .. R/3 + trunc(R/3) band of MoveHome (round 535); the tick " +
		"draws with ai.HomeDestination, and the tests hold its destinations to this band. No item " +
		"needs the band itself at run time: knowledge, not a gap.",
	// internal/teleport, added in round 575. Round 576's session.TeleportHandler
	// calls the lookups and rules a gate's MOVE needs; what is left is the
	// destination LIST, which the client builds from its own copy of the tables
	// (UI_TELEPORT::FUN_006fd3e0 reads the client's link records,
	// teleport_network.md "The client's list, read"), so no server message
	// carries it yet. PointByBuildingCode left the list in round 686: the
	// return point resolves a race's gate by its code (session.returnPointFor).
	// Round 727: LinksFrom left the list -- the server gives a teleport NPC
	// id 8 when links leave its point (cmd/server/npcs.go).
}

// baseline is the set of orphans that existed when this detector was written.
// **These are NOT reviewed.** Listing one is not a claim that it is fine -- it
// is a claim that it is not NEW. The test's job is to stop the set growing
// silently, which is the failure it was built for; triaging the 46 is separate
// work and each line records where to look.
//
// Two classes were obvious on the first run and are worth naming here:
//
//   - CombatHandler and UseSkillHandler were superseded by the ...WithDrops
//     constructors added in round 332 when the real drop tables were wired.
//     cmd/server calls the new ones; these survive only in tests.
//   - NewRollingByte, NewPacketChecksum and DeriveSeed are the packet-security
//     primitives. Nothing calls them because session crypto is not implemented,
//     which PACKET_FORMAT.md's status list already states.
//
// Removing a line when its function gets wired (or deleted) is the point.
var baseline = map[string]string{
	"Accumulated":         "internal/combat/chancememory.go",
	"AreaTargetShare":     "internal/skillparam/paramblock.go",
	"ArmorClassOf":        "internal/equipment/defaultwear.go",
	"ArmourLossSlot":      "internal/durability/durability.go",
	"BonusTier":           "internal/equipment/itemset.go",
	"CanDeclareWar":       "internal/guild/war.go",
	"CanRequestAlliance":  "internal/guild/alliance.go",
	"CapDamage":           "internal/combat/combat.go",
	"CombatHandler":       "internal/session/combat.go",
	"DefaultWearFamily":   "internal/equipment/defaultwear.go",
	"DeriveSeed":          "internal/proto/security.go",
	"EquipmentHandler":    "internal/session/equipment.go",
	"EquippedIn":          "internal/session/world.go",
	"IntForMaxRatio":      "internal/combat/statratio.go",
	"IntLevelDamageRatio": "internal/combat/statratio.go",
	"NewPacketChecksum":   "internal/proto/security.go",
	"NewRollingByte":      "internal/proto/security.go",
	"NewTestSession":      "internal/gateway/gateway.go",
	"ReplyOpcode":         "internal/proto/opcodes.go",
	"SetBlocked":          "internal/account/memstore.go",
	"SetSecurity":         "internal/gateway/gateway.go",
	"SetsWorn":            "internal/equipment/itemset.go",
	"StrForMaxRatio":      "internal/combat/statratio.go",
	"StrLevelDamageRatio": "internal/combat/statratio.go",
	"TruncateForTest":     "internal/equipment/sqlstore.go",
	"UnpackTag":           "internal/combat/paramtags.go",
	"UseSkillHandler":     "internal/session/skill.go",
	"WorldHandler":        "internal/session/world.go",
}

type decl struct {
	name string
	pos  token.Pos
	file string
	pkg  string
}

// exportedOrphans parses the server tree and returns exported top-level funcs
// and methods that no other *code* refers to.
func exportedOrphans(t *testing.T) ([]decl, int) {
	t.Helper()
	root := filepath.Join(repoRoot(t), "server")
	fset := token.NewFileSet()

	var files []*ast.File
	var paths []string
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		// parser.SkipObjectResolution keeps this fast; comments are not
		// requested at all, which is the whole point.
		f, perr := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if perr != nil {
			return perr
		}
		files = append(files, f)
		paths = append(paths, path)
		return nil
	})
	if err != nil {
		t.Fatalf("parsing the server tree: %v", err)
	}
	if len(files) < 50 {
		t.Fatalf("only parsed %d files under %s; the walk is broken", len(files), root)
	}

	decls := map[string][]decl{}
	for i, f := range files {
		rel, _ := filepath.Rel(root, paths[i])
		pkg := filepath.Dir(rel)
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Name == nil {
				continue
			}
			// UNEXPORTED FUNCTIONS COUNT TOO, added round 353. Round 352 found
			// `wornBroken` -- an unexported helper encoding a recovered rule,
			// written and never called -- and this detector could not see it,
			// because it only walked exported declarations. That is the same
			// bug class it exists to catch, hiding one visibility level down.
			//
			// init and main are entry points the runtime calls, not orphans.
			if fd.Name.Name == "init" || fd.Name.Name == "main" {
				continue
			}
			decls[fd.Name.Name] = append(decls[fd.Name.Name],
				decl{name: fd.Name.Name, pos: fd.Name.Pos(), file: rel, pkg: pkg})
		}
	}

	// Every identifier the code actually mentions, excluding the declaration's
	// own name node.
	declPos := map[token.Pos]bool{}
	for _, ds := range decls {
		for _, d := range ds {
			declPos[d.pos] = true
		}
	}
	used := map[string]bool{}
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			id, ok := n.(*ast.Ident)
			if !ok || declPos[id.Pos()] {
				return true
			}
			if _, isDecl := decls[id.Name]; isDecl {
				used[id.Name] = true
			}
			return true
		})
	}

	var out []decl
	for name, ds := range decls {
		if used[name] {
			continue
		}
		out = append(out, ds[0])
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].pkg != out[j].pkg {
			return out[i].pkg < out[j].pkg
		}
		return out[i].name < out[j].name
	})
	return out, len(files)
}

func isDecodeSurface(d decl) bool {
	return strings.HasPrefix(d.name, "Decode") && d.pkg == filepath.Join("internal", "session")
}

// isParkedPackage reuses unwired_test.go's declaration rather than restating
// it. A package already explained as parked -- a recovered rule set with no
// system to attach to -- explains its functions too, so requiring a second
// reason per function would be noise, and a duplicate list would rot.
func isParkedPackage(d decl) bool {
	_, ok := parked[filepath.Base(d.pkg)]
	return ok && filepath.Dir(d.pkg) == "internal"
}

// The detector must not repeat the grep's mistake of counting a name in its own
// doc comment as a use. DecodeHwan is mentioned outside its tests in exactly
// one place besides its declaration -- the comment line above it -- and is
// called from nowhere else, so a comment-blind detector must report it and a
// comment-counting one cannot. (The control was WithdrawCostForLevels until
// round 895 wired the skill withdrawal up.)
func TestOrphanDetectorIgnoresComments(t *testing.T) {
	orphans, nfiles := exportedOrphans(t)
	t.Logf("parsed %d files, %d exported orphans", nfiles, len(orphans))

	found := false
	for _, d := range orphans {
		if d.name == "DecodeHwan" {
			found = true
		}
	}
	if !found {
		t.Error("DecodeHwan was not reported.\n" +
			"It is referenced only by its own doc comment, so either the detector is counting\n" +
			"comments as uses -- the exact bug this test exists to prevent -- or the function has\n" +
			"since been wired up, in which case remove it from knownOrphans and pick a new control.")
	}

	// And the opposite direction: something plainly called must not be reported.
	for _, d := range orphans {
		if d.name == "KillBase" || d.name == "MitigateDamage" {
			t.Errorf("%s reported as an orphan, but it is called; the detector is broken", d.name)
		}
	}
}

// Every exported function with no caller must be explained: either it is the
// wire-decoding surface, or it is declared in knownOrphans with a reason.
func TestEveryOrphanIsExplained(t *testing.T) {
	orphans, _ := exportedOrphans(t)
	for _, d := range orphans {
		if !ast.IsExported(d.name) {
			// An unexported function cannot be a package's public surface, so
			// none of the exemptions below can apply to it: it is either called
			// from its own package or it is dead. There were 296 of them and
			// exactly ONE orphan when this was added, and that one was deleted
			// rather than listed, so the invariant here is ZERO.
			t.Errorf("%s (%s) is unexported and nothing calls it.\n"+
				"Either it is dead code, or it is a recovered rule nobody wired -- which is how\n"+
				"wornBroken sat unused until round 352. Delete it or call it; there is no third\n"+
				"option for an unexported function, and no baseline for these.", d.name, d.file)
			continue
		}
		if isDecodeSurface(d) || isParkedPackage(d) {
			continue
		}
		if _, ok := baseline[d.name]; ok {
			continue
		}
		if reason, ok := knownOrphans[d.name]; ok {
			if strings.TrimSpace(reason) == "" {
				t.Errorf("%s is in knownOrphans with an empty reason", d.name)
			}
			continue
		}
		t.Errorf("%s (%s) is exported and nothing calls it.\n"+
			"This is the shape that hid the HP-regen rule, the real drop tables and the skill-reset\n"+
			"cost formula: recovered, implemented, tested, never called. Either wire it up, or add a\n"+
			"line to knownOrphans saying why it is knowledge rather than a gap.\n"+
			"(%s)", d.name, d.file, decodeSurfaceNote)
	}
}

// And the list must not rot: an entry that has since been wired should go.
func TestKnownOrphansHaveNoStaleEntries(t *testing.T) {
	orphans, _ := exportedOrphans(t)
	live := map[string]bool{}
	for _, d := range orphans {
		live[d.name] = true
	}
	for name := range knownOrphans {
		if !live[name] {
			t.Errorf("%s is listed in knownOrphans but something now calls it: remove the entry", name)
		}
	}
	for name := range baseline {
		if !live[name] {
			t.Errorf("%s is in the baseline but something now calls it (or it was deleted): remove the line", name)
		}
	}
}

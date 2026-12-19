package main

// A hunting bot's build: its race, weapon, stat points, masteries and
// skills, made from the database's own skills table (cmd/import-refdata
// wrote it from the operator's archive) and stored the way the server
// stores a character that earned them.
//
// READ (the server's rules this follows):
//   - Stat points: a level gives +1 Str, +1 Int and three points to spend
//     (leveldata.StatPointsPerLevel; character.StatGrowthPerLevel). A build
//     spends all of them on one stat.
//   - Masteries (session/skill.go, Mastery_LevelUp 0x0059c4e0): one mastery
//     may reach the character's level; China's total is at most 330,
//     Europe's at most 240 and at most twice the level. A character holds
//     only its race's masteries (skill/race.go).
//   - Skills (session.LearnSkillHandler): a row is learnable when its
//     ReqLearn_SP is above 0, its mastery is held at the row's level, its
//     race is the character's or 3, the level before it in its group is
//     known and its ReqLearn_Skill groups are known at their levels. The
//     server keeps a row for every level learnt.
//
// OURS: the list of builds (which weapon goes with which masteries), which
// of a build's skills the bot uses, and that a bot holds no spare skill
// points.

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/leveldata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/session"
)

// Weapon kinds: itemdata's TypeID4 of a weapon row, which is also what a
// skill row names in ReqCast_Weapon1/2 (MEASURED on the imported tables:
// SKILL_CH_SWORD_BASE_01 asks 2 or 3, the sword and the blade).
const (
	weaponSword     = 2
	weaponBlade     = 3
	weaponSpear     = 4
	weaponGlaive    = 5
	weaponBow       = 6
	weaponEUSword   = 7
	weaponTwoHanded = 8
	weaponAxe       = 9
	weaponWarlock   = 10
	weaponStaff     = 11
	weaponCrossbow  = 12
	weaponDagger    = 13
	weaponHarp      = 14
	weaponCleric    = 15
	weaponAny       = 255
)

// The skill rows' action kinds (the imported table's action_kind): 0 an
// attack on a target, 3 a cast (a buff, an imbue), 4 a passive.
const (
	actionAttack  = 0
	actionCast    = 3
	actionPassive = 4
)

// build is one way to make a character.
type build struct {
	Name   string
	Race   int
	Weapon int  // the weapon kind it holds
	Shield bool // a one-handed weapon with a shield
	// Masteries, the weapon's first. Each is raised as far as the level and
	// the race's total allow, in this order.
	Masteries []int64
	// Int: the stat points go on Int (a magic build); else on Str.
	Int bool
	// Armour is the armour family worn (equipment.Family*).
	Armour int
}

// builds are the builds bots are given (OURS): four of China, four of
// Europe.
var builds = []build{
	{Name: "blade and fire", Race: character.RaceChina, Weapon: weaponBlade, Shield: true, Masteries: []int64{257, 275, 274}, Armour: equipment.FamilyChinaArmor},
	{Name: "bow and fire", Race: character.RaceChina, Weapon: weaponBow, Masteries: []int64{259, 275, 274}, Armour: equipment.FamilyChinaProtector},
	{Name: "spear and lightning", Race: character.RaceChina, Weapon: weaponSpear, Masteries: []int64{258, 274, 273}, Int: true, Armour: equipment.FamilyChinaGarment},
	{Name: "glaive and fire", Race: character.RaceChina, Weapon: weaponGlaive, Masteries: []int64{258, 275, 274}, Armour: equipment.FamilyChinaArmor},
	{Name: "warrior", Race: character.RaceEurope, Weapon: weaponTwoHanded, Masteries: []int64{513, 518}, Armour: equipment.FamilyEuropeHeavy},
	{Name: "rogue", Race: character.RaceEurope, Weapon: weaponCrossbow, Masteries: []int64{515, 518}, Armour: equipment.FamilyEuropeLight},
	{Name: "wizard", Race: character.RaceEurope, Weapon: weaponStaff, Masteries: []int64{514, 518}, Int: true, Armour: equipment.FamilyEuropeRobe},
	{Name: "warrior with a shield", Race: character.RaceEurope, Weapon: weaponEUSword, Shield: true, Masteries: []int64{513, 518}, Armour: equipment.FamilyEuropeHeavy},
}

// buildsOf are the builds of a race.
func buildsOf(race int) []build {
	var out []build
	for _, b := range builds {
		if b.Race == race {
			out = append(out, b)
		}
	}
	return out
}

// stats are a build's Str and Int at a level: 20 each at level 1, +1 each a
// level, and the three points a level on the build's stat.
func (b build) stats(level int) (str, intel int) {
	grown := (level - 1) * character.StatGrowthPerLevel
	spent := (level - 1) * leveldata.StatPointsPerLevel
	str, intel = character.StartingStr+grown, character.StartingInt+grown
	if b.Int {
		return str, intel + spent
	}
	return str + spent, intel
}

// masteryLevels are the build's masteries at a level: each as high as the
// character's level and what the race's total leaves, in the build's order.
func (b build) masteryLevels(level int) map[int64]int {
	total := session.MasteryTotalCapChina
	if b.Race == character.RaceEurope {
		total = min(session.MasteryTotalCapEurope, 2*level)
	}
	out := map[int64]int{}
	for _, m := range b.Masteries {
		l := min(level, total)
		if l <= 0 {
			break
		}
		out[m] = l
		total -= l
	}
	return out
}

// skillRow is one row of the skills table, as far as a build needs it.
type skillRow struct {
	ID           int64
	Group        int64
	Code         string
	Level        int
	Mastery      int64
	MasteryLevel int
	LearnSP      int
	LearnRace    int
	Weapon1      int
	Weapon2      int
	Action       int
	Target       bool // needs a target
	Offensive    bool
	ReuseMs      int
	DuraMs       int64
	Buff         bool // the row's cbuf mark: a buff kept on the caster
	Req          [3][2]int64
}

// skillBook is the learnable rows of the skills table, by mastery and group.
type skillBook struct {
	byID      map[int64]*skillRow
	byMastery map[int64]map[int64][]*skillRow // mastery -> group -> rows by level
	// base are the plain attacks, by weapon kind.
	base map[int]int64
}

// loadSkillBook reads the skills table.
func loadSkillBook(ctx context.Context, db *sql.DB) (*skillBook, error) {
	rows, err := db.QueryContext(ctx, `SELECT id, group_id, basic_code, basic_level, mastery1, mastery_level1, req_learn_sp, req_learn_race,
		req_cast_weapon1, req_cast_weapon2, action_kind, target_required, offensive, reuse_delay_ms, dura_ms, cbuf,
		req_learn_skill1, req_learn_skill_level1, req_learn_skill2, req_learn_skill_level2, req_learn_skill3, req_learn_skill_level3
		FROM skills WHERE (mastery1 > 0 AND req_learn_sp > 0) OR basic_code LIKE 'SKILL\_%\_BASE\_01' OR basic_code = 'SKILL_PUNCH_01'`)
	if err != nil {
		return nil, fmt.Errorf("reading the skills table: %w", err)
	}
	defer rows.Close()
	var list []*skillRow
	for rows.Next() {
		var s skillRow
		if err := rows.Scan(&s.ID, &s.Group, &s.Code, &s.Level, &s.Mastery, &s.MasteryLevel, &s.LearnSP, &s.LearnRace,
			&s.Weapon1, &s.Weapon2, &s.Action, &s.Target, &s.Offensive, &s.ReuseMs, &s.DuraMs, &s.Buff,
			&s.Req[0][0], &s.Req[0][1], &s.Req[1][0], &s.Req[1][1], &s.Req[2][0], &s.Req[2][1]); err != nil {
			return nil, err
		}
		list = append(list, &s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return newSkillBook(list), nil
}

func newSkillBook(list []*skillRow) *skillBook {
	b := &skillBook{byID: map[int64]*skillRow{}, byMastery: map[int64]map[int64][]*skillRow{}, base: map[int]int64{}}
	for _, s := range list {
		b.byID[s.ID] = s
		if s.LearnSP <= 0 {
			if strings.HasSuffix(s.Code, "_BASE_01") {
				for _, w := range []int{s.Weapon1, s.Weapon2} {
					if w > 0 && w != weaponAny {
						if _, ok := b.base[w]; !ok {
							b.base[w] = s.ID
						}
					}
				}
			}
			continue
		}
		g := b.byMastery[s.Mastery]
		if g == nil {
			g = map[int64][]*skillRow{}
			b.byMastery[s.Mastery] = g
		}
		g[s.Group] = append(g[s.Group], s)
	}
	for _, g := range b.byMastery {
		for _, l := range g {
			sort.Slice(l, func(i, k int) bool { return l[i].Level < l[k].Level })
		}
	}
	return b
}

// uses reports whether a row can be cast holding the weapon kind: it asks
// for no weapon, or for this one.
func (s *skillRow) uses(weapon int, shield bool) bool {
	for _, w := range []int{s.Weapon1, s.Weapon2} {
		if w == weapon {
			return true
		}
	}
	return s.Weapon1 == weaponAny || s.Weapon1 == 0
}

// learnt is what a build knows at a level: the ids of every row learnt (each
// level of each group, as the server keeps them) and, by group, the highest
// row. A group is learnt as far as the mastery's level allows, a level at a
// time from the first; a row whose prerequisite groups are not known at
// their levels stops its group there. Groups that need a weapon the build
// does not hold are left out.
func (k *skillBook) learnt(b build, level int) (ids []int64, top map[int64]*skillRow) {
	masteries := b.masteryLevels(level)
	top = map[int64]*skillRow{}
	known := map[int64]int{} // group -> level known
	// Prerequisites can name a group of another mastery of the build, and one
	// learnt later in this walk: go round until nothing more is learnt.
	for changed := true; changed; {
		changed = false
		for _, m := range b.Masteries {
			ml := masteries[m]
			if ml <= 0 {
				continue
			}
			groups := k.byMastery[m]
			var gids []int64
			for g := range groups {
				gids = append(gids, g)
			}
			sort.Slice(gids, func(i, j int) bool { return gids[i] < gids[j] })
			for _, g := range gids {
				for _, s := range groups[g] {
					if s.Level != known[g]+1 {
						if s.Level > known[g]+1 {
							break
						}
						continue
					}
					if s.MasteryLevel > ml || (s.LearnRace != 3 && s.LearnRace != b.Race) || !s.uses(b.Weapon, b.Shield) {
						break
					}
					ok := true
					for _, req := range s.Req {
						if req[0] != 0 && int64(known[req[0]]) < req[1] {
							ok = false
						}
					}
					if !ok {
						break
					}
					known[g] = s.Level
					top[g] = s
					ids = append(ids, s.ID)
					changed = true
				}
			}
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids, top
}

// spent is the skill points the learnt rows cost.
func (k *skillBook) spent(ids []int64) int {
	n := 0
	for _, id := range ids {
		if s := k.byID[id]; s != nil {
			n += s.LearnSP
		}
	}
	return n
}

// usedSkill is a skill the bot's profile names.
type usedSkill struct {
	ID    int64
	Code  string
	Reuse float64 // seconds
}

// How many attack skills and buffs a bot's profile names (OURS).
const (
	maxAttackSkills = 4
	maxBuffs        = 6
	// imbueMark is in the code name of the China force imbues, which a row's
	// own columns do not tell from an attack on the caster: a cast with no
	// target that is marked offensive.
	imbueMark = "_GIGONGTA_"
)

// attackSkills are the attacks the bot uses, the strongest first: of each
// learnt group that is an attack on a target with the build's weapon, its
// highest row, ordered by the mastery level that row asks. The weapon's
// plain attack is not among them: the bot swings it by itself.
func attackSkills(b build, top map[int64]*skillRow) []usedSkill {
	var rows []*skillRow
	for _, s := range top {
		if s.Action != actionAttack || !s.Target || !s.Offensive {
			continue
		}
		// Only what the weapon in hand casts; a magic build also uses the
		// attacks that ask for no weapon (the force masteries' own).
		held := s.Weapon1 == b.Weapon || s.Weapon2 == b.Weapon
		if !held && !(b.Int && s.Weapon1 == weaponAny) {
			continue
		}
		rows = append(rows, s)
	}
	sort.Slice(rows, func(i, k int) bool {
		if rows[i].MasteryLevel != rows[k].MasteryLevel {
			return rows[i].MasteryLevel > rows[k].MasteryLevel
		}
		return rows[i].ID < rows[k].ID
	})
	var out []usedSkill
	for _, s := range rows {
		if len(out) == maxAttackSkills {
			break
		}
		out = append(out, usedSkill{ID: s.ID, Code: s.Code, Reuse: reuseSeconds(s)})
	}
	return out
}

// buffSkills are the buffs the bot keeps on itself: of each learnt group
// that is a cast with no target, lasts and is not an attack, its highest
// row; and the China imbue of the build's force mastery.
func buffSkills(b build, top map[int64]*skillRow) []usedSkill {
	var rows []*skillRow
	for _, s := range top {
		if s.Action != actionCast || s.Target {
			continue
		}
		imbue := strings.Contains(s.Code, imbueMark)
		if s.Offensive && !imbue {
			continue
		}
		if !imbue && !s.Buff && s.DuraMs <= 0 {
			continue
		}
		rows = append(rows, s)
	}
	sort.Slice(rows, func(i, k int) bool {
		ii, ki := strings.Contains(rows[i].Code, imbueMark), strings.Contains(rows[k].Code, imbueMark)
		if ii != ki {
			return ii
		}
		if rows[i].MasteryLevel != rows[k].MasteryLevel {
			return rows[i].MasteryLevel > rows[k].MasteryLevel
		}
		return rows[i].ID < rows[k].ID
	})
	var out []usedSkill
	imbues := 0
	for _, s := range rows {
		if len(out) == maxBuffs {
			break
		}
		if strings.Contains(s.Code, imbueMark) {
			// One imbue: the build's first force mastery's.
			if imbues > 0 || len(b.Masteries) < 2 || s.Mastery != b.Masteries[1] {
				continue
			}
			imbues++
		}
		out = append(out, usedSkill{ID: s.ID, Code: s.Code, Reuse: reuseSeconds(s)})
	}
	return out
}

func reuseSeconds(s *skillRow) float64 {
	if s.ReuseMs <= 0 {
		return 0
	}
	return float64(s.ReuseMs) / 1000
}

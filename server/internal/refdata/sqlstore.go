package refdata

import (
	"context"
	"database/sql"
	"fmt"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"

	"errors"
	_ "github.com/jackc/pgx/v5/stdlib" // driver registration ("pgx")
	"sync"
	"sync/atomic"
	"time"
)

const schema = `
CREATE TABLE IF NOT EXISTS items (
	id                BIGINT PRIMARY KEY,
	max_stack         INTEGER NOT NULL,
	req_str           INTEGER NOT NULL,
	req_int           INTEGER NOT NULL,
	item_class        INTEGER NOT NULL,
	two_handed        BOOLEAN NOT NULL,
	durability_min    DOUBLE PRECISION NOT NULL,
	durability_max    DOUBLE PRECISION NOT NULL,
	phys_defense_min  DOUBLE PRECISION NOT NULL,
	phys_defense_max  DOUBLE PRECISION NOT NULL,
	mag_defense_min   DOUBLE PRECISION NOT NULL,
	mag_defense_max   DOUBLE PRECISION NOT NULL,
	phys_attack_min   DOUBLE PRECISION NOT NULL,
	phys_attack_max   DOUBLE PRECISION NOT NULL,
	mag_attack_min    DOUBLE PRECISION NOT NULL,
	mag_attack_max    DOUBLE PRECISION NOT NULL,
	hit_rate_min      DOUBLE PRECISION NOT NULL,
	hit_rate_max      DOUBLE PRECISION NOT NULL,
	critical_min      DOUBLE PRECISION NOT NULL,
	critical_max      DOUBLE PRECISION NOT NULL
);
ALTER TABLE items ADD COLUMN IF NOT EXISTS type_id1 INTEGER NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS type_id2 INTEGER NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS type_id3 INTEGER NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS type_id4 INTEGER NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS country INTEGER NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS req_gender INTEGER NOT NULL DEFAULT 2;
ALTER TABLE items ADD COLUMN IF NOT EXISTS req_level_type1 INTEGER NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS req_level1 INTEGER NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS price BIGINT NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS sell_price BIGINT NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS block_ratio_min DOUBLE PRECISION NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS block_ratio_max DOUBLE PRECISION NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS reinforce_phys_min DOUBLE PRECISION NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS reinforce_phys_max DOUBLE PRECISION NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS reinforce_mag_min DOUBLE PRECISION NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS reinforce_mag_max DOUBLE PRECISION NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS set_id INTEGER NOT NULL DEFAULT 0;
-- The engine's item capability flags (itemdata columns 16, 17, 19). Default
-- TRUE, not false: an older import that never saw these columns must leave every
-- item unrestricted rather than silently forbidding trades on every row.
ALTER TABLE items ADD COLUMN IF NOT EXISTS can_trade BOOLEAN NOT NULL DEFAULT TRUE;
ALTER TABLE items ADD COLUMN IF NOT EXISTS can_sell BOOLEAN NOT NULL DEFAULT TRUE;
ALTER TABLE items ADD COLUMN IF NOT EXISTS can_drop BOOLEAN NOT NULL DEFAULT TRUE;
ALTER TABLE items ADD COLUMN IF NOT EXISTS req_level_type2 INTEGER NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS req_level2 INTEGER NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS req_level_type3 INTEGER NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS req_level3 INTEGER NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS req_level_type4 INTEGER NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS req_level4 INTEGER NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS repair_cost INTEGER NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS decay_time_ms INTEGER NOT NULL DEFAULT 0;
-- The weapon stats' per-instance high ends (round 244); zero on an older
-- import, which WeaponRange treats as "no hi end" and reads the lo alone.
ALTER TABLE items ADD COLUMN IF NOT EXISTS phys_attack_min_hi DOUBLE PRECISION NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS phys_attack_max_hi DOUBLE PRECISION NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS mag_attack_min_hi DOUBLE PRECISION NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS mag_attack_max_hi DOUBLE PRECISION NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS reinforce_phys_min_hi DOUBLE PRECISION NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS reinforce_phys_max_hi DOUBLE PRECISION NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS reinforce_mag_min_hi DOUBLE PRECISION NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS reinforce_mag_max_hi DOUBLE PRECISION NOT NULL DEFAULT 0;
-- The weapon's Range, itemdata column 94, world units (round 247).
ALTER TABLE items ADD COLUMN IF NOT EXISTS attack_range INTEGER NOT NULL DEFAULT 0;
-- An elixir's three packed reinforce success dwords, itemdata Param2/3/4
-- (round 262); BIGINT because the top byte can be set.
ALTER TABLE items ADD COLUMN IF NOT EXISTS reinforce_rate1 BIGINT NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS reinforce_rate2 BIGINT NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS reinforce_rate3 BIGINT NOT NULL DEFAULT 0;
-- The reuse cooltime group and delay (ms) from the item's COOLTIME descriptor
-- (round 263).
ALTER TABLE items ADD COLUMN IF NOT EXISTS cooltime_group BIGINT NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS cooltime_ms INTEGER NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS parry_ratio_min DOUBLE PRECISION NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS parry_ratio_max DOUBLE PRECISION NOT NULL DEFAULT 0;
-- CanUse, itemdata column 24 (round 489). Default TRUE for the same reason as
-- can_trade: an import that predates the column must leave every item usable
-- rather than refuse every potion.
ALTER TABLE items ADD COLUMN IF NOT EXISTS can_use BOOLEAN NOT NULL DEFAULT TRUE;
-- CanPick, itemdata column 21 (round 493). Default TRUE for the same reason:
-- an import that predates the column must leave every drop pickable.
ALTER TABLE items ADD COLUMN IF NOT EXISTS can_pick BOOLEAN NOT NULL DEFAULT TRUE;
-- CodeName, itemdata column 2 (round 497): the string GObjPC::CheckCanPickUp
-- compares to exempt ITEM_QNO_RM_ARCHEMY* from the quest-item pick exclusion.
-- Empty on an import that predates the column.
ALTER TABLE items ADD COLUMN IF NOT EXISTS code_name TEXT NOT NULL DEFAULT '';
-- CompositeDesc (round 632 review): a composite item's timed-job list.
ALTER TABLE items ADD COLUMN IF NOT EXISTS composite_desc TEXT NOT NULL DEFAULT '';
-- KeepingFee, itemdata column 30 (round 728): the warehouse's per-item
-- deposit fee. 0 on an import that predates the column.
ALTER TABLE items ADD COLUMN IF NOT EXISTS keeping_fee BIGINT NOT NULL DEFAULT 0;
-- The alchemy columns (round 768): CashItem (column 7), Param1/Param5
-- (118/126), Desc128_1/Desc128_4 (119/125), MaxMagicOptCount (158). Zero /
-- empty on an import that predates them.
ALTER TABLE items ADD COLUMN IF NOT EXISTS cash_item BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE items ADD COLUMN IF NOT EXISTS param1 BIGINT NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS param5 BIGINT NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS desc1 TEXT NOT NULL DEFAULT '';
ALTER TABLE items ADD COLUMN IF NOT EXISTS desc4 TEXT NOT NULL DEFAULT '';
ALTER TABLE items ADD COLUMN IF NOT EXISTS max_magic_options INTEGER NOT NULL DEFAULT 0;
-- The per-plus increments (round 769), itemdata columns 67, 70, 73, 78, 81,
-- 99, 104 and 115. Zero on an import that predates them.
ALTER TABLE items ADD COLUMN IF NOT EXISTS plus_inc_phys_def DOUBLE PRECISION NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS plus_inc_parry DOUBLE PRECISION NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS plus_inc_phys_absorb DOUBLE PRECISION NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS plus_inc_mag_def DOUBLE PRECISION NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS plus_inc_mag_absorb DOUBLE PRECISION NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS plus_inc_phys_atk DOUBLE PRECISION NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS plus_inc_mag_atk DOUBLE PRECISION NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS plus_inc_attack_rate DOUBLE PRECISION NOT NULL DEFAULT 0;
-- Rarity, _RefObjCommon column 15 (round 770). 0 on an older import.
ALTER TABLE items ADD COLUMN IF NOT EXISTS rarity INTEGER NOT NULL DEFAULT 0;
-- Param6, itemdata column 128 (round 786): a universal pill's zombie
-- strength. 0 on an older import.
ALTER TABLE items ADD COLUMN IF NOT EXISTS param6 BIGINT NOT NULL DEFAULT 0;
-- ChildItemCount, itemdata column 159 (round 789): a dress (3/1/13/2) that
-- takes an attachment. 0 on an older import.
ALTER TABLE items ADD COLUMN IF NOT EXISTS child_item_count INTEGER NOT NULL DEFAULT 0;
-- Desc2, itemdata column 121 (round 795): a ride scroll's owner-level list.
ALTER TABLE items ADD COLUMN IF NOT EXISTS desc2 TEXT NOT NULL DEFAULT '';
-- ReviveCost, itemdata column 28 (round 829): a broken item's flat restore
-- fee (refRecord +0xa8). 0 on an import that predates the column.
ALTER TABLE items ADD COLUMN IF NOT EXISTS revive_cost BIGINT NOT NULL DEFAULT 0;
-- The accessories' absorption ranges, itemdata columns 71/72 and 79/80
-- (round 838). 0 on an import that predates them.
ALTER TABLE items ADD COLUMN IF NOT EXISTS phys_absorb_min DOUBLE PRECISION NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS phys_absorb_max DOUBLE PRECISION NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS mag_absorb_min DOUBLE PRECISION NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS mag_absorb_max DOUBLE PRECISION NOT NULL DEFAULT 0;
-- OrgCodeName, itemdata column 4 (round 838): the gender switch tool's twin.
-- '' on an import that predates the column.
ALTER TABLE items ADD COLUMN IF NOT EXISTS org_code_name TEXT NOT NULL DEFAULT '';
-- A body armour piece's Strength and Intellect reinforce ranges, itemdata
-- columns 82/83 (PDStr) and 84/85 (MDInt), in tenths of a percent (round
-- 875). 0 on an import that predates them: the piece then adds nothing for
-- the wearer's Strength or Intellect.
ALTER TABLE items ADD COLUMN IF NOT EXISTS pd_str_min DOUBLE PRECISION NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS pd_str_max DOUBLE PRECISION NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS md_int_min DOUBLE PRECISION NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS md_int_max DOUBLE PRECISION NOT NULL DEFAULT 0;
-- MaxSockets, itemdata column 156 (round 1036). 0 on an older import.
ALTER TABLE items ADD COLUMN IF NOT EXISTS max_sockets INTEGER NOT NULL DEFAULT 0;
-- StoreFlags, itemdata column 19 (the packed 0x80/0x40 storage permission
-- bits). An older import has no value and keeps both bits set.
ALTER TABLE items ADD COLUMN IF NOT EXISTS store_flags INTEGER NOT NULL DEFAULT 192;
-- Desc128_3 and Desc128_5, itemdata columns 123 and 127 (round 1154). '' on
-- an older import.
ALTER TABLE items ADD COLUMN IF NOT EXISTS desc3 TEXT NOT NULL DEFAULT '';
ALTER TABLE items ADD COLUMN IF NOT EXISTS desc5 TEXT NOT NULL DEFAULT '';
-- The table's own price where the shop's differs (round 1154). 0: the same.
ALTER TABLE items ADD COLUMN IF NOT EXISTS table_price BIGINT NOT NULL DEFAULT 0;
-- GetItemByCode looks items up by code (composite review).
CREATE INDEX IF NOT EXISTS items_code_name_idx ON items (code_name);
-- The potion restore amounts. REAL and exported since the Param block was
-- decoded, and parsed by the CSV loader -- but there were no columns here, so
-- ImportItems dropped them and every potion failed useitem's "cannot be used"
-- guard on any SQL deployment. Found by the field-by-field round-trip audit in
-- roundtrip_test.go, 2026-09-15.
ALTER TABLE items ADD COLUMN IF NOT EXISTS restore_hp INTEGER NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS restore_hp_pct INTEGER NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS restore_mp INTEGER NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS restore_mp_pct INTEGER NOT NULL DEFAULT 0;

CREATE TABLE IF NOT EXISTS skills (
	id                  BIGINT PRIMARY KEY,
	group_id            BIGINT NOT NULL,
	basic_code          TEXT NOT NULL,
	basic_name          TEXT NOT NULL,
	basic_level         INTEGER NOT NULL,
	basic_chain_code    BIGINT NOT NULL,
	basic_recycle_cost  INTEGER NOT NULL,
	preparing_time_ms   INTEGER NOT NULL,
	casting_time_ms     INTEGER NOT NULL,
	action_duration_ms  INTEGER NOT NULL,
	reuse_delay_ms      INTEGER NOT NULL,
	cool_time_ms        INTEGER NOT NULL,
	flying_speed        DOUBLE PRECISION NOT NULL,
	interruptable       BOOLEAN NOT NULL,
	overlap             BOOLEAN NOT NULL,
	auto_attack_type    INTEGER NOT NULL,
	range_              INTEGER NOT NULL,
	consume_hp          INTEGER NOT NULL,
	consume_mp          INTEGER NOT NULL,
	req_learn_sp        INTEGER NOT NULL,
	req_learn_race      INTEGER NOT NULL,
	ui_skill_name       TEXT NOT NULL,
	mastery1            BIGINT NOT NULL DEFAULT 0,
	mastery_level1      INTEGER NOT NULL DEFAULT 0
);
-- Added after the skills table first shipped; ADD COLUMN IF NOT EXISTS migrates
-- databases created before mastery1/mastery_level1 existed.
ALTER TABLE skills ADD COLUMN IF NOT EXISTS mastery1 BIGINT NOT NULL DEFAULT 0;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS mastery_level1 INTEGER NOT NULL DEFAULT 0;
-- The real skill damage (the 'att' parameter) and hit count (the 'mc'
-- parameter). The first three shipped in the CSV and the in-memory store but
-- were never added here, so every SQL deployment silently dropped them on
-- import and fell back to the disclosed per-level stand-in. Fixed 2026-09-15.
ALTER TABLE skills ADD COLUMN IF NOT EXISTS attack_percent INTEGER NOT NULL DEFAULT 0;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS damage_min INTEGER NOT NULL DEFAULT 0;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS damage_max INTEGER NOT NULL DEFAULT 0;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS hit_count INTEGER NOT NULL DEFAULT 0;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS attack_type INTEGER NOT NULL DEFAULT 0;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS req_cast_weapon1 INTEGER NOT NULL DEFAULT 0;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS req_cast_weapon2 INTEGER NOT NULL DEFAULT 0;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS req_cast_list_count INTEGER NOT NULL DEFAULT 0;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS req_cast_list TEXT NOT NULL DEFAULT '';
ALTER TABLE skills ADD COLUMN IF NOT EXISTS req_cast_all BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS no_combat_param BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS zero_damage BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS floor_blow BOOLEAN NOT NULL DEFAULT FALSE;
-- The learn prerequisites, skilldata columns 40..45 (group id, level) x3; zero
-- on an older import, which means none.
ALTER TABLE skills ADD COLUMN IF NOT EXISTS req_learn_skill1 BIGINT NOT NULL DEFAULT 0;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS req_learn_skill_level1 BIGINT NOT NULL DEFAULT 0;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS req_learn_skill2 BIGINT NOT NULL DEFAULT 0;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS req_learn_skill_level2 BIGINT NOT NULL DEFAULT 0;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS req_learn_skill3 BIGINT NOT NULL DEFAULT 0;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS req_learn_skill_level3 BIGINT NOT NULL DEFAULT 0;
-- The flat HP/MP a self-heal restores to its caster (round 503); zero on an
-- older import, which means no heal.
ALTER TABLE skills ADD COLUMN IF NOT EXISTS self_heal_hp INTEGER NOT NULL DEFAULT 0;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS self_heal_mp INTEGER NOT NULL DEFAULT 0;
-- The cooldown group, Action_Overlap's high byte (round 504); zero on an older
-- import, which means no shared timer.
ALTER TABLE skills ADD COLUMN IF NOT EXISTS cooldown_group INTEGER NOT NULL DEFAULT 0;
-- The skill gate's motion-state refusals (round 607); zero on an older import,
-- which means none.
ALTER TABLE skills ADD COLUMN IF NOT EXISTS sit_gate INTEGER NOT NULL DEFAULT 0;
-- The buff and self-cast columns (round 616); zero on an older import, which
-- means an instant action with no buff, no ground cast and no marker.
ALTER TABLE skills ADD COLUMN IF NOT EXISTS action_kind INTEGER NOT NULL DEFAULT 0;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS target_required BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS target_land BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS target_self BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS target_ally BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS target_party BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS dura_ms INTEGER NOT NULL DEFAULT 0;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS cbuf BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS nbuf BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS bbuf BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS lnks BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS tele0 INTEGER NOT NULL DEFAULT 0;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS tele1 INTEGER NOT NULL DEFAULT 0;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS buff_params TEXT NOT NULL DEFAULT '';
ALTER TABLE skills ADD COLUMN IF NOT EXISTS lks2 BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS target_heal_hp INTEGER NOT NULL DEFAULT 0;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS target_heal_mp INTEGER NOT NULL DEFAULT 0;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS action_overlap BIGINT NOT NULL DEFAULT 0;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS ovl2 BIGINT NOT NULL DEFAULT 0;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS has_dttp BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS dttp0 BIGINT NOT NULL DEFAULT 0;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS dttp1 BIGINT NOT NULL DEFAULT 0;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS efr2 BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS offensive BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS msch1 BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS hide BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS skc_end INTEGER NOT NULL DEFAULT 0;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS basic_group TEXT NOT NULL DEFAULT '';
ALTER TABLE skills ADD COLUMN IF NOT EXISTS activity INTEGER NOT NULL DEFAULT 0;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS dtt BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS lnks_group BIGINT NOT NULL DEFAULT 0;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS lnks_max BIGINT NOT NULL DEFAULT 0;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS efr3 BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS qest BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS trap BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS efr1 BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS pw0 BIGINT NOT NULL DEFAULT 0;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS pw1 BIGINT NOT NULL DEFAULT 0;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS pw2 BIGINT NOT NULL DEFAULT 0;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS pw3 BIGINT NOT NULL DEFAULT 0;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS tel2 BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS tel3 BOOLEAN NOT NULL DEFAULT FALSE;
-- Round 654: AI_AttackChance (skilldata column 66). -1 is unknown -- a row
-- imported before the column -- so the species loader can tell it from a real 0.
ALTER TABLE skills ADD COLUMN IF NOT EXISTS ai_attack_chance INTEGER NOT NULL DEFAULT -1;
-- Round 659: every status run of the Param block (Skill.StatusParams); empty
-- for a row imported before the column: no status.
ALTER TABLE skills ADD COLUMN IF NOT EXISTS status_params TEXT NOT NULL DEFAULT '';
-- Round 785: the raw Param block (Skill.ParamWords, space-separated int32s)
-- and the second mastery slot; empty / 0 for a row imported before them.
ALTER TABLE skills ADD COLUMN IF NOT EXISTS param_words TEXT NOT NULL DEFAULT '';
ALTER TABLE skills ADD COLUMN IF NOT EXISTS mastery2 BIGINT NOT NULL DEFAULT 0;
ALTER TABLE skills ADD COLUMN IF NOT EXISTS mastery_level2 INTEGER NOT NULL DEFAULT 0;

CREATE TABLE IF NOT EXISTS monster_drops (
	monster_id      BIGINT NOT NULL,
	item_group_id   BIGINT NOT NULL,
	overlap         BOOLEAN NOT NULL,
	drop_amount_min INTEGER NOT NULL,
	drop_amount_max INTEGER NOT NULL,
	drop_ratio      DOUBLE PRECISION NOT NULL,
	PRIMARY KEY (monster_id, item_group_id)
);

CREATE TABLE IF NOT EXISTS drop_group_entries (
	group_id     BIGINT NOT NULL,
	code_name    TEXT NOT NULL,
	item_id      BIGINT NOT NULL,
	select_ratio DOUBLE PRECISION NOT NULL,
	PRIMARY KEY (group_id, item_id)
);
-- Round 1028: which of the two assignment tables a row is from, and the blue
-- options of a group's gear. A row imported before them is a group row (the only
-- kind there was) without options.
ALTER TABLE monster_drops ADD COLUMN IF NOT EXISTS assigned BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE drop_group_entries ADD COLUMN IF NOT EXISTS magic_group_id BIGINT NOT NULL DEFAULT 0;
`

// SQLStore is this project's own item reference-data store, backed by
// PostgreSQL (via the pgx driver).
type SQLStore struct {
	db *sql.DB
	// drops and dropGroups keep each monster's drop rows and each group's
	// entries once read (round 1258: every kill read them again), as items
	// and skills below; an import forgets them. Readers share the rows.
	drops, dropGroups sync.Map
	// ownsDB is false on a shared pool (NewSQLStore), which Close leaves open.
	ownsDB bool
	// items and skills hold the whole items and skills tables once read
	// (round 902; round 743's review, F3, cached item rows one at a time).
	// The reference data does not change while the server runs
	// (cmd/import-refdata is followed by a restart, deploy/README.md), and
	// its readers are hot: GetItem, GetMaxStack and DurabilityRange are asked
	// inside economy transactions that hold row and advisory locks, and every
	// passive-set computation asked GetSkill once per skill id the character
	// ever learned -- MEASURED on a live deployment, 22,432 single-row skill
	// SELECTs in 22 minutes at ~1.7 ms each, a character list of 1-5 s. The
	// first reader (or Preload at boot) loads a table with one SELECT; every
	// later lookup is a map read. A load that fails is not kept: the reader
	// falls back to the single-row query and the next one tries again.
	// ImportItems / ImportSkills drop the table they changed.
	items tableCache[Item]
	// sized is items under the live stack sizes (stack.go).
	sized  atomic.Pointer[sizedItems]
	skills tableCache[Skill]
}

// table is one reference table in memory: its rows by id, the lowest id of
// each code, and every row in id order.
type table[T any] struct {
	byID   map[int64]*T
	byCode map[string]int64
	rows   []*T
}

// tableCache is a table loaded at most once at a time (mu is held across the
// load, so concurrent first readers wait for one SELECT rather than each
// running their own) and dropped by an import.
type tableCache[T any] struct {
	mu  sync.Mutex
	cur atomic.Pointer[table[T]]
}

// get is the loaded table, loading it with load when absent. Callers whose
// context is cancelled do not cancel the load another caller waits on.
func (c *tableCache[T]) get(ctx context.Context, load func(context.Context) ([]*T, error), id func(*T) int64, code func(*T) string) (*table[T], error) {
	if t := c.cur.Load(); t != nil {
		return t, nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if t := c.cur.Load(); t != nil {
		return t, nil
	}
	lctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), tableLoadTimeout)
	defer cancel()
	rows, err := load(lctx)
	if err != nil {
		return nil, err
	}
	t := &table[T]{byID: make(map[int64]*T, len(rows)), byCode: map[string]int64{}, rows: rows}
	for _, r := range rows {
		k := id(r)
		t.byID[k] = r
		if cd := code(r); cd != "" {
			if prev, ok := t.byCode[cd]; !ok || k < prev {
				t.byCode[cd] = k
			}
		}
	}
	c.cur.Store(t)
	return t, nil
}

// drop forgets the table (an import changed it). It waits for a load in
// flight, so a table read before the import committed is not kept.
func (c *tableCache[T]) drop() {
	c.mu.Lock()
	c.cur.Store(nil)
	c.mu.Unlock()
}

// tableLoadTimeout bounds one whole-table SELECT (OURS).
const tableLoadTimeout = time.Minute

func itemID(it *Item) int64      { return it.ID }
func itemCode(it *Item) string   { return it.CodeName }
func skillID(sk *Skill) int64    { return sk.ID }
func skillCode(sk *Skill) string { return sk.BasicCode }

func (s *SQLStore) itemTable(ctx context.Context) (*table[Item], error) {
	return s.items.get(ctx, s.queryAllItems, itemID, itemCode)
}

func (s *SQLStore) skillTable(ctx context.Context) (*table[Skill], error) {
	return s.skills.get(ctx, s.queryAllSkills, skillID, skillCode)
}

// Preload loads the items and skills tables into memory now (the server
// calls it at boot, so the first player's lookups find them loaded) and
// reports how many rows each holds.
func (s *SQLStore) Preload(ctx context.Context) (items, skills int, err error) {
	it, err := s.itemTable(ctx)
	if err != nil {
		return 0, 0, err
	}
	sk, err := s.skillTable(ctx)
	if err != nil {
		return len(it.rows), 0, err
	}
	return len(it.rows), len(sk.rows), nil
}

// OpenSQLStore opens a PostgreSQL database at dsn and ensures its schema
// exists.
func OpenSQLStore(dsn string) (*SQLStore, error) {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("refdata: opening postgres connection: %w", err)
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("refdata: connecting to postgres: %w", err)
	}
	s, err := NewSQLStore(db)
	if err != nil {
		db.Close()
		return nil, err
	}
	s.ownsDB = true
	return s, nil
}

// NewSQLStore is OpenSQLStore on a pool the caller owns and shares with the
// other stores (round 743: one capped pool per process). Close does not
// close it.
func NewSQLStore(db *sql.DB) (*SQLStore, error) {
	if _, err := db.Exec(schema); err != nil {
		return nil, fmt.Errorf("refdata: creating schema: %w", err)
	}
	return &SQLStore{db: db}, nil
}

// Close closes the underlying database connection, unless it is a shared
// pool.
func (s *SQLStore) Close() error {
	if !s.ownsDB {
		return nil
	}
	return s.db.Close()
}

// ImportItems upserts every item in items (by ID), inside one transaction.
func (s *SQLStore) ImportItems(ctx context.Context, items []Item) error {
	defer s.items.drop()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("refdata: beginning transaction: %w", err)
	}
	defer tx.Rollback()

	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO items (
			id, max_stack, req_str, req_int, item_class, two_handed,
			durability_min, durability_max, phys_defense_min, phys_defense_max,
			mag_defense_min, mag_defense_max, phys_attack_min, phys_attack_max,
			mag_attack_min, mag_attack_max, hit_rate_min, hit_rate_max,
			critical_min, critical_max,
			type_id1, type_id2, type_id3, type_id4, country, req_gender, req_level_type1, req_level1,
			price, sell_price, block_ratio_min, block_ratio_max,
			reinforce_phys_min, reinforce_phys_max, reinforce_mag_min, reinforce_mag_max,
			restore_hp, restore_hp_pct, restore_mp, restore_mp_pct, set_id,
			can_trade, can_sell, can_drop,
			req_level_type2, req_level2, req_level_type3, req_level3,
			req_level_type4, req_level4, repair_cost, decay_time_ms,
			phys_attack_min_hi, phys_attack_max_hi, mag_attack_min_hi, mag_attack_max_hi,
			reinforce_phys_min_hi, reinforce_phys_max_hi, reinforce_mag_min_hi, reinforce_mag_max_hi,
			attack_range, reinforce_rate1, reinforce_rate2, reinforce_rate3, cooltime_group, cooltime_ms,
			parry_ratio_min, parry_ratio_max, can_use, can_pick, code_name, composite_desc, keeping_fee,
			cash_item, param1, param5, desc1, desc4, max_magic_options,
			plus_inc_phys_def, plus_inc_parry, plus_inc_phys_absorb, plus_inc_mag_def, plus_inc_mag_absorb, plus_inc_phys_atk, plus_inc_mag_atk, plus_inc_attack_rate, rarity, param6, child_item_count, desc2, revive_cost,
			phys_absorb_min, phys_absorb_max, mag_absorb_min, mag_absorb_max, org_code_name,
			pd_str_min, pd_str_max, md_int_min, md_int_max, max_sockets, store_flags, desc3, desc5, table_price
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26,$27,$28,$29,$30,$31,$32,$33,$34,$35,$36,$37,$38,$39,$40,$41,$42,$43,$44,$45,$46,$47,$48,$49,$50,$51,$52,$53,$54,$55,$56,$57,$58,$59,$60,$61,$62,$63,$64,$65,$66,$67,$68,$69,$70,$71,$72,$73,$74,$75,$76,$77,$78,$79,$80,$81,$82,$83,$84,$85,$86,$87,$88,$89,$90,$91,$92,$93,$94,$95,$96,$97,$98,$99,$100,$101,$102,$103,$104,$105,$106)
		ON CONFLICT (id) DO UPDATE SET
			type_id1=excluded.type_id1, type_id2=excluded.type_id2, type_id3=excluded.type_id3, type_id4=excluded.type_id4,
			country=excluded.country, req_gender=excluded.req_gender,
			req_level_type1=excluded.req_level_type1, req_level1=excluded.req_level1,
			price=excluded.price, sell_price=excluded.sell_price,
			max_stack=excluded.max_stack, req_str=excluded.req_str, req_int=excluded.req_int,
			item_class=excluded.item_class, two_handed=excluded.two_handed,
			durability_min=excluded.durability_min, durability_max=excluded.durability_max,
			phys_defense_min=excluded.phys_defense_min, phys_defense_max=excluded.phys_defense_max,
			mag_defense_min=excluded.mag_defense_min, mag_defense_max=excluded.mag_defense_max,
			phys_attack_min=excluded.phys_attack_min, phys_attack_max=excluded.phys_attack_max,
			mag_attack_min=excluded.mag_attack_min, mag_attack_max=excluded.mag_attack_max,
			hit_rate_min=excluded.hit_rate_min, hit_rate_max=excluded.hit_rate_max,
			critical_min=excluded.critical_min, critical_max=excluded.critical_max,
			block_ratio_min=excluded.block_ratio_min, block_ratio_max=excluded.block_ratio_max,
			reinforce_phys_min=excluded.reinforce_phys_min, reinforce_phys_max=excluded.reinforce_phys_max,
			reinforce_mag_min=excluded.reinforce_mag_min, reinforce_mag_max=excluded.reinforce_mag_max,
			restore_hp=excluded.restore_hp, restore_hp_pct=excluded.restore_hp_pct,
			restore_mp=excluded.restore_mp, restore_mp_pct=excluded.restore_mp_pct,
			set_id=excluded.set_id,
			can_trade=excluded.can_trade, can_sell=excluded.can_sell,
			can_drop=excluded.can_drop,
			req_level_type2=excluded.req_level_type2, req_level2=excluded.req_level2,
			req_level_type3=excluded.req_level_type3, req_level3=excluded.req_level3,
			req_level_type4=excluded.req_level_type4, req_level4=excluded.req_level4,
			repair_cost=excluded.repair_cost,
			decay_time_ms=excluded.decay_time_ms,
			phys_attack_min_hi=excluded.phys_attack_min_hi, phys_attack_max_hi=excluded.phys_attack_max_hi,
			mag_attack_min_hi=excluded.mag_attack_min_hi, mag_attack_max_hi=excluded.mag_attack_max_hi,
			reinforce_phys_min_hi=excluded.reinforce_phys_min_hi, reinforce_phys_max_hi=excluded.reinforce_phys_max_hi,
			reinforce_mag_min_hi=excluded.reinforce_mag_min_hi, reinforce_mag_max_hi=excluded.reinforce_mag_max_hi,
			attack_range=excluded.attack_range,
			reinforce_rate1=excluded.reinforce_rate1, reinforce_rate2=excluded.reinforce_rate2, reinforce_rate3=excluded.reinforce_rate3,
			cooltime_group=excluded.cooltime_group, cooltime_ms=excluded.cooltime_ms,
			parry_ratio_min=excluded.parry_ratio_min, parry_ratio_max=excluded.parry_ratio_max,
			can_use=excluded.can_use, can_pick=excluded.can_pick, code_name=excluded.code_name,
			composite_desc=excluded.composite_desc, keeping_fee=excluded.keeping_fee,
			cash_item=excluded.cash_item, param1=excluded.param1, param5=excluded.param5,
			desc1=excluded.desc1, desc4=excluded.desc4, max_magic_options=excluded.max_magic_options,
			plus_inc_phys_def=excluded.plus_inc_phys_def, plus_inc_parry=excluded.plus_inc_parry,
			plus_inc_phys_absorb=excluded.plus_inc_phys_absorb, plus_inc_mag_def=excluded.plus_inc_mag_def,
			plus_inc_mag_absorb=excluded.plus_inc_mag_absorb, plus_inc_phys_atk=excluded.plus_inc_phys_atk,
			plus_inc_mag_atk=excluded.plus_inc_mag_atk, plus_inc_attack_rate=excluded.plus_inc_attack_rate,
			rarity=excluded.rarity, param6=excluded.param6, child_item_count=excluded.child_item_count, desc2=excluded.desc2, revive_cost=excluded.revive_cost,
			phys_absorb_min=excluded.phys_absorb_min, phys_absorb_max=excluded.phys_absorb_max,
			mag_absorb_min=excluded.mag_absorb_min, mag_absorb_max=excluded.mag_absorb_max, org_code_name=excluded.org_code_name,
			pd_str_min=excluded.pd_str_min, pd_str_max=excluded.pd_str_max, md_int_min=excluded.md_int_min, md_int_max=excluded.md_int_max, max_sockets=excluded.max_sockets,
			store_flags=excluded.store_flags, desc3=excluded.desc3, desc5=excluded.desc5, table_price=excluded.table_price
	`)
	if err != nil {
		return fmt.Errorf("refdata: preparing insert: %w", err)
	}
	defer stmt.Close()

	for _, it := range items {
		if _, err := stmt.ExecContext(ctx,
			it.ID, it.MaxStack, it.ReqStr, it.ReqInt, it.ItemClass, it.TwoHanded,
			it.DurabilityMin, it.DurabilityMax, it.PhysDefenseMin, it.PhysDefenseMax,
			it.MagDefenseMin, it.MagDefenseMax, it.PhysAttackMin, it.PhysAttackMax,
			it.MagAttackMin, it.MagAttackMax, it.HitRateMin, it.HitRateMax,
			it.CriticalMin, it.CriticalMax,
			it.TypeID1, it.TypeID2, it.TypeID3, it.TypeID4, it.Country, it.ReqGender, it.ReqLevelType1, it.ReqLevel1,
			it.Price, it.SellPrice, it.BlockRatioMin, it.BlockRatioMax,
			it.ReinforcePhysMin, it.ReinforcePhysMax, it.ReinforceMagMin, it.ReinforceMagMax,
			it.RestoreHP, it.RestoreHPPct, it.RestoreMP, it.RestoreMPPct, it.SetID, it.CanTrade, it.CanSell, it.CanDrop,
			it.ReqLevelType2, it.ReqLevel2, it.ReqLevelType3, it.ReqLevel3, it.ReqLevelType4, it.ReqLevel4, it.RepairCost, it.DecayTimeMs,
			it.PhysAttackMinHi, it.PhysAttackMaxHi, it.MagAttackMinHi, it.MagAttackMaxHi,
			it.ReinforcePhysMinHi, it.ReinforcePhysMaxHi, it.ReinforceMagMinHi, it.ReinforceMagMaxHi,
			it.Range, int64(it.ReinforceRate1), int64(it.ReinforceRate2), int64(it.ReinforceRate3),
			int64(it.CooltimeGroup), it.CooltimeMs,
			it.ParryRatioMin, it.ParryRatioMax, it.CanUse, it.CanPick, it.CodeName, it.CompositeDesc, it.KeepingFee,
			it.CashItem, int64(it.Param1), int64(it.Param5), it.Desc1, it.Desc4, it.MaxMagicOptions,
			it.PlusIncPhysDef, it.PlusIncParry, it.PlusIncPhysAbsorb, it.PlusIncMagDef, it.PlusIncMagAbsorb,
			it.PlusIncPhysAtk, it.PlusIncMagAtk, it.PlusIncAttackRate, it.Rarity, int64(it.Param6), it.ChildItemCount, it.Desc2, it.ReviveCost,
			it.PhysAbsorbMin, it.PhysAbsorbMax, it.MagAbsorbMin, it.MagAbsorbMax, it.OrgCodeName,
			it.PDStrMin, it.PDStrMax, it.MDIntMin, it.MDIntMax, it.MaxSockets, it.StoreFlags, it.Desc3, it.Desc5, it.TablePrice,
		); err != nil {
			return fmt.Errorf("refdata: inserting item %d: %w", it.ID, err)
		}
	}
	return tx.Commit()
}

// GetItem looks up one item by ID in the table in memory; when the table
// cannot be loaded, from the database row. The record is shared and read-only
// (round 1299: a copy for each reader was a third of all the memory the server
// asked for); systems.TestSharedRecordsAreNotWritten holds every caller to it.
func (s *SQLStore) GetItem(ctx context.Context, id int64) (*Item, error) {
	t, err := s.itemTable(ctx)
	if err != nil {
		return s.queryItem(ctx, id)
	}
	it, ok := s.sizedItems(t)[id]
	if !ok {
		return nil, fmt.Errorf("refdata: querying item %d: %w", id, ErrItemNotFound)
	}
	return it, nil
}

// queryItem reads one item row.
func (s *SQLStore) queryItem(ctx context.Context, id int64) (*Item, error) {
	var it Item
	row := s.db.QueryRowContext(ctx, `
		SELECT id, max_stack, req_str, req_int, item_class, two_handed,
			durability_min, durability_max, phys_defense_min, phys_defense_max,
			mag_defense_min, mag_defense_max, phys_attack_min, phys_attack_max,
			mag_attack_min, mag_attack_max, hit_rate_min, hit_rate_max,
			critical_min, critical_max,
			type_id1, type_id2, type_id3, type_id4, country, req_gender, req_level_type1, req_level1,
			price, sell_price, block_ratio_min, block_ratio_max,
			reinforce_phys_min, reinforce_phys_max, reinforce_mag_min, reinforce_mag_max,
			restore_hp, restore_hp_pct, restore_mp, restore_mp_pct, set_id,
			can_trade, can_sell, can_drop,
			req_level_type2, req_level2, req_level_type3, req_level3,
			req_level_type4, req_level4, repair_cost, decay_time_ms,
			phys_attack_min_hi, phys_attack_max_hi, mag_attack_min_hi, mag_attack_max_hi,
			reinforce_phys_min_hi, reinforce_phys_max_hi, reinforce_mag_min_hi, reinforce_mag_max_hi,
			attack_range, reinforce_rate1, reinforce_rate2, reinforce_rate3, cooltime_group, cooltime_ms,
			parry_ratio_min, parry_ratio_max, can_use, can_pick, code_name, composite_desc, keeping_fee,
			cash_item, param1, param5, desc1, desc4, max_magic_options,
			plus_inc_phys_def, plus_inc_parry, plus_inc_phys_absorb, plus_inc_mag_def, plus_inc_mag_absorb, plus_inc_phys_atk, plus_inc_mag_atk, plus_inc_attack_rate, rarity, param6, child_item_count, desc2, revive_cost,
			phys_absorb_min, phys_absorb_max, mag_absorb_min, mag_absorb_max, org_code_name,
			pd_str_min, pd_str_max, md_int_min, md_int_max, max_sockets, store_flags, desc3, desc5, table_price
		FROM items WHERE id = $1`, id)
	var rr [3]int64
	var cg, p1, p5, p6 int64
	if err := row.Scan(
		&it.ID, &it.MaxStack, &it.ReqStr, &it.ReqInt, &it.ItemClass, &it.TwoHanded,
		&it.DurabilityMin, &it.DurabilityMax, &it.PhysDefenseMin, &it.PhysDefenseMax,
		&it.MagDefenseMin, &it.MagDefenseMax, &it.PhysAttackMin, &it.PhysAttackMax,
		&it.MagAttackMin, &it.MagAttackMax, &it.HitRateMin, &it.HitRateMax,
		&it.CriticalMin, &it.CriticalMax,
		&it.TypeID1, &it.TypeID2, &it.TypeID3, &it.TypeID4, &it.Country, &it.ReqGender, &it.ReqLevelType1, &it.ReqLevel1,
		&it.Price, &it.SellPrice, &it.BlockRatioMin, &it.BlockRatioMax,
		&it.ReinforcePhysMin, &it.ReinforcePhysMax, &it.ReinforceMagMin, &it.ReinforceMagMax,
		&it.RestoreHP, &it.RestoreHPPct, &it.RestoreMP, &it.RestoreMPPct, &it.SetID, &it.CanTrade, &it.CanSell, &it.CanDrop,
		&it.ReqLevelType2, &it.ReqLevel2, &it.ReqLevelType3, &it.ReqLevel3, &it.ReqLevelType4, &it.ReqLevel4, &it.RepairCost, &it.DecayTimeMs,
		&it.PhysAttackMinHi, &it.PhysAttackMaxHi, &it.MagAttackMinHi, &it.MagAttackMaxHi,
		&it.ReinforcePhysMinHi, &it.ReinforcePhysMaxHi, &it.ReinforceMagMinHi, &it.ReinforceMagMaxHi,
		&it.Range, &rr[0], &rr[1], &rr[2], &cg, &it.CooltimeMs,
		&it.ParryRatioMin, &it.ParryRatioMax, &it.CanUse, &it.CanPick, &it.CodeName, &it.CompositeDesc, &it.KeepingFee,
		&it.CashItem, &p1, &p5, &it.Desc1, &it.Desc4, &it.MaxMagicOptions,
		&it.PlusIncPhysDef, &it.PlusIncParry, &it.PlusIncPhysAbsorb, &it.PlusIncMagDef, &it.PlusIncMagAbsorb,
		&it.PlusIncPhysAtk, &it.PlusIncMagAtk, &it.PlusIncAttackRate, &it.Rarity, &p6, &it.ChildItemCount, &it.Desc2, &it.ReviveCost,
		&it.PhysAbsorbMin, &it.PhysAbsorbMax, &it.MagAbsorbMin, &it.MagAbsorbMax, &it.OrgCodeName,
		&it.PDStrMin, &it.PDStrMax, &it.MDIntMin, &it.MDIntMax, &it.MaxSockets, &it.StoreFlags, &it.Desc3, &it.Desc5, &it.TablePrice,
	); err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("refdata: querying item %d: %w", id, ErrItemNotFound)
		}
		return nil, fmt.Errorf("refdata: querying item %d: %w", id, err)
	}
	it.ReinforceRate1, it.ReinforceRate2, it.ReinforceRate3 = uint32(rr[0]), uint32(rr[1]), uint32(rr[2])
	it.CooltimeGroup = uint32(cg)
	it.Param1, it.Param5, it.Param6 = uint32(p1), uint32(p5), uint32(p6)
	return it.withStackSize(), nil
}

// GetItemByCode looks up one item by its CodeName (round 632 review), the
// lowest id when several rows share it.
func (s *SQLStore) GetItemByCode(ctx context.Context, code string) (*Item, error) {
	var id int64
	if code == "" {
		return nil, fmt.Errorf("refdata: querying item %q: %w", code, ErrItemNotFound)
	}
	if t, err := s.itemTable(ctx); err == nil {
		id, ok := t.byCode[code]
		if !ok {
			return nil, fmt.Errorf("refdata: querying item %q: %w", code, ErrItemNotFound)
		}
		return s.GetItem(ctx, id)
	}
	err := s.db.QueryRowContext(ctx, `SELECT id FROM items WHERE code_name = $1 ORDER BY id LIMIT 1`, code).Scan(&id)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("refdata: querying item %q: %w", code, ErrItemNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("refdata: querying item %q: %w", code, err)
	}
	return s.queryItem(ctx, id)
}

// ListAll returns every imported item, ordered by ID (copies, from the
// table in memory). Used by the shop to build its catalog.
func (s *SQLStore) ListAll(ctx context.Context) ([]*Item, error) {
	t, err := s.itemTable(ctx)
	if err != nil {
		return nil, err
	}
	policy := settings.StackPolicy()
	out := make([]*Item, len(t.rows))
	for i, it := range t.rows {
		cp := *it
		cp.MaxStack = cp.limit(policy)
		out[i] = &cp
	}
	return out, nil
}

// queryAllItems reads every item row, ordered by ID.
func (s *SQLStore) queryAllItems(ctx context.Context) ([]*Item, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, max_stack, req_str, req_int, item_class, two_handed,
			durability_min, durability_max, phys_defense_min, phys_defense_max,
			mag_defense_min, mag_defense_max, phys_attack_min, phys_attack_max,
			mag_attack_min, mag_attack_max, hit_rate_min, hit_rate_max,
			critical_min, critical_max,
			type_id1, type_id2, type_id3, type_id4, country, req_gender, req_level_type1, req_level1,
			price, sell_price, block_ratio_min, block_ratio_max,
			reinforce_phys_min, reinforce_phys_max, reinforce_mag_min, reinforce_mag_max,
			restore_hp, restore_hp_pct, restore_mp, restore_mp_pct, set_id,
			can_trade, can_sell, can_drop,
			req_level_type2, req_level2, req_level_type3, req_level3,
			req_level_type4, req_level4, repair_cost, decay_time_ms,
			phys_attack_min_hi, phys_attack_max_hi, mag_attack_min_hi, mag_attack_max_hi,
			reinforce_phys_min_hi, reinforce_phys_max_hi, reinforce_mag_min_hi, reinforce_mag_max_hi,
			attack_range, reinforce_rate1, reinforce_rate2, reinforce_rate3, cooltime_group, cooltime_ms,
			parry_ratio_min, parry_ratio_max, can_use, can_pick, code_name, composite_desc, keeping_fee,
			cash_item, param1, param5, desc1, desc4, max_magic_options,
			plus_inc_phys_def, plus_inc_parry, plus_inc_phys_absorb, plus_inc_mag_def, plus_inc_mag_absorb, plus_inc_phys_atk, plus_inc_mag_atk, plus_inc_attack_rate, rarity, param6, child_item_count, desc2, revive_cost,
			phys_absorb_min, phys_absorb_max, mag_absorb_min, mag_absorb_max, org_code_name,
			pd_str_min, pd_str_max, md_int_min, md_int_max, max_sockets, store_flags, desc3, desc5, table_price
		FROM items ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("refdata: listing items: %w", err)
	}
	defer rows.Close()

	var out []*Item
	for rows.Next() {
		var it Item
		var rr [3]int64
		var cg, p1, p5, p6 int64
		if err := rows.Scan(
			&it.ID, &it.MaxStack, &it.ReqStr, &it.ReqInt, &it.ItemClass, &it.TwoHanded,
			&it.DurabilityMin, &it.DurabilityMax, &it.PhysDefenseMin, &it.PhysDefenseMax,
			&it.MagDefenseMin, &it.MagDefenseMax, &it.PhysAttackMin, &it.PhysAttackMax,
			&it.MagAttackMin, &it.MagAttackMax, &it.HitRateMin, &it.HitRateMax,
			&it.CriticalMin, &it.CriticalMax,
			&it.TypeID1, &it.TypeID2, &it.TypeID3, &it.TypeID4, &it.Country, &it.ReqGender, &it.ReqLevelType1, &it.ReqLevel1,
			&it.Price, &it.SellPrice, &it.BlockRatioMin, &it.BlockRatioMax,
			&it.ReinforcePhysMin, &it.ReinforcePhysMax, &it.ReinforceMagMin, &it.ReinforceMagMax,
			&it.RestoreHP, &it.RestoreHPPct, &it.RestoreMP, &it.RestoreMPPct, &it.SetID, &it.CanTrade, &it.CanSell, &it.CanDrop,
			&it.ReqLevelType2, &it.ReqLevel2, &it.ReqLevelType3, &it.ReqLevel3, &it.ReqLevelType4, &it.ReqLevel4, &it.RepairCost, &it.DecayTimeMs,
			&it.PhysAttackMinHi, &it.PhysAttackMaxHi, &it.MagAttackMinHi, &it.MagAttackMaxHi,
			&it.ReinforcePhysMinHi, &it.ReinforcePhysMaxHi, &it.ReinforceMagMinHi, &it.ReinforceMagMaxHi,
			&it.Range, &rr[0], &rr[1], &rr[2], &cg, &it.CooltimeMs,
			&it.ParryRatioMin, &it.ParryRatioMax, &it.CanUse, &it.CanPick, &it.CodeName, &it.CompositeDesc, &it.KeepingFee,
			&it.CashItem, &p1, &p5, &it.Desc1, &it.Desc4, &it.MaxMagicOptions,
			&it.PlusIncPhysDef, &it.PlusIncParry, &it.PlusIncPhysAbsorb, &it.PlusIncMagDef, &it.PlusIncMagAbsorb,
			&it.PlusIncPhysAtk, &it.PlusIncMagAtk, &it.PlusIncAttackRate, &it.Rarity, &p6, &it.ChildItemCount, &it.Desc2, &it.ReviveCost,
			&it.PhysAbsorbMin, &it.PhysAbsorbMax, &it.MagAbsorbMin, &it.MagAbsorbMax, &it.OrgCodeName,
			&it.PDStrMin, &it.PDStrMax, &it.MDIntMin, &it.MDIntMax, &it.MaxSockets, &it.StoreFlags, &it.Desc3, &it.Desc5, &it.TablePrice,
		); err != nil {
			return nil, fmt.Errorf("refdata: scanning item: %w", err)
		}
		it.ReinforceRate1, it.ReinforceRate2, it.ReinforceRate3 = uint32(rr[0]), uint32(rr[1]), uint32(rr[2])
		it.CooltimeGroup = uint32(cg)
		it.Param1, it.Param5, it.Param6 = uint32(p1), uint32(p5), uint32(p6)
		out = append(out, &it)
	}
	return out, rows.Err()
}

// Count returns how many items are stored.
func (s *SQLStore) Count(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM items`).Scan(&n)
	return n, err
}

// GetMaxStack implements inventory.MaxStackLookup, through GetItem's cache.
func (s *SQLStore) GetMaxStack(ctx context.Context, itemID int64) (int, error) {
	it, err := s.GetItem(ctx, itemID)
	if errors.Is(err, ErrItemNotFound) {
		// No row means no configured stack limit, which the inventory
		// already reads as "this does not stack" -- same as a row that
		// says zero. Returning an error instead made an item with no
		// reference data impossible to *hold*, which cost a new character
		// their starting kit on any deployment that had not imported those
		// five items: "adding item 4734 for slot 1: querying max stack:
		// not found". Refusing to store an item because its stack size is
		// unknown loses the item; storing it one to a slot does not.
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("refdata: querying max stack for item %d: %w", itemID, err)
	}
	return it.MaxStack, nil
}

// ImportSkills upserts every skill in skills (by ID), inside one
// transaction.
func (s *SQLStore) ImportSkills(ctx context.Context, skills []Skill) error {
	defer s.skills.drop()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("refdata: beginning transaction: %w", err)
	}
	defer tx.Rollback()

	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO skills (
			id, group_id, basic_code, basic_name, basic_level, basic_chain_code,
			basic_recycle_cost, preparing_time_ms, casting_time_ms, action_duration_ms,
			reuse_delay_ms, cool_time_ms, flying_speed, interruptable, overlap, auto_attack_type,
			range_, consume_hp, consume_mp, req_learn_sp, req_learn_race, ui_skill_name,
			mastery1, mastery_level1,
			attack_percent, damage_min, damage_max, hit_count, attack_type,
			req_cast_weapon1, req_cast_weapon2, req_cast_list_count,
			req_cast_list, req_cast_all, no_combat_param, zero_damage, floor_blow,
			req_learn_skill1, req_learn_skill_level1, req_learn_skill2, req_learn_skill_level2, req_learn_skill3, req_learn_skill_level3,
			self_heal_hp, self_heal_mp, cooldown_group, sit_gate,
			action_kind, target_required, target_land, target_self, target_ally, target_party, dura_ms, cbuf, nbuf, bbuf, lnks, tele0, tele1, buff_params, lks2, target_heal_hp, target_heal_mp,
			action_overlap, ovl2, has_dttp, dttp0, dttp1, efr2, offensive, msch1, hide, skc_end, basic_group, activity, dtt,
			lnks_group, lnks_max, efr3, qest, trap, efr1, pw0, pw1, pw2, pw3, tel2, tel3, ai_attack_chance, status_params, param_words, mastery2, mastery_level2
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26,$27,$28,$29,$30,$31,$32,$33,$34,$35,$36,$37,$38,$39,$40,$41,$42,$43,$44,$45,$46,$47,$48,$49,$50,$51,$52,$53,$54,$55,$56,$57,$58,$59,$60,$61,$62,$63,$64,$65,$66,$67,$68,$69,$70,$71,$72,$73,$74,$75,$76,$77,$78,$79,$80,$81,$82,$83,$84,$85,$86,$87,$88,$89,$90,$91,$92,$93,$94)
		ON CONFLICT (id) DO UPDATE SET
			group_id=excluded.group_id, basic_code=excluded.basic_code, basic_name=excluded.basic_name,
			basic_level=excluded.basic_level, basic_chain_code=excluded.basic_chain_code,
			basic_recycle_cost=excluded.basic_recycle_cost, preparing_time_ms=excluded.preparing_time_ms,
			casting_time_ms=excluded.casting_time_ms, action_duration_ms=excluded.action_duration_ms,
			reuse_delay_ms=excluded.reuse_delay_ms, cool_time_ms=excluded.cool_time_ms,
			flying_speed=excluded.flying_speed, interruptable=excluded.interruptable,
			overlap=excluded.overlap, auto_attack_type=excluded.auto_attack_type,
			range_=excluded.range_, consume_hp=excluded.consume_hp, consume_mp=excluded.consume_mp,
			req_learn_sp=excluded.req_learn_sp, req_learn_race=excluded.req_learn_race,
			ui_skill_name=excluded.ui_skill_name, mastery1=excluded.mastery1,
			mastery_level1=excluded.mastery_level1,
			attack_percent=excluded.attack_percent, damage_min=excluded.damage_min,
			damage_max=excluded.damage_max, hit_count=excluded.hit_count,
			attack_type=excluded.attack_type,
			req_cast_weapon1=excluded.req_cast_weapon1, req_cast_weapon2=excluded.req_cast_weapon2,
			req_cast_list_count=excluded.req_cast_list_count,
			req_cast_list=excluded.req_cast_list, req_cast_all=excluded.req_cast_all,
			no_combat_param=excluded.no_combat_param, zero_damage=excluded.zero_damage,
			floor_blow=excluded.floor_blow,
			req_learn_skill1=excluded.req_learn_skill1, req_learn_skill_level1=excluded.req_learn_skill_level1,
			req_learn_skill2=excluded.req_learn_skill2, req_learn_skill_level2=excluded.req_learn_skill_level2,
			req_learn_skill3=excluded.req_learn_skill3, req_learn_skill_level3=excluded.req_learn_skill_level3,
			self_heal_hp=excluded.self_heal_hp, self_heal_mp=excluded.self_heal_mp,
			cooldown_group=excluded.cooldown_group, sit_gate=excluded.sit_gate,
			action_kind=excluded.action_kind, target_required=excluded.target_required, target_land=excluded.target_land, target_self=excluded.target_self, target_ally=excluded.target_ally, target_party=excluded.target_party, dura_ms=excluded.dura_ms, cbuf=excluded.cbuf, nbuf=excluded.nbuf, bbuf=excluded.bbuf, lnks=excluded.lnks, tele0=excluded.tele0, tele1=excluded.tele1, buff_params=excluded.buff_params, lks2=excluded.lks2, target_heal_hp=excluded.target_heal_hp, target_heal_mp=excluded.target_heal_mp,
			action_overlap=excluded.action_overlap, ovl2=excluded.ovl2, has_dttp=excluded.has_dttp, dttp0=excluded.dttp0, dttp1=excluded.dttp1, efr2=excluded.efr2, offensive=excluded.offensive, msch1=excluded.msch1, hide=excluded.hide, skc_end=excluded.skc_end, basic_group=excluded.basic_group, activity=excluded.activity, dtt=excluded.dtt,
			lnks_group=excluded.lnks_group, lnks_max=excluded.lnks_max, efr3=excluded.efr3, qest=excluded.qest, trap=excluded.trap, efr1=excluded.efr1,
			pw0=excluded.pw0, pw1=excluded.pw1, pw2=excluded.pw2, pw3=excluded.pw3,
			tel2=excluded.tel2, tel3=excluded.tel3, ai_attack_chance=excluded.ai_attack_chance, status_params=excluded.status_params,
			param_words=excluded.param_words, mastery2=excluded.mastery2, mastery_level2=excluded.mastery_level2
	`)
	if err != nil {
		return fmt.Errorf("refdata: preparing insert: %w", err)
	}
	defer stmt.Close()

	for _, sk := range skills {
		if _, err := stmt.ExecContext(ctx,
			sk.ID, sk.GroupID, sk.BasicCode, sk.BasicName, sk.BasicLevel, sk.BasicChainCode,
			sk.BasicRecycleCost, sk.PreparingTimeMs, sk.CastingTimeMs, sk.ActionDurationMs,
			sk.ReuseDelayMs, sk.CoolTimeMs, sk.FlyingSpeed, sk.Interruptable, sk.Overlap, sk.AutoAttackType,
			sk.Range, sk.ConsumeHP, sk.ConsumeMP, sk.ReqLearnSP, sk.ReqLearnRace, sk.UISkillName,
			sk.Mastery1, sk.MasteryLevel1,
			sk.AttackPercent, sk.DamageMin, sk.DamageMax, sk.HitCount, sk.AttackType,
			sk.ReqCastWeapon1, sk.ReqCastWeapon2, sk.ReqCastListCount,
			sk.ReqCastList, sk.ReqCastAll, sk.NoCombatParam, sk.ZeroDamage, sk.FloorBlow,
			sk.ReqLearnSkill1, sk.ReqLearnSkillLevel1, sk.ReqLearnSkill2, sk.ReqLearnSkillLevel2, sk.ReqLearnSkill3, sk.ReqLearnSkillLevel3,
			sk.SelfHealHP, sk.SelfHealMP, sk.CooldownGroup, sk.SitGate,
			sk.ActionKind, sk.TargetRequired, sk.TargetLand, sk.TargetSelf, sk.TargetAlly, sk.TargetParty,
			sk.DuraMs, sk.Cbuf, sk.Nbuf, sk.Bbuf, sk.Lnks, sk.Tele0, sk.Tele1, sk.BuffParams, sk.Lks2, sk.TargetHealHP, sk.TargetHealMP,
			sk.ActionOverlap, sk.Ovl2, sk.HasDttp, sk.Dttp0, sk.Dttp1, sk.Efr2, sk.Offensive, sk.Msch1, sk.Hide, sk.SkcEnd, sk.BasicGroup, sk.Activity, sk.Dtt, sk.LnksGroup, sk.LnksMax, sk.Efr3, sk.Qest, sk.Trap, sk.Efr1, sk.Pw0, sk.Pw1, sk.Pw2, sk.Pw3, sk.Tel2, sk.Tel3, sk.AIAttackChance, sk.StatusParams, FormatParamWords(sk.ParamWords), sk.Mastery2, sk.MasteryLevel2,
		); err != nil {
			return fmt.Errorf("refdata: inserting skill %d: %w", sk.ID, err)
		}
	}
	return tx.Commit()
}

// GetSkillByCode looks up one skill by its BasicCode (round 638 review, a
// composite item's USU1 entry), the lowest id when several rows share it.
func (s *SQLStore) GetSkillByCode(ctx context.Context, code string) (*Skill, error) {
	var id int64
	if code == "" {
		return nil, fmt.Errorf("refdata: querying skill %q: not found", code)
	}
	if t, err := s.skillTable(ctx); err == nil {
		id, ok := t.byCode[code]
		if !ok {
			return nil, fmt.Errorf("refdata: querying skill %q: %w", code, sql.ErrNoRows)
		}
		return s.GetSkill(ctx, id)
	}
	err := s.db.QueryRowContext(ctx, `SELECT id FROM skills WHERE basic_code = $1 ORDER BY id LIMIT 1`, code).Scan(&id)
	if err != nil {
		return nil, fmt.Errorf("refdata: querying skill %q: %w", code, err)
	}
	return s.querySkill(ctx, id)
}

// GetSkill looks up one skill by ID in the table in memory (round 902); when
// the table cannot be loaded, from the database row. The record is shared and
// read-only, as GetItem's is (round 1299).
func (s *SQLStore) GetSkill(ctx context.Context, id int64) (*Skill, error) {
	t, err := s.skillTable(ctx)
	if err != nil {
		return s.querySkill(ctx, id)
	}
	sk, ok := t.byID[id]
	if !ok {
		return nil, fmt.Errorf("refdata: querying skill %d: %w", id, sql.ErrNoRows)
	}
	return sk, nil
}

// querySkill reads one skill row.
func (s *SQLStore) querySkill(ctx context.Context, id int64) (*Skill, error) {
	var sk Skill
	var paramWords string
	row := s.db.QueryRowContext(ctx, `
		SELECT id, group_id, basic_code, basic_name, basic_level, basic_chain_code,
			basic_recycle_cost, preparing_time_ms, casting_time_ms, action_duration_ms,
			reuse_delay_ms, cool_time_ms, flying_speed, interruptable, overlap, auto_attack_type,
			range_, consume_hp, consume_mp, req_learn_sp, req_learn_race, ui_skill_name,
			mastery1, mastery_level1,
			attack_percent, damage_min, damage_max, hit_count, attack_type,
			req_cast_weapon1, req_cast_weapon2, req_cast_list_count,
			req_cast_list, req_cast_all, no_combat_param, zero_damage, floor_blow,
			req_learn_skill1, req_learn_skill_level1, req_learn_skill2, req_learn_skill_level2, req_learn_skill3, req_learn_skill_level3,
			self_heal_hp, self_heal_mp, cooldown_group, sit_gate,
			action_kind, target_required, target_land, target_self, target_ally, target_party, dura_ms, cbuf, nbuf, bbuf, lnks, tele0, tele1, buff_params, lks2, target_heal_hp, target_heal_mp,
			action_overlap, ovl2, has_dttp, dttp0, dttp1, efr2, offensive, msch1, hide, skc_end, basic_group, activity, dtt,
			lnks_group, lnks_max, efr3, qest, trap, efr1, pw0, pw1, pw2, pw3, tel2, tel3, ai_attack_chance, status_params, param_words, mastery2, mastery_level2
		FROM skills WHERE id = $1`, id)
	if err := row.Scan(
		&sk.ID, &sk.GroupID, &sk.BasicCode, &sk.BasicName, &sk.BasicLevel, &sk.BasicChainCode,
		&sk.BasicRecycleCost, &sk.PreparingTimeMs, &sk.CastingTimeMs, &sk.ActionDurationMs,
		&sk.ReuseDelayMs, &sk.CoolTimeMs, &sk.FlyingSpeed, &sk.Interruptable, &sk.Overlap, &sk.AutoAttackType,
		&sk.Range, &sk.ConsumeHP, &sk.ConsumeMP, &sk.ReqLearnSP, &sk.ReqLearnRace, &sk.UISkillName,
		&sk.Mastery1, &sk.MasteryLevel1,
		&sk.AttackPercent, &sk.DamageMin, &sk.DamageMax, &sk.HitCount, &sk.AttackType,
		&sk.ReqCastWeapon1, &sk.ReqCastWeapon2, &sk.ReqCastListCount,
		&sk.ReqCastList, &sk.ReqCastAll, &sk.NoCombatParam, &sk.ZeroDamage, &sk.FloorBlow,
		&sk.ReqLearnSkill1, &sk.ReqLearnSkillLevel1, &sk.ReqLearnSkill2, &sk.ReqLearnSkillLevel2, &sk.ReqLearnSkill3, &sk.ReqLearnSkillLevel3,
		&sk.SelfHealHP, &sk.SelfHealMP, &sk.CooldownGroup, &sk.SitGate,
		&sk.ActionKind, &sk.TargetRequired, &sk.TargetLand, &sk.TargetSelf, &sk.TargetAlly, &sk.TargetParty,
		&sk.DuraMs, &sk.Cbuf, &sk.Nbuf, &sk.Bbuf, &sk.Lnks, &sk.Tele0, &sk.Tele1, &sk.BuffParams, &sk.Lks2, &sk.TargetHealHP, &sk.TargetHealMP,
		&sk.ActionOverlap, &sk.Ovl2, &sk.HasDttp, &sk.Dttp0, &sk.Dttp1, &sk.Efr2, &sk.Offensive, &sk.Msch1, &sk.Hide, &sk.SkcEnd, &sk.BasicGroup, &sk.Activity, &sk.Dtt, &sk.LnksGroup, &sk.LnksMax, &sk.Efr3, &sk.Qest, &sk.Trap, &sk.Efr1, &sk.Pw0, &sk.Pw1, &sk.Pw2, &sk.Pw3, &sk.Tel2, &sk.Tel3, &sk.AIAttackChance, &sk.StatusParams, &paramWords, &sk.Mastery2, &sk.MasteryLevel2,
	); err != nil {
		return nil, fmt.Errorf("refdata: querying skill %d: %w", id, err)
	}
	sk.ParamWords = ParseParamWords(paramWords)
	return &sk, nil
}

// ListAllSkills returns every imported skill, ordered by ID (copies, from
// the table in memory).
func (s *SQLStore) ListAllSkills(ctx context.Context) ([]*Skill, error) {
	t, err := s.skillTable(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]*Skill, len(t.rows))
	for i, sk := range t.rows {
		cp := *sk
		out[i] = &cp
	}
	return out, nil
}

// queryAllSkills reads every skill row, ordered by ID.
func (s *SQLStore) queryAllSkills(ctx context.Context) ([]*Skill, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, group_id, basic_code, basic_name, basic_level, basic_chain_code,
			basic_recycle_cost, preparing_time_ms, casting_time_ms, action_duration_ms,
			reuse_delay_ms, cool_time_ms, flying_speed, interruptable, overlap, auto_attack_type,
			range_, consume_hp, consume_mp, req_learn_sp, req_learn_race, ui_skill_name,
			mastery1, mastery_level1,
			attack_percent, damage_min, damage_max, hit_count, attack_type,
			req_cast_weapon1, req_cast_weapon2, req_cast_list_count,
			req_cast_list, req_cast_all, no_combat_param, zero_damage, floor_blow,
			req_learn_skill1, req_learn_skill_level1, req_learn_skill2, req_learn_skill_level2, req_learn_skill3, req_learn_skill_level3,
			self_heal_hp, self_heal_mp, cooldown_group, sit_gate,
			action_kind, target_required, target_land, target_self, target_ally, target_party, dura_ms, cbuf, nbuf, bbuf, lnks, tele0, tele1, buff_params, lks2, target_heal_hp, target_heal_mp,
			action_overlap, ovl2, has_dttp, dttp0, dttp1, efr2, offensive, msch1, hide, skc_end, basic_group, activity, dtt,
			lnks_group, lnks_max, efr3, qest, trap, efr1, pw0, pw1, pw2, pw3, tel2, tel3, ai_attack_chance, status_params, param_words, mastery2, mastery_level2
		FROM skills ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("refdata: listing skills: %w", err)
	}
	defer rows.Close()

	var out []*Skill
	for rows.Next() {
		var sk Skill
		var paramWords string
		if err := rows.Scan(
			&sk.ID, &sk.GroupID, &sk.BasicCode, &sk.BasicName, &sk.BasicLevel, &sk.BasicChainCode,
			&sk.BasicRecycleCost, &sk.PreparingTimeMs, &sk.CastingTimeMs, &sk.ActionDurationMs,
			&sk.ReuseDelayMs, &sk.CoolTimeMs, &sk.FlyingSpeed, &sk.Interruptable, &sk.Overlap, &sk.AutoAttackType,
			&sk.Range, &sk.ConsumeHP, &sk.ConsumeMP, &sk.ReqLearnSP, &sk.ReqLearnRace, &sk.UISkillName,
			&sk.Mastery1, &sk.MasteryLevel1,
			&sk.AttackPercent, &sk.DamageMin, &sk.DamageMax, &sk.HitCount, &sk.AttackType,
			&sk.ReqCastWeapon1, &sk.ReqCastWeapon2, &sk.ReqCastListCount,
			&sk.ReqCastList, &sk.ReqCastAll, &sk.NoCombatParam, &sk.ZeroDamage, &sk.FloorBlow,
			&sk.ReqLearnSkill1, &sk.ReqLearnSkillLevel1, &sk.ReqLearnSkill2, &sk.ReqLearnSkillLevel2, &sk.ReqLearnSkill3, &sk.ReqLearnSkillLevel3,
			&sk.SelfHealHP, &sk.SelfHealMP, &sk.CooldownGroup, &sk.SitGate,
			&sk.ActionKind, &sk.TargetRequired, &sk.TargetLand, &sk.TargetSelf, &sk.TargetAlly, &sk.TargetParty,
			&sk.DuraMs, &sk.Cbuf, &sk.Nbuf, &sk.Bbuf, &sk.Lnks, &sk.Tele0, &sk.Tele1, &sk.BuffParams, &sk.Lks2, &sk.TargetHealHP, &sk.TargetHealMP,
			&sk.ActionOverlap, &sk.Ovl2, &sk.HasDttp, &sk.Dttp0, &sk.Dttp1, &sk.Efr2, &sk.Offensive, &sk.Msch1, &sk.Hide, &sk.SkcEnd, &sk.BasicGroup, &sk.Activity, &sk.Dtt, &sk.LnksGroup, &sk.LnksMax, &sk.Efr3, &sk.Qest, &sk.Trap, &sk.Efr1, &sk.Pw0, &sk.Pw1, &sk.Pw2, &sk.Pw3, &sk.Tel2, &sk.Tel3, &sk.AIAttackChance, &sk.StatusParams, &paramWords, &sk.Mastery2, &sk.MasteryLevel2,
		); err != nil {
			return nil, fmt.Errorf("refdata: scanning skill: %w", err)
		}
		sk.ParamWords = ParseParamWords(paramWords)
		out = append(out, &sk)
	}
	return out, rows.Err()
}

// CountSkills returns how many skills are stored.
func (s *SQLStore) CountSkills(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM skills`).Scan(&n)
	return n, err
}

// CountSkillsWithStatusParams returns how many skills carry status params
// (skills.status_params, the skills CSV's column 90, round 659). 0 on a
// table imported before round 659: the column exists (the store adds it)
// but every row holds the empty string.
func (s *SQLStore) CountSkillsWithStatusParams(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM skills WHERE status_params <> ''`).Scan(&n)
	return n, err
}

// ImportMonsterDrops upserts every drop in drops (by MonsterID+ItemGroupID),
// inside one transaction.
func (s *SQLStore) ImportMonsterDrops(ctx context.Context, drops []MonsterDrop) error {
	defer s.drops.Clear()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("refdata: beginning transaction: %w", err)
	}
	defer tx.Rollback()

	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO monster_drops (
			monster_id, item_group_id, overlap, drop_amount_min, drop_amount_max, drop_ratio, assigned
		) VALUES ($1,$2,$3,$4,$5,$6,$7)
		ON CONFLICT (monster_id, item_group_id) DO UPDATE SET
			overlap=excluded.overlap, drop_amount_min=excluded.drop_amount_min,
			drop_amount_max=excluded.drop_amount_max, drop_ratio=excluded.drop_ratio,
			assigned=excluded.assigned
	`)
	if err != nil {
		return fmt.Errorf("refdata: preparing insert: %w", err)
	}
	defer stmt.Close()

	for _, d := range drops {
		if _, err := stmt.ExecContext(ctx,
			d.MonsterID, d.ItemGroupID, d.Overlap, d.DropAmountMin, d.DropAmountMax, d.DropRatio, d.Assigned,
		); err != nil {
			return fmt.Errorf("refdata: inserting monster drop (%d, %d): %w", d.MonsterID, d.ItemGroupID, err)
		}
	}
	return tx.Commit()
}

// GetMonsterDrops returns every real drop assignment for monsterID, ordered
// by item group ID.
func (s *SQLStore) GetMonsterDrops(ctx context.Context, monsterID int64) ([]*MonsterDrop, error) {
	if kept, ok := s.drops.Load(monsterID); ok {
		return kept.([]*MonsterDrop), nil
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT monster_id, item_group_id, overlap, drop_amount_min, drop_amount_max, drop_ratio, assigned
		FROM monster_drops WHERE monster_id = $1 ORDER BY item_group_id`, monsterID)
	if err != nil {
		return nil, fmt.Errorf("refdata: querying monster drops for %d: %w", monsterID, err)
	}
	defer rows.Close()

	var out []*MonsterDrop
	for rows.Next() {
		var d MonsterDrop
		if err := rows.Scan(
			&d.MonsterID, &d.ItemGroupID, &d.Overlap, &d.DropAmountMin, &d.DropAmountMax, &d.DropRatio, &d.Assigned,
		); err != nil {
			return nil, fmt.Errorf("refdata: scanning monster drop: %w", err)
		}
		out = append(out, &d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	s.drops.Store(monsterID, out)
	return out, nil
}

// CountMonsterDrops returns how many monster-drop rows are stored.
func (s *SQLStore) CountMonsterDrops(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM monster_drops`).Scan(&n)
	return n, err
}

// ImportDropGroupEntries upserts every entry in entries (by GroupID+ItemID),
// inside one transaction.
func (s *SQLStore) ImportDropGroupEntries(ctx context.Context, entries []DropGroupEntry) error {
	defer s.dropGroups.Clear()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("refdata: beginning transaction: %w", err)
	}
	defer tx.Rollback()

	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO drop_group_entries (group_id, code_name, item_id, select_ratio, magic_group_id)
		VALUES ($1,$2,$3,$4,$5)
		ON CONFLICT (group_id, item_id) DO UPDATE SET
			code_name=excluded.code_name, select_ratio=excluded.select_ratio,
			magic_group_id=excluded.magic_group_id
	`)
	if err != nil {
		return fmt.Errorf("refdata: preparing insert: %w", err)
	}
	defer stmt.Close()

	for _, e := range entries {
		if _, err := stmt.ExecContext(ctx,
			e.GroupID, e.CodeName, e.ItemID, e.SelectRatio, e.MagicGroupID,
		); err != nil {
			return fmt.Errorf("refdata: inserting drop group entry (%d, %d): %w", e.GroupID, e.ItemID, err)
		}
	}
	return tx.Commit()
}

// GetDropGroupEntries returns every real item in groupID, ordered by item
// ID.
func (s *SQLStore) GetDropGroupEntries(ctx context.Context, groupID int64) ([]*DropGroupEntry, error) {
	if kept, ok := s.dropGroups.Load(groupID); ok {
		return kept.([]*DropGroupEntry), nil
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT group_id, code_name, item_id, select_ratio, magic_group_id
		FROM drop_group_entries WHERE group_id = $1 ORDER BY item_id`, groupID)
	if err != nil {
		return nil, fmt.Errorf("refdata: querying drop group entries for %d: %w", groupID, err)
	}
	defer rows.Close()

	var out []*DropGroupEntry
	for rows.Next() {
		var e DropGroupEntry
		if err := rows.Scan(&e.GroupID, &e.CodeName, &e.ItemID, &e.SelectRatio, &e.MagicGroupID); err != nil {
			return nil, fmt.Errorf("refdata: scanning drop group entry: %w", err)
		}
		out = append(out, &e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	s.dropGroups.Store(groupID, out)
	return out, nil
}

// CountDropGroupEntries returns how many drop-group-entry rows are stored.
func (s *SQLStore) CountDropGroupEntries(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM drop_group_entries`).Scan(&n)
	return n, err
}

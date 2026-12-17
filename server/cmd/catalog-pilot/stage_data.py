"""Prepare a new, private copy of the supported server CSV tables for a rehearsal."""

import argparse
import csv
import os
from pathlib import Path
import shutil
import tempfile


# File, zero-based columns, namespace. Do not transform region, quest,
# tactic, package, magic option, world or instance IDs as asset references.
COLUMNS = {
    "chargen": {0: "object"},
    "chardefaults/_RefCharGen": {1: "object"},
    "chardefaults/_RefCharDefault_Skill": {1: "skilldata"},
    "npcs": {0: "characterdata"},
    "npcpos": {0: "characterdata"},
    "nestdb/Tab_RefTactics": {1: "characterdata"},
    "gameworld/_RefMonster_AssignedItemDrop": {0: "characterdata", 1: "itemdata"},
    "quotation": {2: "characterdata", 3: "itemdata"},
    "specialty_shops": {3: "itemdata"},
    "mall": {13: "itemdata"},
    "teleport/walkin": {1: "teleportdata"},
    "teleport/teleportbuilding": {0: "teleportbuilding"},
    "teleport/teleportdata": {0: "teleportdata", 2: "object"},
    "teleport/teleportlink": {0: "teleportdata", 1: "teleportdata"},
    "itemoptlevel": {0: "itemdata"},
    "gacha": {},
    "monsters": {0: "characterdata", 3: "characterdata"},
    "cos": {0: "characterdata", 3: "characterdata"},
    "nestdb/_RefSkill": {1: "skilldata", 2: "skillgroup", 9: "skilldata",
                         40: "skillgroup", 41: "skillgroup", 42: "skillgroup"},
}

# Only these additional files are carried through. Never copy arbitrary
# files from a data directory, particularly private archives or backups.
UNCHANGED = {"regions", "leveldata", "magicoptions", "magicoptassign",
             "nestdb/Tab_RefAISkill", "nestdb/tab_refhive", "nestdb/tab_refnest",
             "teleport/optionalteleport", "chardefaults/_RefCharDefault_Quest",
             "chardefaults/_RefCharDefault_SkillMastery"}
# Quests and AI use codes. Trigger arguments in these tables address
# regions, nests and hives, with separate identifiers for each.
UNCHANGED.update({
    "climate/climates", "climate/regions", "quests/quest_menus",
    "quests/quest_missions", "quests/quest_reward_items", "quests/quests",
    "gameworld/objectstring",
})
UNCHANGED.update("gameworld/_Ref" + name for name in (
    "EventZone", "GameWorldBindGameWorldGroup", "GameWorldBindTriggerCategory",
    "GameWorldGroup", "GameWorldGroup_Config", "Game_World", "Game_World_Config",
    "Instance_World_Region", "Instance_World_Start_Pos", "Trigger", "TriggerAction",
    "TriggerActionParam", "TriggerBindAction", "TriggerBindCondition", "TriggerBindEvent",
    "TriggerCategory", "TriggerCategoryBindTrigger", "TriggerCommon", "TriggerCondition",
    "TriggerConditionParam", "TriggerEvent",
))


def records(file):
    with file.open(encoding="utf-8-sig", newline="") as f:
        yield from csv.DictReader(f)


class Catalog:
    def __init__(self, folder):
        self.ids = {}
        self.codes = {}
        self.gaps = set()
        targets = set()
        for r in records(folder / "catalog-ids.csv"):
            ns = r["table"]
            keys = [ns]
            if ns in ("itemdata", "characterdata", "teleportbuilding"):
                keys.append("object")
            for key in keys:
                src = key, r["legacy_id"]
                dst = key, r["target_id"]
                if src in self.ids or dst in targets:
                    raise ValueError(f"duplicate source or target in {key}")
                self.ids[src] = dst[1]
                self.codes[src] = r["code"]
                targets.add(dst)
        for r in records(folder / "missing-links.csv"):
            self.gaps.add((r["table"], r["legacy_id"], int(r["column"]),
                           r["reason"].removeprefix("unresolved ")))

    def row(self, table, row):
        columns = COLUMNS[table].copy()
        gap_keys = {}
        if table == "itemoptlevel" and row[2] == "skill":
            columns[3] = "skilldata"
        if table == "gacha":
            columns = {"item": {2: "itemdata"}, "npc": {1: "characterdata"}}[row[0]]
        if table == "teleport/teleportlink":
            for i in range(3, 18, 3):
                if row[i] == "4":
                    columns[i + 1] = "itemdata"
        if table == "teleport/teleportdata":
            gap_keys[2] = ("teleportdata", row[0], 3, row[2])
        if table in ("cos", "monsters"):
            for i in range(10):
                columns[21+i] = "skilldata"
                gap_keys[21+i] = ("characterdata", row[0], 83+i, row[21+i])
        if table == "nestdb/_RefSkill":
            if row[0] == "0" and ("skilldata", row[1]) not in self.ids:
                return None
            if self.codes.get(("skilldata", row[1])) != row[3]:
                raise ValueError("skill code mismatch")
            # This server table stores the first command in Param2.
            if row[69] == str(int.from_bytes(b"ssou", "big")):
                for i in range(70, 106, 4):
                    columns[i] = "characterdata"
            for i in columns:
                gap_keys[i] = ("skilldata", row[1], i, row[i])
        if table in ("monsters", "cos", "chargen", "npcs", "teleport/teleportbuilding",
                     "teleport/teleportdata") and self.codes.get((columns[0], row[0]), "").strip() != row[1].strip():
            raise ValueError("source code mismatch")
        out = row.copy()
        for i, ns in columns.items():
            if row[i] in ("", "0"):
                continue
            if gap_keys.get(i) in self.gaps:
                out[i] = "0"
            else:
                out[i] = self.ids[ns, row[i]]
        return out


def stage(source, catalog, dest):
    if dest.exists() or dest.is_relative_to(source) or dest.is_relative_to(catalog):
        raise ValueError("choose a new directory outside both inputs")
    mapping = Catalog(catalog)
    found = set()
    with tempfile.TemporaryDirectory(dir=dest.parent) as tmp:
        output = Path(tmp) / "data"
        for src in sorted(source.rglob("*.csv")):
            rel = src.relative_to(source)
            table = rel.with_suffix("").as_posix()
            if src.is_symlink() or not src.resolve().is_relative_to(source):
                raise ValueError(f"unexpected link {rel}")
            dst = output / rel
            dst.parent.mkdir(parents=True, exist_ok=True)
            if table not in COLUMNS:
                if table in UNCHANGED:
                    shutil.copyfile(src, dst)
                else:
                    raise ValueError(f"unreviewed CSV {rel}")
                continue
            found.add(table)
            with src.open(encoding="utf-8-sig", newline="") as f, \
                    dst.open("x", encoding="utf-8", newline="") as g:
                reader = csv.reader(f)
                writer = csv.writer(g, lineterminator="\n")
                if table not in ("gacha", "quotation", "itemoptlevel"):
                    writer.writerow(next(reader))
                for row in reader:
                    try:
                        mapped = mapping.row(table, row)
                    except (KeyError, IndexError, ValueError) as e:
                        raise ValueError(f"{rel}:{reader.line_num}: {e}") from e
                    if mapped is not None:
                        writer.writerow(mapped)
        missing = COLUMNS.keys() - found
        if missing:
            raise ValueError(f"missing tables {sorted(missing)}")
        output.rename(dest)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("source", type=Path)
    parser.add_argument("catalog", type=Path)
    parser.add_argument("dest", type=Path)
    args = parser.parse_args()
    os.umask(0o077)
    stage(args.source.resolve(strict=True), args.catalog.resolve(strict=True), args.dest.resolve())

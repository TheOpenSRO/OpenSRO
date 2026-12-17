"""Run with python3 -B -m unittest from the tool directory."""
import tempfile
from pathlib import Path
import unittest

from stage_data import Catalog, stage


class StageTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.folder = self.root / "maps"
        self.folder.mkdir()
        self.ids = self.folder / "catalog-ids.csv"
        self.ids.write_text(
            "table,legacy_id,code,target_id\n"
            "itemdata,2,ITEM,9\ncharacterdata,3,ACTOR,10\n"
            "skilldata,2,ATTACK,14\nskillgroup,2,,17\n"
            "teleportdata,2,FIRST,3\nteleportdata,3,SECOND,2\n")
        (self.folder / "missing-links.csv").write_text(
            "table,legacy_id,column,reason\ncharacterdata,3,83,unresolved 4\n")
        self.catalog = Catalog(self.folder)

    def test_namespaces_and_source_values(self):
        row = ["2", "3", "2", "4", "2", "2"] + ["0"] * 12
        self.assertEqual(self.catalog.row("teleport/teleportlink", row)[:6],
                         ["3", "2", "2", "4", "9", "2"])
        self.assertEqual(self.catalog.row("itemoptlevel", ["2", "2", "skill", "2"]),
                         ["9", "2", "skill", "14"])
        self.assertEqual(row[:2], ["2", "3"])

    def test_only_documented_gaps(self):
        row = ["3", "ACTOR"] + ["0"] * 29
        row[21:23] = ["4", "2"]
        self.assertEqual(self.catalog.row("cos", row)[21:23], ["0", "14"])
        row[22] = "4"
        with self.assertRaises(KeyError):
            self.catalog.row("cos", row)
        with self.assertRaises(ValueError):
            self.catalog.row("npcs", ["3", "WRONG"])

    def test_summon_ids_only(self):
        row = ["1", "2", "2", "ATTACK"] + ["0"] * 106
        row[69:75] = [str(int.from_bytes(b"ssou", "big")), "3", "3", "3", "3", "3"]
        mapped = self.catalog.row("nestdb/_RefSkill", row)
        self.assertEqual(mapped[1:3], ["14", "17"])
        self.assertEqual(mapped[70:75], ["10", "3", "3", "3", "10"])

    def test_duplicate_object_or_unreviewed_file(self):
        src, dest = self.root / "source", self.root / "out"
        (src / "quests").mkdir(parents=True)
        (src / "quests" / "backup.csv").touch()
        with self.assertRaisesRegex(ValueError, "unreviewed"):
            stage(src, self.folder, dest)
        self.assertFalse(dest.exists())
        with self.ids.open("a") as f:
            f.write("characterdata,4,OTHER,9\n")
        with self.assertRaisesRegex(ValueError, "duplicate"):
            Catalog(self.folder)

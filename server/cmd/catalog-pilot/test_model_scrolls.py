"""Synthetic catalog rows only."""
import unittest

from model_scrolls import BASE, DEGREES, PACKAGE, extend


def fixture():
    tool = ["1", "99", BASE] + [""] * 10
    tool[9:13] = ["3", "3", "13", "8"]
    items = [tool]
    for d in DEGREES:
        for i in range(16):
            items.append(["1", str(100*d+i), f"WEAPON{i}_11_SET_A_RARE_SWITCH{d}"]
                         + [""] * 49 + [f"weapon{i}_{d}.bsr"])
    labels = [["1", "SN_ITEM_MODEL_16"] + [""] * 6 + ["16th", "16th"],
              ["1", "SN_ITEM_MODEL_01_TT_DESC"] + [""] * 8,
              ["1", "SN_ITEM_SWITCH17_TT_DESC"] + [""] * 7 + ["Degree 17"],
              ["1", "SN_ITEM_MODEL_21", "legacy"]]
    tables = dict(itemdata_opensro_extensions=items, textdata_opensro_extensions=labels, refshopgoods=[["1", "15", "MALL_MODELSWITCHER", PACKAGE, "15"]],
                  refpackageitem=[["1", "15", "77", PACKAGE, "", "", "", ""]],
                  refscrapofpackageitem=[["1", "15", PACKAGE, BASE] + [""] * 24 + ["66"]],
                  refpricepolicyofitem=[["1", "15", PACKAGE, bit, "0", "250"] for bit in ("2", "4")])
    slot = dict(Group="1", Shop="1", Tab="1", Slot="15", ItemID="", PackageID="", PackageCode="")
    mall = [dict(slot, Kind="good", PackageCode=PACKAGE, PackageID="77", Prices="2:250|4:250"),
            dict(slot, Kind="scrap", ItemCode=BASE, ItemID="99")]
    return tables, mall


class ModelScrollTest(unittest.TestCase):
    def test_tabs(self):
        tables, mall = fixture()
        extend(tables, mall)
        self.assertEqual(tables["textdata_opensro_extensions"][3], ["1", "SN_ITEM_MODEL_21", "legacy"])
        for index, degree in enumerate(DEGREES, 1):
            good, scrap = mall[2*index:2*index+2]
            self.assertEqual(good["Prices"], mall[0]["Prices"])
            self.assertEqual(good["Slot"], str(15+index))
            self.assertEqual(good["Slot"], tables["refshopgoods"][index][4])
            self.assertEqual(good["PackageCode"], tables["refpackageitem"][index][3])
            self.assertEqual(scrap["ItemCode"], f"ITEM_MODEL_{degree}")
            self.assertEqual(scrap["ItemID"], tables["itemdata_opensro_extensions"][index - 4][1])
            self.assertEqual(scrap["ItemCode"], tables["refscrapofpackageitem"][index][3])
        with self.assertRaises(ValueError):
            extend(tables, mall)

    def test_incomplete_models(self):
        tables, mall = fixture()
        tables["itemdata_opensro_extensions"].pop()
        with self.assertRaisesRegex(ValueError, "incomplete"):
            extend(tables, mall)

    def test_occupied_slot(self):
        tables, mall = fixture()
        mall.append(dict(mall[1], Slot="16"))
        with self.assertRaisesRegex(ValueError, "collision"):
            extend(tables, mall)

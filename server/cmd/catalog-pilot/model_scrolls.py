"""Build a private model-scroll overlay and matching mall table from one gameplay pack."""

import argparse
import csv
import os
from pathlib import Path
import tempfile
from zipfile import ZipFile, ZIP_DEFLATED

ROOT = "server_dep/silkroad/textdata/"
DEGREES = {17: "17th", 18: "18th", 21: "21st"}
BASE = "ITEM_MODEL_16"
PACKAGE = "PACKAGE_MODELS_" + BASE


def require(condition, reason):
    if not condition:
        raise ValueError(reason)


def one(rows, field, value):
    matches = [row for row in rows if len(row) > field and row[field] == value and row[0] == "1"]
    require(len(matches) == 1, f"expected one active row for {value}")
    return matches[0].copy()


def extend(tables, mall):
    items = tables["itemdata_opensro_extensions"]
    labels = tables["textdata_opensro_extensions"]
    goods, packages = tables["refshopgoods"], tables["refpackageitem"]
    scraps, prices = tables["refscrapofpackageitem"], tables["refpricepolicyofitem"]
    template = one(items, 2, BASE)
    require(template[9:13] == ["3", "3", "13", "8"], "wrong tool type")
    policy = [row for row in prices if row[:3] == ["1", "15", PACKAGE]]
    require(len(policy) == 2 and {r[3] for r in policy} == {"2", "4"}, "unexpected payment types")
    good, = [r for r in mall if r["PackageCode"] == PACKAGE and r["Kind"] == "good"]

    def location(r):
        return tuple(r[k] for k in ("Group", "Shop", "Tab", "Slot"))

    scrap, = [r for r in mall if location(r) == location(good) and r["Kind"] == "scrap"]
    require(scrap["ItemCode"] == BASE and scrap["ItemID"] == template[1], "server/client tool mismatch")
    require(set(good["Prices"].split("|")) == {r[3]+":"+r[5] for r in policy}, "price mismatch")
    tab = one(goods, 3, PACKAGE)
    require(tab[2:5] == ["MALL_MODELSWITCHER", PACKAGE, good["Slot"]], "tab mismatch")
    require(good["PackageID"] == one(packages, 3, PACKAGE)[2], "package mismatch")
    for offset, (degree, ordinal) in enumerate(DEGREES.items(), 1):
        tool = f"ITEM_MODEL_{degree}"
        key = f"SN_OPENSRO_MODEL_{degree}"
        package = "PACKAGE_MODELS_" + tool
        ident = str(1900000 + degree)
        slot = str(int(tab[4]) + offset)
        require(not any(len(r) > 2 and (r[1] == ident or r[2] == tool) for r in items), "tool collision")
        require(not any(len(r) > 3 and (r[2] == ident or r[3] == package) for r in packages), "package collision")
        require(not any(len(r) > 28 and (r[2] == package or r[28] == ident) for r in scraps), "scrap collision")
        require(not any(len(r) > 4 and r[2] == tab[2] and r[4] == slot for r in goods), "slot collision")
        require(not any(r["PackageID"] == ident or r["ItemID"] == ident or
                        location(r) == location(good)[:3]+(slot,) for r in mall), "server collision")
        require(not any(len(r) > 1 and r[1].startswith(key) for r in labels), "label collision")
        targets = [r for r in items if len(r) > 52 and r[0] == "1" and r[2].endswith(f"_11_SET_A_RARE_SWITCH{degree}")]
        require(len(targets) == 16 and len({r[2] for r in targets}) == 16 and all(r[52].lower().endswith(f"_{degree}.bsr") for r in targets),
                f"incomplete degree {degree} model family")
        item = template.copy()
        item[1], item[2], item[5], item[6] = ident, tool, key, key+"_TT_DESC"
        items.append(item)
        label = one(labels, 1, "SN_ITEM_MODEL_16")
        label[1] = key
        for i in range(2, len(label)):
            if label[i]:
                label[i] = label[i].replace("16th", ordinal)
        labels.append(label)
        desc = one(labels, 1, "SN_ITEM_MODEL_01_TT_DESC")
        desc[1] = item[6]
        desc[9] = (f"<sml2>Changes the appearance of a Degree 11 weapon or shield to Degree {degree}."
                   "<br>Place the equipment in your bag. Right-click this scroll, then click the equipment."
                   "<br>The item keeps its stats, enhancement level and seal.</sml2>")
        labels.append(desc)
        # One older description calls the degree 21 model Egypt A. Leave the
        # old name intact and point only the selected model rows to a new key.
        if degree == 21:
            tip = one(labels, 1, "SN_ITEM_SWITCH17_TT_DESC")
            tip[1] = "SN_OPENSRO_SWITCH21_TT_DESC"
            tip[9] = tip[9].replace("Degree 17", "Degree 21")
            labels.append(tip)
            for row in items:
                if len(row) > 6 and row[2].endswith("_SWITCH21") and row[6] == "SN_ITEM_SWITCH21_TT_DESC":
                    row[6] = tip[1]
        pkg = one(packages, 3, PACKAGE)
        pkg[2], pkg[3], pkg[6], pkg[7] = ident, package, key, item[6]
        packages.append(pkg)
        listing = tab.copy()
        listing[3], listing[4] = package, slot
        goods.append(listing)
        record = one(scraps, 2, PACKAGE)
        record[2], record[3], record[28] = package, tool, ident
        scraps.append(record)
        for price in policy:
            prices.append(price[:2] + [package] + price[3:])
        mall.extend([dict(good, Slot=slot, PackageID=ident, PackageCode=package),
                     dict(scrap, Slot=slot, ItemID=ident, ItemCode=tool)])


def build(pack, source, output):
    names = ("itemdata_opensro_extensions", "textdata_opensro_extensions", "refshopgoods",
             "refpackageitem", "refscrapofpackageitem", "refpricepolicyofitem")
    with ZipFile(pack) as z:
        tables = {n: [line.split("\t") for line in z.read(ROOT+n+".txt").decode("utf-16").split("\r\n")]
                  for n in names}
    for rows in tables.values():
        while rows and rows[-1] == [""]:
            rows.pop()
    with source.open(encoding="utf-8-sig", newline="") as f:
        mall = list(csv.DictReader(f))
    extend(tables, mall)
    require(not output.exists(), "use a new output directory")
    with tempfile.TemporaryDirectory(dir=output.parent) as temp:
        dest = Path(temp) / "out"
        dest.mkdir()
        with ZipFile(dest/"zz_model_scrolls.pk3", "x", ZIP_DEFLATED) as z:
            for name, rows in tables.items():
                text = "".join("\t".join(row)+"\r\n" for row in rows)
                z.writestr(ROOT+name+".txt", b"\xff\xfe"+text.encode("utf-16-le"))
        with (dest/"mall.csv").open("x", encoding="utf-8", newline="") as f:
            writer = csv.DictWriter(f, fieldnames=list(mall[0]), lineterminator="\n")
            writer.writeheader()
            writer.writerows(mall)
        dest.rename(output)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("pack", type=Path)
    parser.add_argument("source_mall_csv", type=Path)
    parser.add_argument("output", type=Path)
    args = parser.parse_args()
    os.umask(0o077)
    build(args.pack, args.source_mall_csv, args.output)

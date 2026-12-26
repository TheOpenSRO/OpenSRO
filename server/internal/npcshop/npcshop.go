// Package npcshop is the stores a server's own data adds to NPCs whose goods
// the client's archives may lack (round 1160, OURS). A client reads a store
// from its own shop tables; archives of different releases differ, and one that
// names an NPC's store may list nothing for it. The goods are exported from an
// archive that has them (cmd/export-refdata -mode npcshops) and sent with
// OpNpcShopDef when the NPC is talked to, as the Test Items NPC's are.
package npcshop

import (
	"encoding/csv"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/TheOpenSRO/OpenSRO/server/internal/testnpc"
)

// Columns is the CSV's header. Line and Tab are text keys, resolved by the
// client; LineNo, TabNo and Slot order the rows.
var Columns = []string{"NPCCode", "LineNo", "Line", "TabNo", "Tab", "Slot", "ItemCode"}

// Good is one item of a store's tab.
type Good struct {
	LineNo int
	Line   string
	TabNo  int
	Tab    string
	Slot   int
	Item   string
}

// Shops is each NPC's goods, by upper-case codename.
type Shops map[string][]Good

// Has reports whether the NPC of that code has a store here.
func (s Shops) Has(code string) bool { return len(s[strings.ToUpper(code)]) > 0 }

// The shop chain's tables Build needs, by file name without its part number.
var Tables = []string{"refshopgroup.txt", "refmappingshopgroup.txt", "refmappingshopwithtab.txt",
	"refshoptabgroup.txt", "refshoptab.txt", "refshopgoods.txt", "refscrapofpackageitem.txt"}

var part = regexp.MustCompile(`_\d+\.txt$`)

// TableName is the table a file belongs to: refshopgoods_50.txt is a part of
// refshopgoods.txt.
func TableName(file string) string {
	return part.ReplaceAllString(strings.ToLower(file), ".txt")
}

// Build walks the chain NPC -> group -> shop -> tab group (a talk line) -> tab
// -> goods -> package -> item for the NPCs named. Rows with Service 0 are left
// out.
func Build(tables map[string][][]string, npcs []string) Shops {
	col := func(r []string, i int) string {
		if i < len(r) {
			return strings.TrimSpace(r[i])
		}
		return ""
	}
	// index maps column from of a table's rows in service to the rows.
	index := func(table string, from int) map[string][][]string {
		out := map[string][][]string{}
		for _, r := range tables[table] {
			if col(r, 0) == "1" {
				out[col(r, from)] = append(out[col(r, from)], r)
			}
		}
		return out
	}
	groups, shops, lines := index("refshopgroup.txt", 4), index("refmappingshopgroup.txt", 2), index("refmappingshopwithtab.txt", 2)
	names, tabs, goods := index("refshoptabgroup.txt", 3), index("refshoptab.txt", 4), index("refshopgoods.txt", 2)
	scrap := index("refscrapofpackageitem.txt", 2)
	out := Shops{}
	for _, npc := range npcs {
		npc = strings.ToUpper(strings.TrimSpace(npc))
		lineNo := 0
		for _, g := range groups[npc] {
			for _, s := range shops[col(g, 3)] {
				for _, l := range lines[col(s, 3)] {
					label := ""
					if n := names[col(l, 3)]; len(n) > 0 {
						label = col(n[0], 4)
					}
					for tabNo, t := range tabs[col(l, 3)] {
						for _, r := range goods[col(t, 3)] {
							slot, err := strconv.Atoi(col(r, 4))
							p := scrap[col(r, 3)]
							if err != nil || len(p) == 0 {
								continue
							}
							out[npc] = append(out[npc], Good{LineNo: lineNo, Line: label, TabNo: tabNo, Tab: col(t, 5), Slot: slot, Item: col(p[0], 3)})
						}
					}
					lineNo++
				}
			}
		}
		order(out[npc])
	}
	return out
}

func order(l []Good) {
	sort.SliceStable(l, func(i, j int) bool {
		a, b := l[i], l[j]
		if a.LineNo != b.LineNo {
			return a.LineNo < b.LineNo
		}
		if a.TabNo != b.TabNo {
			return a.TabNo < b.TabNo
		}
		return a.Slot < b.Slot
	})
}

// Write writes the CSV.
func Write(w io.Writer, s Shops) error {
	cw := csv.NewWriter(w)
	if err := cw.Write(Columns); err != nil {
		return err
	}
	codes := make([]string, 0, len(s))
	for c := range s {
		codes = append(codes, c)
	}
	sort.Strings(codes)
	for _, c := range codes {
		for _, g := range s[c] {
			if err := cw.Write([]string{c, strconv.Itoa(g.LineNo), g.Line, strconv.Itoa(g.TabNo), g.Tab, strconv.Itoa(g.Slot), g.Item}); err != nil {
				return err
			}
		}
	}
	cw.Flush()
	return cw.Error()
}

// Read reads what Write wrote.
func Read(r io.Reader) (Shops, error) {
	rows, err := csv.NewReader(r).ReadAll()
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 || strings.Join(rows[0], ",") != strings.Join(Columns, ",") {
		return nil, fmt.Errorf("npcshop: the header is not %s", strings.Join(Columns, ","))
	}
	out := Shops{}
	for i, r := range rows[1:] {
		var n [3]int
		for j, c := range []int{1, 3, 5} {
			if n[j], err = strconv.Atoi(r[c]); err != nil || n[j] < 0 {
				return nil, fmt.Errorf("npcshop: row %d: %s is %q", i+2, Columns[c], r[c])
			}
		}
		if r[0] == "" || r[6] == "" {
			return nil, fmt.Errorf("npcshop: row %d names no NPC or no item", i+2)
		}
		c := strings.ToUpper(r[0])
		out[c] = append(out[c], Good{LineNo: n[0], Line: r[2], TabNo: n[1], Tab: r[4], Slot: n[2], Item: r[6]})
	}
	for _, l := range out {
		order(l)
	}
	return out, nil
}

// Resolve is the store of an NPC as OpNpcShopDef carries it, with the goods id
// knows; missing names the others. An empty greeting stands for the NPC's own.
func (s Shops) Resolve(code string, id func(item string) (int64, bool)) (shop *testnpc.Shop, missing []string) {
	shop = &testnpc.Shop{}
	line, tab := -1, -1
	for _, g := range s[strings.ToUpper(code)] {
		it, ok := id(g.Item)
		if !ok {
			missing = append(missing, g.Item)
			continue
		}
		if g.LineNo != line {
			shop.Lines = append(shop.Lines, testnpc.ResolvedLine{Label: g.Line})
			line, tab = g.LineNo, -1
		}
		l := &shop.Lines[len(shop.Lines)-1]
		if g.TabNo != tab {
			if len(l.Tabs) == testnpc.MaxTabs {
				missing = append(missing, g.Item)
				continue
			}
			l.Tabs = append(l.Tabs, testnpc.ResolvedTab{Label: g.Tab})
			tab = g.TabNo
		}
		t := &l.Tabs[len(l.Tabs)-1]
		t.ItemIDs = append(t.ItemIDs, uint32(it))
	}
	return shop, missing
}

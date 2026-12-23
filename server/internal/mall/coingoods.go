package mall

import (
	"sort"
	"strconv"
)

// Round 1040: the arena exchanger's goods and their coin prices. READ in the
// player's archive: the packages of NPC_BATTLE_ARENA_EXCHANGER's two stores
// carry a PaymentDevice 1024 row beside their gold row. (An operator's archive
// may price other stores' goods in coins too; those are not taken.) The engine asks both, gold first, and counts the coins in the bag
// (CheckCurrencyRequirement s:0x617360, flag 0x400: 0x184d when short). Kept beside the honor prices, keyed
// by the package's item id as they are.

// arenaExchanger is the NPC whose stores sell for coins.
const arenaExchanger = "NPC_BATTLE_ARENA_EXCHANGER"

// DeviceArenaCoin is the arena coin's PaymentDevice bit.
const DeviceArenaCoin uint32 = 1024

// buildNPCCoinPrices is the coin price of each item the exchanger sells, keyed
// by item id.
func buildNPCCoinPrices(packages map[string]*Package, arenaPackages map[string]bool) map[int64]int64 {
	out := map[int64]int64{}
	for code := range arenaPackages {
		if pk := packages[code]; pk != nil && pk.Mask&DeviceArenaCoin != 0 && len(pk.Scraps) == 1 {
			out[pk.Scraps[0].Item.ID] = pk.Cost[DeviceArenaCoin]
		}
	}
	return out
}

// CoinPrice is the arena coins an NPC store's item costs (0 none).
func (c *Catalogue) CoinPrice(itemID int64) int64 {
	if c == nil {
		return 0
	}
	return c.NPCCoin[itemID]
}

// npcCoinRows is the CSV's "npccoin" rows: item id, coins.
func npcCoinRows(c *Catalogue, row func(string) []string) [][]string {
	var ids []int64
	for id := range c.NPCCoin {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	var out [][]string
	for _, id := range ids {
		r := row("npccoin")
		r[cItemID] = strconv.FormatInt(id, 10)
		r[cPrices] = strconv.FormatInt(c.NPCCoin[id], 10)
		out = append(out, r)
	}
	return out
}

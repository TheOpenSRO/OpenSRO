package session

import (
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/testnpc"
)

// Round 1160: a store installed by codename is found for that NPC alone,
// whatever its unique id, and nil takes them out again.
func TestNPCShopByCode(t *testing.T) {
	InstallNPCShopCodes(map[string]*testnpc.Shop{"NPC_A": {Lines: []testnpc.ResolvedLine{
		{Label: "L", Tabs: []testnpc.ResolvedTab{{Label: "T", ItemIDs: []uint32{7}}}}}}})
	defer InstallNPCShopCodes(nil)
	for _, uid := range []uint32{5, 900} {
		p := npcShopByCode(uid, "npc_a")
		if len(p) < 4 || uint32(p[0])|uint32(p[1])<<8 != uid {
			t.Fatalf("uid %d: %x", uid, p)
		}
	}
	if npcShopByCode(5, "NPC_B") != nil {
		t.Fatal("NPC_B has no store")
	}
	InstallNPCShopCodes(nil)
	if npcShopByCode(5, "NPC_A") != nil {
		t.Fatal("the store stays after nil")
	}
}

package arena

import (
	"encoding/hex"
	"reflect"
	"testing"
	"time"
)

func TestRequestWire(t *testing.T) {
	r := Request{Action: ActionJoin, Kind: KindGuild, Goal: GoalFlag, Guests: []uint32{0x01020304, 5}}
	b := EncodeRequest(r)
	if hex.EncodeToString(b) != "0102020403020105000000" {
		t.Errorf("%x", b)
	}
	if got, err := DecodeRequest(b); err != nil || !reflect.DeepEqual(got, r) {
		t.Errorf("%v %v", got, err)
	}
	c := EncodeRequest(Request{Action: ActionCancel, Kind: KindJob})
	if got, err := DecodeRequest(c); hex.EncodeToString(c) != "02" || err != nil || got.Action != ActionCancel {
		t.Errorf("cancel %x: %v %v", c, got, err)
	}
	if _, err := DecodeRequest(b[:2]); err == nil {
		t.Error("two bytes are no request")
	}
	long := EncodeRequest(Request{Action: 1, Guests: make([]uint32, 400)})
	if got, _ := DecodeRequest(long); len(got.Guests) != MaxGuildNames {
		t.Errorf("%d guests", len(got.Guests))
	}
}

func TestNewsWire(t *testing.T) {
	for want, got := range map[string][]byte{
		"02006000":                 NewsSignUp(KindRandom, GoalScore.Bit()|GoalFlag.Bit()),
		"03012000":                 NewsClosed(KindParty, 0x20),
		"0f034000":                 NewsReminder(KindJob, 0x40),
		"0d002000":                 NewsSoon(KindRandom, 0x20, true),
		"0e002000":                 NewsSoon(KindRandom, 0x20, false),
		"040302":                   NewsStart(KindJob, GoalFlag),
		"0800710200":               NewsBegin(160 * time.Second),
		"0502":                     NewsEnded(KindGuild),
		"0900010539300000":         NewsResult(KindRandom, Win, 5, 12345),
		"ff000201":                 NewsDone(ActionCancel, KindParty),
		"ff05":                     NewsRefused(RefuseLevel),
		"ff4006000000":             NewsPoints(6),
		"fff0204e0000102700000001": NewsClock(20*time.Second, 10*time.Second, KindRandom, GoalScore),
		"ff410600000003000000010102004162" + "06000000": NewsBoard([2]int{6, 3}, []Named{{1, "Ab", 6}}),
		"ff88e903000002000000":                          NewsFlagScore(1001, 2),
		"ff8002004162":                                  NewsFlagTaken(true, "Ab"),
		"ff81":                                          NewsFlagTaken(false, "Ab"),
		"ff840102004162":                                NewsInstalled(1, "Ab"),
	} {
		if hex.EncodeToString(got) != want {
			t.Errorf("got %x, want %s", got, want)
		}
	}
	if b := NewsBoard([2]int{}, make([]Named, 9)); b[10] != BoardRows {
		t.Errorf("%d rows", b[10])
	}
}

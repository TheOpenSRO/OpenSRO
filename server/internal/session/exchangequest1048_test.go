package session

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// Round 1048: the exchange request's quest block bit (0x100, exchange.md 2.1
// check 2): 0x185f REQUESTED_JOB_BLOCKED_BY_QUEST, before the target is
// looked at; released, the request goes through.
func TestQuestBlockRefusesTheExchange(t *testing.T) {
	f := setupTradeTest(t)
	t.Cleanup(func() { questBlockReset(f.ariaID); questBlockReset(f.bramID) })
	QuestBlockSet(f.ariaID, QuestBlockExchange)
	// The target check would answer 3 (self); the quest block comes first.
	f.send(t, "A", OpExchangeRequest, binary.LittleEndian.AppendUint32(nil, uint32(f.ariaID)))
	if got := f.next(t, "A", OpExchangeRequestResult); !bytes.Equal(got, exchangeResult(ExchangeErrQuestBlocked)) {
		t.Fatalf("0xB081 % x, want 0x185f", got)
	}
	f.send(t, "A", OpExchangeRequest, binary.LittleEndian.AppendUint32(nil, uint32(f.bramID)))
	if got := f.next(t, "A", OpExchangeRequestResult); !bytes.Equal(got, exchangeResult(ExchangeErrQuestBlocked)) {
		t.Fatalf("0xB081 % x, want 0x185f", got)
	}
	f.none(t, "B", OpRequestBox)
	QuestBlockRelease(f.ariaID, QuestBlockExchange)
	requestTrade(t, f)
}

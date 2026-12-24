package siege

import (
	"bytes"
	"testing"
	"time"
)

func TestReturnWire1071(t *testing.T) {
	if got := EncodeReturnWait(599*time.Second + time.Millisecond); !bytes.Equal(got, []byte{2, 5, 0x58, 2, 0, 0}) {
		t.Errorf("the wait % x", got)
	}
	if got := EncodeReturnRefusal(ErrReturnTooSoon); !bytes.Equal(got, []byte{2, 8, 0x7c}) {
		t.Errorf("a refusal % x", got)
	}
}

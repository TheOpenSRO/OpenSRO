package siege

import (
	"bytes"
	"testing"
)

func TestEncodeDefenders(t *testing.T) {
	if got, want := EncodeDefenders(3, []int64{7, 9}), []byte{0x10, 3, 0, 0, 0, 2, 7, 0, 0, 0, 9, 0, 0, 0}; !bytes.Equal(got, want) {
		t.Fatalf("% x, want % x", got, want)
	}
}

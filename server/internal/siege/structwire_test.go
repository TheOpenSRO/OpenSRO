package siege

import (
	"bytes"
	"testing"
)

// A broken command post's news has its guild's name behind a state of 0.
func TestCampFallen(t *testing.T) {
	got := EncodeCampFallen(1, 0x7d800002, 5, "AB")
	want := []byte{0x0b, 1, 0, 0, 0, 2, 0, 0x80, 0x7d, 5, 0, 0, 0, 0, 0, 2, 0, 'A', 'B'}
	if !bytes.Equal(got, want) {
		t.Errorf("% x, want % x", got, want)
	}
}

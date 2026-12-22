package session

import (
	"bytes"
	"testing"
	"time"
)

func TestEncodeScene(t *testing.T) {
	got := EncodeScene("a_b", 42*time.Second)
	want := []byte{3, 0, 'a', '_', 'b', 42, 0, 0, 0}
	if !bytes.Equal(got, want) {
		t.Fatalf("payload % x, want % x", got, want)
	}
}

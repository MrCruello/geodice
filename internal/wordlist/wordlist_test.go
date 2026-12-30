package wordlist

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

// The list is part of the word format: any change would break existing codes.
func TestListIsTheEFFList(t *testing.T) {
	norm := strings.Join(words, "\n") + "\n"
	sum := sha256.Sum256([]byte(norm))
	if got := hex.EncodeToString(sum[:]); got != "6d557f0693958fb5e650b68b5bee585eb82cf4da32965505c789e924743bc522" {
		t.Fatalf("word list changed: %s", got)
	}
	if len(words) != Size || len(index) != Size {
		t.Fatalf("got %d words, %d unique", len(words), len(index))
	}
}

func TestDistance(t *testing.T) {
	for _, c := range []struct {
		a, b string
		d    int
	}{{"zoom", "zoom", 0}, {"zoom", "zom", 1}, {"abacus", "abacsu", 1}, {"cat", "dog", 3}, {"", "ab", 2}} {
		if got := Distance(c.a, c.b); got != c.d {
			t.Errorf("%s/%s: %d", c.a, c.b, got)
		}
	}
}
